package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/asyncvideo"
	"github.com/Wei-Shaw/sub2api/internal/pkg/monomedia"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	_ "golang.org/x/image/webp"
)

const monoImageSize = "1024x1024"
const monoImageVariant = "sr-square-1k"

func imageSelection() monomedia.Selection {
	return monomedia.Selection{Group: "特价生图专线", Model: monoImageModel, Quality: "1k", Ratio: "1:1"}
}

const monoImageLimit = 12 << 20

var (
	ErrImagePriceChanged = errors.New("refresh the image price before submitting")
	errMonoRequest       = errors.New("unsupported image model, price or parameters")
	errMonoResult        = errors.New("image result unavailable")
	monoImageID          = regexp.MustCompile(`^img_[a-zA-Z0-9_-]{1,124}$`)
)

// The published quote, moderation and upstream request must describe the
// same single image. Do not pass through unvalidated native options.
func validMonoImage(r *OpenAIImagesRequest) bool {
	if r == nil || r.Endpoint != openAIImagesGenerationsEndpoint || r.Multipart || r.Model != monoImageModel || r.N != 1 || r.Stream || r.Prompt == "" || r.Size != monoImageSize || len(r.Body) > 128<<10 {
		return false
	}
	var in struct {
		VariantID string `json:"variant_id"`
		Ratio     string `json:"aspect_ratio"`
		Model     string `json:"model"`
		Prompt    string `json:"prompt"`
		Size      string `json:"size"`
		Quality   string `json:"quality"`
		N         int    `json:"n"`
		Format    string `json:"response_format"`
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(r.Body, &fields) != nil {
		return false
	}
	for key, value := range fields {
		if key != strings.ToLower(key) || string(value) == "null" {
			return false
		}
	}
	in.N = 1
	d := json.NewDecoder(bytes.NewReader(r.Body))
	d.DisallowUnknownFields()
	if d.Decode(&in) != nil || (fields["aspect_ratio"] != nil && in.Ratio != "1:1") || (fields["variant_id"] != nil && (fields["n"] == nil || in.VariantID != monoImageVariant || in.Quality != "1k" || in.Format != "b64_json")) {
		return false
	}
	return in.Model == r.Model && strings.TrimSpace(in.Prompt) == r.Prompt && in.N == 1 && in.Size == r.Size && (in.Quality == "" || in.Quality == "1k") && (in.Format == "" || in.Format == "b64_json")
}
func isMonoImageBase(a *Account) bool {
	return a.receiptProtocol()
}
func monoImageAccount(ctx context.Context, a *Account, gid int64) bool {
	if !isMonoImageBase(a) || !a.IsOpenAIApiKey() || a.ProxyID != nil || a.GetOpenAIApiKey() == "" || len(a.GroupIDs) != 1 || a.GroupIDs[0] != gid || !a.IsSchedulableForModelWithContext(ctx, monoImageModel) || !a.SupportsOpenAIImageSizeTier("1K") {
		return false
	}
	mapping := a.GetModelMapping()
	return len(mapping) == 1 && mapping[monoImageModel] == monoImageModel
}

// Require a dedicated group with explicit per-image pricing and no
// conflicting model overrides or fallback to a GPT image tariff.
func monoImagePrice(g *Group) float64 {
	if g == nil || !g.IsActive() || g.Platform != PlatformOpenAI || g.SubscriptionType != SubscriptionTypeStandard || !GroupAllowsImageGeneration(g) || !g.ModelAllowlistEnabled() || len(g.ModelAllowlist.Models) != 1 || g.ModelAllowlist.Models[0] != monoImageModel || !g.ImageCountBilling || !g.ImageRateIndependent || g.ImageRateMultiplier != 1 || g.ImagePrice1K == nil || len(g.ModelPricing) > 0 {
		return 0
	}
	p := *g.ImagePrice1K
	fen, err := monomedia.EstimateFen(imageSelection())
	if p != float64(legacyImageRetailFen)/100 || err != nil || fen != 16 {
		return 0
	}
	return p
}

type UserImageModel struct {
	Variants       []MediaVariant     `json:"variants"`
	DisabledReason string             `json:"disabled_reason"`
	PriceCNY       float64            `json:"price_cny,omitempty"`
	GroupID        int64              `json:"group_id"`
	GroupName      string             `json:"group_name"`
	Model          string             `json:"model"`
	MediaType      string             `json:"media_type"`
	Brand          string             `json:"brand"`
	IconKey        string             `json:"icon_key"`
	Unit           string             `json:"unit"`
	Prices         map[string]float64 `json:"prices"`
	Sizes          []string           `json:"sizes"`
	Qualities      []string           `json:"qualities"`
	SupportsEdit   bool               `json:"supports_edit"`
	MaxImages      int                `json:"max_images"`
	Available      bool               `json:"available"`
}

func (s *OpenAIGatewayService) UserImageModels(ctx context.Context, keys *APIKeyService, uid int64, lang string) ([]UserImageModel, error) {
	if uid <= 0 || s == nil || s.accountRepo == nil || keys == nil {
		return nil, errMonoRequest
	}
	groups, err := keys.GetAvailableGroups(ctx, uid)
	if err != nil {
		return nil, err
	}
	return s.imageOffers(ctx, groups, lang)
}

func (s *OpenAIGatewayService) KeyImageModels(ctx context.Context, k *APIKey, lang string) ([]UserImageModel, error) {
	if s == nil || s.accountRepo == nil || !k.AsyncVideoGroup() || k.ID <= 0 || k.UserID <= 0 || k.User == nil || k.User.ID != k.UserID || !k.User.IsActive() || !k.User.CanBindGroup(k.Group.ID, k.Group.IsExclusive) {
		return nil, errMonoRequest
	}
	return s.imageOffers(ctx, []Group{*k.Group}, lang)
}
func (s *OpenAIGatewayService) imageOffers(ctx context.Context, groups []Group, lang string) ([]UserImageModel, error) {
	out := make([]UserImageModel, 0)
	for i := range groups {
		g := &groups[i]
		if !g.ModelAllowlistEnabled() || !g.ImageCountBilling || !g.ImageRateIndependent {
			continue
		}
		mult, err := s.mediaBalanceMultiplier(ctx)
		if err != nil {
			return nil, err
		}
		if mult != 1 {
			continue
		}
		accounts, e := s.accountRepo.ListByGroup(ctx, g.ID)
		if e != nil {
			return nil, e
		}
		// Keep an account's variants together. Never join two suppliers'
		// different delivery constraints into a single apparent offer.
		seen := make(map[string]bool)
		for j := range accounts {
			byModel := make(map[string][]monomedia.SKU)
			var names []string
			for _, spec := range monoImageSKUs(ctx, &accounts[j], g) {
				if seen[spec.Model] {
					continue
				}
				if len(byModel[spec.Model]) == 0 {
					names = append(names, spec.Model)
				}
				byModel[spec.Model] = append(byModel[spec.Model], spec)
			}
			for _, name := range names {
				out = append(out, imageRow(g, lang, byModel[name]))
				seen[name] = true
			}
		}
	}
	return out, nil
}

type monoImageReply struct {
	ID      string `json:"id"`
	Model   string `json:"model"`
	Status  string `json:"status"`
	Expires int64  `json:"expires_at"`
	Data    []struct {
		URL    string `json:"url"`
		Base64 string `json:"b64_json"`
	} `json:"data"`
}

func (s *OpenAIGatewayService) monoRead(req *http.Request, a *Account, maxBytes int64) ([]byte, int, error) {
	resp, err := s.httpUpstream.Do(req, "", a.ID, a.Concurrency)
	if errors.Is(err, context.DeadlineExceeded) {
		return nil, 0, context.DeadlineExceeded
	}
	if err != nil || resp == nil || resp.Body == nil {
		return nil, 0, errMonoResult
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.ContentLength > maxBytes {
		return nil, 0, errMonoResult
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if errors.Is(err, context.DeadlineExceeded) {
		return nil, 0, context.DeadlineExceeded
	}
	if err != nil || int64(len(data)) > maxBytes {
		return nil, 0, errMonoResult
	}
	if req.Header.Get("Authorization") == "" {
		kind, _, _ := strings.Cut(resp.Header.Get("Content-Type"), ";")
		if (kind != "image/png" && kind != "image/jpeg" && kind != "image/webp") || http.DetectContentType(data) != kind {
			return nil, 0, errMonoResult
		}
	}
	return data, resp.StatusCode, nil
}
func (s *OpenAIGatewayService) monoImageBytes(ctx context.Context, a *Account, r monoImageReply, p *ImagePurchase, spec monomedia.SKU) ([]byte, error) {
	if len(r.Data) != 1 || videoExpired(r.Expires) {
		return nil, errMonoResult
	}
	item := r.Data[0]
	var data []byte
	var err error
	switch {
	case item.URL != "" && item.Base64 == "":
		u, e := url.Parse(item.URL)
		if e != nil || !asyncvideo.PublicURL(item.URL) || u.Host != monoMediaHost || u.Scheme != "https" || r.Expires == 0 {
			return nil, errMonoResult
		}
		if _, e = s.validateOutboundURL(item.URL); e != nil {
			return nil, errMonoResult
		}
		req, e := http.NewRequestWithContext(ctx, http.MethodGet, item.URL, nil)
		if e != nil {
			return nil, errMonoResult
		}
		var code int
		data, code, err = s.monoRead(req, a, monoImageLimit)
		if err != nil {
			return nil, err
		}
		if code != 200 {
			return nil, errMonoResult
		}
	case item.Base64 != "" && item.URL == "":
		data, err = base64.StdEncoding.DecodeString(item.Base64)
	default:
		return nil, errMonoResult
	}
	if err != nil || len(data) > monoImageLimit {
		return nil, errMonoResult
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || !spec.AcceptFormat(format) || !staticImage(data, format) {
		return nil, errMonoResult
	}
	p.Width, p.Height = config.Width, config.Height
	if config.Width != spec.Width || config.Height != spec.Height {
		p.State = "size_mismatch"
		return nil, errMonoResult
	}
	if _, _, err = image.Decode(bytes.NewReader(data)); err != nil {
		return nil, errMonoResult
	}
	return data, nil
}

// One POST. A deferred response can only be followed with authenticated
// GETs to the original endpoint, never a redirect or a second submission.
func (s *OpenAIGatewayService) monoGenerate(ctx context.Context, a *Account, prompt string, p *ImagePurchase, spec monomedia.SKU, assets []monomedia.Asset) ([]byte, error) {
	ctx = WithHTTPUpstreamPublicHostsOnly(WithHTTPUpstreamRedirectsDisabled(ctx))
	base, err := s.validateUpstreamBaseURL(a.GetCredential("base_url"))
	if err != nil || !a.receiptProtocol() {
		return nil, errMonoRequest
	}
	endpoint := buildOpenAIImagesGenerationsURLForMono(base)
	body, err := spec.ImageBody(prompt, assets)
	if err != nil {
		return nil, errMonoRequest
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, errMonoRequest
	}
	req.GetBody = nil
	req.Header.Set("Content-Type", "application/json")
	id := ""
	for {
		req.Header.Set("Authorization", "Bearer "+a.GetOpenAIApiKey())
		data, code, e := s.monoRead(req, a, 17<<20)
		if e != nil {
			return nil, e
		}
		if !p.capture(data, a.GetOpenAIApiKey()) {
			return nil, errMonoResult
		}
		if err := p.save(ctx, s.video.jobs, "acknowledged"); err != nil {
			return nil, err
		}
		p.State = "invalid_result"
		var r monoImageReply
		if (code != 200 && code != 202) || json.Unmarshal(data, &r) != nil || r.ID != p.UpstreamID || r.Model != "" && r.Model != spec.Model {
			return nil, errMonoResult
		}
		if code == 200 && (r.Status == "" || r.Status == "succeeded" || r.Status == "completed") {
			if len(r.Data) == 1 && r.Data[0].URL != "" {
				p.State = "download_failed"
			}
			var terminal ImagePurchase
			if (spec.ID != monoImageVariant || spec.RetailFen > 0) && (!terminal.capture(data, a.GetOpenAIApiKey()) || terminal.Cost == nil || *terminal.Cost != float64(spec.Fen)/100 || p.Cost == nil || *p.Cost != *terminal.Cost) {
				p.State = "invalid_result"
				return nil, errMonoResult
			}
			return s.monoImageBytes(ctx, a, r, p, spec)
		}
		pending := r.Status == "queued" || r.Status == "processing" || r.Status == "in_progress" || code == 202 && r.Status == ""
		if len(r.Data) > 0 || !pending {
			return nil, errMonoResult
		}
		id = r.ID
		p.State = "unknown"
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(4 * time.Second):
		}
		req, err = http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"/"+id, nil)
		if err != nil {
			return nil, errMonoResult
		}
	}
}
func buildOpenAIImagesGenerationsURLForMono(base string) string {
	return strings.TrimSuffix(strings.TrimSuffix(base, "/"), "/v1") + "/v1/images/generations"
}
func (s *OpenAIGatewayService) forwardMonoImage(ctx context.Context, c *gin.Context, a *Account, r *OpenAIImagesRequest) (*OpenAIForwardResult, error) {
	k := getAPIKeyFromContext(c)
	if k == nil || !k.AsyncVideoGroup() || k.User == nil || !k.User.IsActive() || k.User.ID != k.UserID || !k.User.CanBindGroup(k.Group.ID, k.Group.IsExclusive) || !r.parseMono() {
		return nil, errMonoRequest
	}
	spec, ok := r.mono.match(monoImageSKUs(ctx, a, k.Group))
	if !ok {
		return nil, errMonoRequest
	}
	price := imageRetail(k.Group, spec.Model, spec.Size())
	if price <= 0 || (spec.RetailFen > 0 && price != float64(spec.RetailFen)/100) {
		return nil, ErrImagePriceChanged
	}
	if spec.RetailFen > 0 || c.GetHeader("X-Image-Expected-Cost") != "" {
		if !matchesImagePrice(c.Request.Header.Values("X-Image-Expected-Cost"), price) {
			return nil, ErrImagePriceChanged
		}
	}
	mult, e := s.mediaBalanceMultiplier(ctx)
	if e != nil || mult != 1 {
		return nil, errMonoRequest
	}
	start := time.Now()
	work, stop := detachUpstreamContext(ctx, s.openAIImageDrainTimeout())
	defer stop()
	work, cancel := context.WithTimeout(work, 180*time.Second)
	defer cancel()
	token := monoToken(c.Request.Header)
	if token == "" || k.UserID <= 0 || k.ID <= 0 || s.video == nil || s.video.jobs == nil {
		return nil, errMonoRequest
	}
	if !s.checkMonoAssets(work, a, spec, r.mono.Assets) {
		return nil, errMonoRequest
	}
	p := ImagePurchase{RequestID: "image:" + uuid.NewString(), TokenHash: token, UserID: k.UserID, KeyID: k.ID, GroupID: *k.GroupID, AccountID: a.ID, Model: r.Model, Size: r.Size, State: "unknown"}
	fresh, err := s.video.jobs.ClaimImagePurchase(ctx, p)
	if err != nil || !fresh {
		return nil, ErrImageReconcile
	}
	img, err := s.monoGenerate(work, a, r.Prompt, &p, spec, r.mono.Assets)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(work.Err(), context.DeadlineExceeded) {
			p.State = "timeout"
		}
		if p.State == "acknowledged" {
			p.State = "unknown"
		}
		if e := p.save(ctx, s.video.jobs, p.State); e != nil {
			return nil, e
		}
		return nil, ErrImageReconcile
	}
	if err := p.save(ctx, s.video.jobs, "validated"); err != nil {
		return nil, err
	}
	c.Header("Cache-Control", "private, no-store")
	c.JSON(200, gin.H{"created": time.Now().Unix(), "data": []gin.H{{"b64_json": base64.StdEncoding.EncodeToString(img)}}})
	return &OpenAIForwardResult{mediaCharge: price, RequestID: p.RequestID, Model: spec.Model, UpstreamModel: spec.Model, ImageEndpoint: true, ImageCount: 1, ImageSize: normalizeOpenAIImageSizeTier(spec.Size()), ImageInputSize: spec.Size(), ImageOutputSizes: []string{spec.Size()}, Duration: time.Since(start)}, nil
}
