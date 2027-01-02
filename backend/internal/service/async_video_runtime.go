package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/asyncvideo"
	"github.com/google/uuid"
)

type VideoReceipt struct {
	Managed   bool             `json:"-"`
	ExpiresAt int64            `json:"expires_at,omitempty"`
	ID        string           `json:"id"`
	Model     string           `json:"model"`
	Status    asyncvideo.State `json:"status"`
	Cost      float64          `json:"cost"`
	URL       string           `json:"url,omitempty"`
}

type VideoRuntime struct {
	gateway *OpenAIGatewayService
	jobs    VideoJobs
	cipher  SecretEncryptor
	auth    APIKeyAuthCacheInvalidator
	cancel  context.CancelFunc
	wg      sync.WaitGroup
}

func (s *OpenAIGatewayService) ConfigureVideoJobs(jobs VideoJobs, cipher SecretEncryptor, auth APIKeyAuthCacheInvalidator) *VideoRuntime {
	v := &VideoRuntime{gateway: s, jobs: jobs, cipher: cipher, auth: auth}
	s.video = v
	return v
}

func (v *VideoRuntime) Start() {
	ctx, cancel := context.WithCancel(context.Background())
	v.cancel = cancel
	v.wg.Go(func() {
		timer := time.NewTimer(0)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				processed, e := v.PollOne(ctx)
				if e != nil && ctx.Err() == nil {
					slog.Warn("video poll could not persist or load job")
				}
				delay := 2 * time.Second
				if processed && e == nil {
					delay = 50 * time.Millisecond
				}
				timer.Reset(delay)
			}
		}
	})
}

func (v *VideoRuntime) Stop() {
	if v.cancel != nil {
		v.cancel()
		v.wg.Wait()
	}
}

func videoFingerprint(a *Account) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(a.GetCredential("base_url")+"\x00"+a.GetOpenAIApiKey())))
}

func (v *VideoRuntime) invalidate(ctx context.Context, j VideoJob) {
	if s := v.gateway.billingCacheService; s != nil {
		_ = s.InvalidateUserBalance(ctx, j.UserID)
		_ = s.InvalidateAPIKeyRateLimit(ctx, j.KeyID)
	}
	if v.auth != nil {
		v.auth.InvalidateAuthCacheByUserID(ctx, j.UserID)
	}
}

func (v *VideoRuntime) receipt(j VideoJob) (VideoReceipt, error) {
	r := VideoReceipt{Managed: j.MonoMedia, ID: j.ID, Model: j.Model, Status: j.Status, Cost: j.Quote.Charge}
	if j.Status == "submitting" {
		r.Status = asyncvideo.Queued
	}
	if j.Status == asyncvideo.Completed {
		raw, err := v.cipher.Decrypt(j.Ciphertext)
		link, ok := strings.CutPrefix(raw, "video:"+j.ID+"\n")
		if err != nil || !ok || !asyncvideo.PublicURL(link) {
			return VideoReceipt{}, asyncvideo.ErrUncertain
		}
		r.ExpiresAt = j.ExpiresAt
		if !videoExpired(j.ExpiresAt) {
			r.URL = link
		}
	}
	return r, nil
}

func (s *OpenAIGatewayService) VideoStatus(ctx context.Context, k *APIKey, id string) (VideoReceipt, error) {
	if s == nil || s.video == nil || !k.AsyncVideoGroup() || !strings.HasPrefix(id, "vid_") || len(id) != 40 {
		return VideoReceipt{}, ErrVideoNotFound
	}
	j, err := s.video.jobs.FindVideo(ctx, k.UserID, k.ID, *k.GroupID, id, "")
	if err != nil {
		return VideoReceipt{}, err
	}
	return s.video.receipt(j)
}

