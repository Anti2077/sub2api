package service

import (
	"slices"

	"github.com/Wei-Shaw/sub2api/internal/pkg/asyncvideo"
	"github.com/Wei-Shaw/sub2api/internal/pkg/monomedia"
)

const MediaCatalogExtraKey = "media_catalog"

// Presence is authoritative even when invalid or disabled. Only accounts
// without the new key are eligible for legacy endpoint detection.
func (a *Account) mediaCatalog() (monomedia.Catalog, bool) {
	if a == nil {
		return monomedia.Catalog{}, false
	}
	raw, present := a.Extra[MediaCatalogExtraKey]
	if !present {
		return monomedia.Catalog{}, false
	}
	c, err := monomedia.ReadCatalog(raw)
	_, old := a.Extra[MonoVariantsExtraKey]
	_, adapter := a.Extra[VideoAdapterExtraKey]
	_, endpointErr := asyncvideo.Endpoint(a.GetCredential("base_url"))
	if c.Type == "image" && slices.ContainsFunc(c.Variants, func(s monomedia.SKU) bool { return s.ID == monoImageVariant }) {
		return monomedia.Catalog{}, true
	}
	if err != nil || old || adapter || endpointErr != nil || a.ProxyID != nil || !a.IsOpenAIApiKey() || a.GetOpenAIApiKey() == "" {
		return monomedia.Catalog{}, true
	}
	return c, true
}

func (a *Account) receiptProtocol() bool {
	if c, ok := a.mediaCatalog(); ok {
		return c.Enabled && c.Protocol == monomedia.ReceiptV1
	}
	return a != nil && asyncvideo.IsMono(a.GetCredential("base_url"))
}

func (a *Account) mediaSKUs() []monomedia.SKU {
	if c, ok := a.mediaCatalog(); ok {
		if c.Enabled {
			return c.Variants
		}
		return nil
	}
	return monomedia.Parse(a.Extra[MonoVariantsExtraKey])
}

// Build the existing tariff view for reservation and UI from one source.
// An exact variant supplies the full supplier quote before reservation.
func catalogVideoConfig(c monomedia.Catalog) asyncvideo.Config {
	var cfg asyncvideo.Config
	if !c.Enabled || c.Type != "video" {
		return cfg
	}
	cfg.Enabled = true
	for _, s := range c.Variants {
		i := slices.IndexFunc(cfg.Models, func(t asyncvideo.Tariff) bool { return t.Model.Model == s.Model })
		if i < 0 {
			i = len(cfg.Models)
			cfg.Models = append(cfg.Models, asyncvideo.Tariff{Model: asyncvideo.Model{Model: s.Model, Unit: s.Unit, Format: "prompt", Prices: map[string]float64{}}})
		}
		t := cfg.Models[i]
		t.Prices[s.Quality] = float64(s.RetailFen) / 100
	}
	return cfg
}
