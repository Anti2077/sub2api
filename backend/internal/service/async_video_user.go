package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Wei-Shaw/sub2api/internal/pkg/asyncvideo"
	"github.com/google/uuid"
)

const museVideoModel = "muse-video-2.0"
const musePriceCNY = 3

// Use the same base credit conversion as the site's CNY recharge flow. The
// subscription exchange rate and optional bonus credits do not price a job.
// An unknown conversion or additional payment fee cannot back this offer.
func (s *OpenAIGatewayService) museBalancePrice(ctx context.Context) (float64, error) {
	mult, err := s.mediaBalanceMultiplier(ctx)
	if err != nil || mult <= 0 {
		return 0, err
	}
	return calculateCreditedBalance(musePriceCNY, mult), nil
}

func (s *OpenAIGatewayService) mediaBalanceMultiplier(ctx context.Context) (float64, error) {
	if s.settingService == nil || s.settingService.settingRepo == nil {
		return 0, ErrVideoUnavailable
	}
	values, err := s.settingService.settingRepo.GetMultiple(ctx, []string{SettingBalanceRechargeMult, SettingRechargeFeeRate})
	if err != nil {
		return 0, ErrVideoUnavailable
	}
	mult := defaultBalanceRechargeMultiplier
	if raw, ok := values[SettingBalanceRechargeMult]; ok {
		mult, err = strconv.ParseFloat(strings.TrimSpace(raw), 64)
		if err != nil || math.IsNaN(mult) || math.IsInf(mult, 0) || mult <= 0 || balanceRechargeMultiplierHasExcessPrecision(mult) {
			return 0, nil
		}
	}
	if raw, ok := values[SettingRechargeFeeRate]; ok {
		fee, e := strconv.ParseFloat(strings.TrimSpace(raw), 64)
		if e != nil || fee != 0 {
			return 0, nil
		}
	}
	return mult, nil
}

// Fail closed on tariff or effective multiplier drift. Other adapters retain
// their configured tariffs. The approved SKU never falls back to an untested tier.
func approvedMuse(m asyncvideo.Model, price float64) bool {
	return m.Model == museVideoModel && m.Format == "prompt" && m.Unit == "request" && price > 0 && m.Prices["720p"] == price
}

type UserVideoModel struct {
	KeyVideoModel
	PriceCNY  float64 `json:"price_cny,omitempty"`
	GroupID   int64   `json:"group_id"`
	GroupName string  `json:"group_name"`
}

func (s *OpenAIGatewayService) UserVideoModels(ctx context.Context, keys *APIKeyService, uid int64, lang string) ([]UserVideoModel, error) {
	if uid <= 0 || s == nil || s.video == nil || keys == nil || keys.userRepo == nil || keys.groupRepo == nil || s.accountRepo == nil {
		return nil, ErrVideoUnavailable
	}
	u, err := keys.userRepo.GetByID(ctx, uid)
	if err != nil || u == nil || u.ID != uid || !u.IsActive() {
		return nil, ErrVideoUnavailable
	}
	ids, err := s.video.jobs.VideoGroupIDs(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]UserVideoModel, 0)
	for _, gid := range ids {
		g, e := keys.groupRepo.GetByIDLite(ctx, gid)
		if errors.Is(e, ErrGroupNotFound) {
			continue
		}
		if e != nil {
			return nil, e
		}
		if g == nil || g.ID != gid || !g.IsActive() || g.Platform != PlatformOpenAI || g.SubscriptionType != SubscriptionTypeStandard || !GroupAllowsImageGeneration(g) || !u.CanBindGroup(gid, g.IsExclusive) {
			continue
		}
		offers, e := s.groupVideoOffers(ctx, u, g)
		if e != nil {
			return nil, e
		}
		for name, offer := range offers {
			if !ManagedVideo(name) && len(offer.public.SKUs) == 0 {
				continue
			}
			m := UserVideoModel{KeyVideoModel: videoModelInfo(offer.public), GroupID: gid, GroupName: g.I18n.LocalizeName(lang, g.Name)}
			if name == museVideoModel {
				m.PriceCNY = musePriceCNY
			}
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].GroupID != out[j].GroupID {
			return out[i].GroupID < out[j].GroupID
		}
		return out[i].Model.Model < out[j].Model.Model
	})
	return out, nil
}

type VideoTaskFilter struct {
	Page, PageSize        int
	KeyID                 int64
	TaskID, Model, Status string
}
type UserVideoTask struct {
	MonoMedia  bool             `json:"-"`
	ExpiresAt  int64            `json:"expires_at,omitempty"`
	ID         string           `json:"id"`
	Model      string           `json:"model"`
	KeyID      int64            `json:"api_key_id"`
	Status     asyncvideo.State `json:"status"`
	Created    time.Time        `json:"created_at"`
	Updated    time.Time        `json:"updated_at"`
	Cost       float64          `json:"cost"`
	Seconds    int              `json:"seconds"`
	Resolution string           `json:"resolution"`
	Ratio      string           `json:"ratio"`
	URL        string           `json:"url,omitempty"`
}
type VideoTaskPage struct {
	Items    []UserVideoTask `json:"items"`
	Total    int64           `json:"total"`
	Page     int             `json:"page"`
	PageSize int             `json:"page_size"`
}