func (s *OpenAIGatewayService) SubmitVideo(ctx context.Context, k *APIKey, token, expectedCost string, input asyncvideo.Request, allowAccount func(int64) bool) (VideoReceipt, error) {
	if s == nil || s.video == nil || !k.AsyncVideoGroup() || !GroupAllowsImageGeneration(k.Group) {
		return VideoReceipt{}, ErrVideoNotFound
	}
	v := s.video
	id, err := uuid.Parse(token)
	if err != nil || id.String() != token || id.Version() != 4 {
		return VideoReceipt{}, asyncvideo.ErrRequest
	}
	raw, err := json.Marshal(input)
	if err != nil {
		return VideoReceipt{}, asyncvideo.ErrRequest
	}
	if _, err = asyncvideo.Decode(raw); err != nil {
		return VideoReceipt{}, err
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(raw))
	old, err := v.jobs.FindVideo(ctx, k.UserID, k.ID, *k.GroupID, "", token)
	if err == nil {
		if old.Hash != hash {
			return VideoReceipt{}, ErrVideoConflict
		}
		return v.receipt(old)
	}
	if !errors.Is(err, ErrVideoNotFound) {
		return VideoReceipt{}, err
	}
	offers, err := s.videoOffers(ctx, k)
	if err != nil {
		return VideoReceipt{}, err
	}
	o, ok := offers[input.Model]
	if !ok {
		if ManagedVideo(input.Model) && expectedCost != "" {
			return VideoReceipt{}, ErrVideoPriceChanged
		}
		return VideoReceipt{}, ErrVideoNotFound
	}
	spec, matched := o.matchMono(input)
	if len(o.public.SKUs) > 0 {
		if !matched || expectedCost == "" {
			return VideoReceipt{}, asyncvideo.ErrRequest
		}
	} else {
		if len(input.Assets) > 0 {
			return VideoReceipt{}, asyncvideo.ErrRequest
		}
		if input.VariantID != "" && (!ManagedVideo(input.Model) || expectedCost == "") {
			return VideoReceipt{}, asyncvideo.ErrRequest
		}
		if ManagedVideo(input.Model) && !validManagedInput(input) {
			return VideoReceipt{}, asyncvideo.ErrRequest
		}
	}
	quote, err := o.tariff.Quote(input, o.multiplier)
	if matched {
		quote.Purchase = float64(spec.Fen) / 100
	}
	if err != nil || quote.Purchase <= 0 || quote.Charge < quote.Purchase {
		return VideoReceipt{}, asyncvideo.ErrRequest
	}
	// A UI confirmation authorizes only the displayed total. Resolve old
	// idempotent submissions first so repricing cannot hide an existing order.
	if expectedCost != "" {
		expected, parseErr := strconv.ParseFloat(expectedCost, 64)
		if parseErr != nil || expected != quote.Charge {
			return VideoReceipt{}, ErrVideoPriceChanged
		}
	}
	if _, err = s.validateUpstreamBaseURL(o.account.GetCredential("base_url")); err != nil {
		return VideoReceipt{}, asyncvideo.ErrConfig
	}
	if allowAccount == nil || !allowAccount(o.account.ID) {
		return VideoReceipt{}, ErrVideoUnavailable
	}
	if matched && !s.checkMonoAssets(ctx, o.account, spec, input.Assets) {
		return VideoReceipt{}, asyncvideo.ErrRequest
	}
	j, fresh, err := v.jobs.ReserveVideo(ctx, VideoJob{Variant: spec.ID, Width: spec.Width, Height: spec.Height, ReferenceSeconds: spec.ReferenceSeconds, ID: "vid_" + uuid.NewString(), MonoMedia: o.account.receiptProtocol(), Token: token, Hash: hash, Fingerprint: videoFingerprint(o.account), Model: input.Model, Resolution: input.Resolution, Ratio: input.Ratio, Unit: o.tariff.Unit, UserID: k.UserID, KeyID: k.ID, GroupID: *k.GroupID, AccountID: o.account.ID, Seconds: input.Length(), Multiplier: o.multiplier, Quote: quote})
	if err != nil {
		return VideoReceipt{}, err
	}
	if !fresh {
		return v.receipt(j)
	}
	// A client closing its dialog cannot cancel persistence after the hold commits.
	work, cancel := context.WithTimeout(context.WithoutCancel(ctx), 55*time.Second)
	defer cancel()
	v.invalidate(work, j)
	if matched {
		input.ReferenceSeconds = spec.ReferenceSeconds
	} else {
		input.VariantID = ""
	}
	result, e := s.exchangeVideo(work, o.account, "", &input)
	if e != nil {
		result = asyncvideo.Result{Status: asyncvideo.Unknown}
		if errors.Is(e, asyncvideo.ErrConfig) || errors.Is(e, asyncvideo.ErrRequest) {
			result.Status = asyncvideo.Failed
		}
	}
	if j.MonoMedia {
		j.VendorResolvedModel = result.ResolvedModel
		j.Spend = result.Spend
	}
	if result.ID != "" && (result.Status == asyncvideo.Completed || result.Status == asyncvideo.Failed) {
		// Persist a recoverable upstream handle before attempting final settlement.
		j, err = v.jobs.UpdateVideo(work, j, asyncvideo.Running, result.ID, "")
		if err != nil {
			return VideoReceipt{}, err
		}
	}
	saved, err := v.apply(work, j, result)
	if err != nil {
		return VideoReceipt{}, err
	}
	return v.receipt(saved)
}

