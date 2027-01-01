package service

import (
	"context"
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/asyncvideo"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/monomedia"
)

const VideoAdapterExtraKey = "video_adapter"

// IsVideoOnly is also used on the compact account scheduler projection.
// Malformed opt-ins must never fall through to the normal text gateway.
func (a *Account) IsVideoOnly() bool {
	if a == nil {
		return false
	}
	if raw, ok := a.Extra[MediaCatalogExtraKey]; ok {
		c, err := monomedia.ReadCatalog(raw)
		_, legacy := a.Extra[VideoAdapterExtraKey]
		_, variants := a.Extra[MonoVariantsExtraKey]
		return err != nil || variants || legacy || !c.Enabled || c.Type != "image"
	}
	raw := a.Extra[VideoAdapterExtraKey]
	if raw == nil {
		return false
	}
	m, ok := raw.(map[string]any)
	if !ok {
		return true
	}
	enabled, ok := m["enabled"].(bool)
	return !ok || enabled
}

func (a *Account) videoConfig() (asyncvideo.Config, error) {
	if c, ok := a.mediaCatalog(); ok {
		if c.Protocol == "" {
			return asyncvideo.Config{}, asyncvideo.ErrConfig
		}
		return catalogVideoConfig(c), nil
	}
	cfg, err := asyncvideo.Parse(a.Extra[VideoAdapterExtraKey])
	if err != nil || !cfg.Enabled {
		return cfg, err
	}
	if !a.IsOpenAIApiKey() || strings.TrimSpace(a.GetOpenAIApiKey()) == "" {
		return asyncvideo.Config{}, asyncvideo.ErrConfig
	}
	if _, err = asyncvideo.Endpoint(a.GetCredential("base_url")); err != nil {
		return asyncvideo.Config{}, err
	}
	return cfg, nil
}

func (s *adminServiceImpl) validateVideoAccount(ctx context.Context, a *Account, groups []int64) error {
	if c, ok := a.mediaCatalog(); ok {
		if c.Protocol == "" {
			return infraerrors.BadRequest("INVALID_MEDIA_CATALOG", "Unsupported media protocol or invalid media variants")
		}
		if !c.Enabled {
			return nil
		}
		if len(groups) != 1 {
			return infraerrors.BadRequest("INVALID_MEDIA_GROUP", "Select one dedicated media group")
		}
	} else if a.Extra[VideoAdapterExtraKey] == nil {
		return nil
	}
	cfg, err := a.videoConfig()
	if err != nil || cfg.Enabled != a.IsVideoOnly() {
		return infraerrors.BadRequest("INVALID_VIDEO_ADAPTER", "Check the video API key, HTTPS endpoint, model names and price tiers")
	}
	if !cfg.Enabled {
		return nil
	}
	invalidGroup := infraerrors.BadRequest("INVALID_VIDEO_GROUP", "Select one standard OpenAI group for video")
	if len(groups) != 1 {
		return invalidGroup
	}
	g, err := s.groupRepo.GetByID(ctx, groups[0])
	if err != nil {
		return err
	}
	if g == nil || g.Platform != PlatformOpenAI || g.SubscriptionType != SubscriptionTypeStandard {
		return invalidGroup
	}
	return nil
}

// exchangeVideo never passes client headers, cookies or the client API key to
// the vendor. Only the explicitly configured account may submit or poll.
func (s *OpenAIGatewayService) exchangeVideo(ctx context.Context, a *Account, id string, input *asyncvideo.Request) (asyncvideo.Result, error) {
	base := a.GetCredential("base_url")
	if _, err := s.validateUpstreamBaseURL(base); err != nil {
		return asyncvideo.Result{}, asyncvideo.ErrConfig
	}
	proxy := ""
	if a.ProxyID != nil {
		if a.Proxy == nil {
			return asyncvideo.Result{}, asyncvideo.ErrConfig
		}
		proxy = a.Proxy.URL()
		if proxy == "" {
			return asyncvideo.Result{}, asyncvideo.ErrConfig
		}
	}
	ctx = WithHTTPUpstreamPublicHostsOnly(WithHTTPUpstreamRedirectsDisabled(ctx))
	return asyncvideo.ExchangeProtocol(ctx, func(req *http.Request) (*http.Response, error) {
		return s.httpUpstream.Do(req, proxy, a.ID, a.Concurrency)
	}, base, a.GetOpenAIApiKey(), id, input, a.receiptProtocol())
}