func ValidVideoTaskID(id string) bool {
	parsed, err := uuid.Parse(strings.TrimPrefix(id, "vid_"))
	return err == nil && parsed.Version() == 4 && id == "vid_"+parsed.String()
}

func (s *OpenAIGatewayService) UserVideoTasks(ctx context.Context, uid int64, f VideoTaskFilter) (VideoTaskPage, error) {
	if s == nil || s.video == nil || uid <= 0 {
		return VideoTaskPage{}, ErrVideoUnavailable
	}
	if f.Page < 1 || f.Page > 1000000 || f.PageSize < 1 || f.PageSize > 100 || f.KeyID < 0 || !utf8.ValidString(f.Model) || len(f.Model) > 128 || strings.IndexFunc(f.Model, unicode.IsControl) >= 0 || f.TaskID != "" && !ValidVideoTaskID(f.TaskID) {
		return VideoTaskPage{}, asyncvideo.ErrRequest
	}
	switch asyncvideo.State(f.Status) {
	case "", asyncvideo.Queued, asyncvideo.Running, asyncvideo.Completed, asyncvideo.Failed, asyncvideo.Unknown:
	default:
		return VideoTaskPage{}, asyncvideo.ErrRequest
	}
	page, err := s.video.jobs.ListUserVideoTasks(ctx, uid, f)
	if err != nil {
		return VideoTaskPage{}, err
	}
	for i := range page.Items {
		t := &page.Items[i]
		if t.Status == asyncvideo.Completed && (t.MonoMedia || ManagedVideo(t.Model)) && !videoExpired(t.ExpiresAt) && ValidVideoTaskID(t.ID) {
			t.URL = "/api/v1/video/tasks/" + t.ID + "/content"
		}
	}
	return page, nil
}

// The original signed CDN link contains the supplier path and access parameters.
// Only authenticated owners receive bytes, never a redirect or vendor headers.
func (s *OpenAIGatewayService) VideoContent(ctx context.Context, uid int64, key *APIKey, id string) (*http.Response, error) {
	if s == nil || s.video == nil || s.httpUpstream == nil || uid <= 0 || !ValidVideoTaskID(id) {
		return nil, ErrVideoNotFound
	}
	var j VideoJob
	var err error
	if key != nil {
		if key.UserID != uid || !key.AsyncVideoGroup() {
			return nil, ErrVideoNotFound
		}
		j, err = s.video.jobs.FindVideo(ctx, uid, key.ID, *key.GroupID, id, "")
	} else {
		j, err = s.video.jobs.UserVideoResult(ctx, uid, id)
	}
	if err != nil || j.Status != asyncvideo.Completed || !j.MonoMedia && !ManagedVideo(j.Model) {
		return nil, ErrVideoNotFound
	}
	if videoExpired(j.ExpiresAt) {
		return nil, ErrVideoExpired
	}
	r, err := s.video.receipt(j)
	if err != nil {
		return nil, ErrVideoUnavailable
	}
	if !s.allowedVideoMedia(r.URL, j.MonoMedia) {
		return nil, ErrVideoUnavailable
	}
	ctx = WithHTTPUpstreamPublicHostsOnly(WithHTTPUpstreamRedirectsDisabled(ctx))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.URL, nil)
	if err != nil {
		return nil, ErrVideoUnavailable
	}
	req.Header.Set("Accept", "video/mp4, application/octet-stream")
	resp, err := s.httpUpstream.Do(req, "", j.AccountID, 1)
	if err != nil || resp == nil || resp.Body == nil {
		return nil, ErrVideoUnavailable
	}
	kind, _, _ := strings.Cut(resp.Header.Get("Content-Type"), ";")
	if resp.StatusCode != http.StatusOK || resp.ContentLength < 12 || resp.ContentLength > 128<<20 || (kind != "video/mp4" && kind != "application/octet-stream") {
		_ = resp.Body.Close()
		return nil, ErrVideoUnavailable
	}
	if j.Variant != "" {
		defer func() { _ = resp.Body.Close() }()
		b, e := io.ReadAll(io.LimitReader(resp.Body, resp.ContentLength+1))
		if e != nil || int64(len(b)) != resp.ContentLength || fmt.Sprintf("%x", sha256.Sum256(b)) != j.Digest {
			return nil, ErrVideoUnavailable
		}
		return &http.Response{Body: io.NopCloser(bytes.NewReader(b)), ContentLength: int64(len(b)), Header: resp.Header, StatusCode: 200}, nil
	}
	return resp, nil
}

// Check the exact same playback policy before settlement and again on read.
func (s *OpenAIGatewayService) allowedVideoMedia(raw string, mono bool) bool {
	if s == nil || !asyncvideo.PublicURL(raw) {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Port() != "" || u.Host != u.Hostname() || !strings.HasSuffix(strings.ToLower(u.Path), ".mp4") {
		return false
	}
	if mono {
		if u.Host != monoMediaHost {
			return false
		}
	} else if !strings.HasSuffix(strings.ToLower(u.Hostname()), ".r2.cloudflarestorage.com") {
		return false
	}
	_, err = s.validateOutboundURL(raw)
	return err == nil
}