func (v *VideoRuntime) apply(ctx context.Context, j VideoJob, r asyncvideo.Result) (VideoJob, error) {
	// A completed provider receipt can still point to an unsupported origin.
	// Keep the hold for reconciliation instead of charging for a blocked URL.
	if j.MonoMedia && r.ResolvedModel != "" {
		j.VendorResolvedModel = r.ResolvedModel
	}
	if j.MonoMedia && r.Status == asyncvideo.Failed {
		j.RefundedCNY = r.RefundedCNY
	}
	if j.MonoMedia && r.Spend != nil {
		j.Spend = r.Spend
	}
	if (j.MonoMedia || ManagedVideo(j.Model)) && r.Status == asyncvideo.Completed && (!v.gateway.allowedVideoMedia(r.URL, j.MonoMedia) || videoExpired(r.ExpiresAt) || (j.MonoMedia && r.ExpiresAt == 0)) {
		r.Status = asyncvideo.Unknown
	}
	if j.Variant != "" && r.Status == asyncvideo.Completed {
		validation, stop := context.WithTimeout(ctx, 35*time.Second)
		valid := v.validateMonoVideo(validation, &j, r)
		stop()
		if !valid {
			r.Status = asyncvideo.Failed
		}
		// A late decoder timeout must not prevent the final settlement.
		persist, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		ctx = persist
	}
	var ciphertext string
	if r.Status == asyncvideo.Completed {
		j.ExpiresAt = r.ExpiresAt
	}
	if r.Status == asyncvideo.Completed {
		if !asyncvideo.PublicURL(r.URL) {
			return j, asyncvideo.ErrUncertain
		}
		var err error
		ciphertext, err = v.cipher.Encrypt("video:" + j.ID + "\n" + r.URL)
		if err != nil {
			return j, err
		}
	}
	saved, err := v.jobs.UpdateVideo(ctx, j, r.Status, r.ID, ciphertext)
	if err == nil && (saved.Status == asyncvideo.Failed || saved.Status == asyncvideo.Completed) {
		v.invalidate(ctx, saved)
	}
	return saved, err
}

// PollOne only issues GET. Missing submission receipts require reconciliation.
func (v *VideoRuntime) PollOne(ctx context.Context) (bool, error) {
	work, cancel := context.WithTimeout(ctx, 55*time.Second)
	defer cancel()
	j, err := v.jobs.ClaimVideo(work)
	if errors.Is(err, ErrVideoNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	r := asyncvideo.Result{ID: j.UpstreamID, Status: asyncvideo.Unknown}
	if j.UpstreamID != "" && j.Attempts <= 240 {
		a, e := v.gateway.accountRepo.GetByID(work, j.AccountID)
		switch {
		case e != nil && !errors.Is(e, ErrAccountNotFound):
			r.Status = asyncvideo.Running
		case e == nil && a != nil && a.ID == j.AccountID && a.IsActive() && a.Schedulable && a.IsOpenAIApiKey() && a.IsVideoOnly() && a.matchesSchedulingGroup(&j.GroupID) && a.receiptProtocol() == j.MonoMedia && videoFingerprint(a) == j.Fingerprint:
			if cfg, ce := a.videoConfig(); ce == nil && cfg.Enabled {
				result, pe := v.gateway.exchangeVideo(work, a, j.UpstreamID, nil)
				if pe == nil {
					r = result
				} else if errors.Is(pe, asyncvideo.ErrUncertain) {
					r.Status = asyncvideo.Running
				}
			}
		}
	}
	_, err = v.apply(work, j, r)
	return true, err
}
