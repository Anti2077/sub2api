package service

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/monomedia"
)

const MonoVariantsExtraKey = "mono_variants"

func isMonoImageModel(m string) bool { return monomedia.Kind(m) == "image" }
func legacyImageSKU() monomedia.SKU {
	return monomedia.SKU{ID: monoImageVariant, Group: imageSelection().Group, Model: monoImageModel, Quality: "1k", Ratio: "1:1", Width: 1024, Height: 1024, Formats: []string{"png", "jpeg"}, Fen: 16}
}

type monoInput struct {
	ID      string            `json:"variant_id"`
	Model   string            `json:"model"`
	Size    string            `json:"size"`
	Quality string            `json:"quality"`
	Ratio   string            `json:"aspect_ratio"`
	Prompt  string            `json:"prompt"`
	N       int               `json:"n"`
	Format  string            `json:"response_format"`
	Assets  []monomedia.Asset `json:"assets,omitempty"`
}

func (r *OpenAIImagesRequest) parseMono() bool {
	if validMonoImage(r) {
		r.mono = &monoInput{ID: monoImageVariant, Model: r.Model, Quality: "1k", Size: r.Size, Ratio: "1:1"}
		return true
	}
	if r.Endpoint != openAIImagesGenerationsEndpoint || r.Multipart || r.N != 1 || r.Stream || r.Prompt == "" || len(r.Body) > 128<<10 {
		return false
	}
	var in monoInput
	d := json.NewDecoder(bytes.NewReader(r.Body))
	d.DisallowUnknownFields()
	if d.Decode(&in) != nil || !strings.HasPrefix(in.ID, "mono-") || in.Model != r.Model || in.Size != r.Size || in.N != 1 || in.Format != "b64_json" || strings.TrimSpace(in.Prompt) != r.Prompt || in.Ratio == "" || in.Quality == "" || len(in.Assets) > 50 {
		return false
	}
	r.InputImageURLs = nil
	for _, a := range in.Assets {
		if a.Type != "image" || a.Role != "reference" || !monoAssetURL(a.URL) {
			return false
		}
		r.InputImageURLs = append(r.InputImageURLs, a.URL)
	}
	r.mono = &in
	return true
}
func imageGroupPriced(g *Group, model, size string) bool {
	if g == nil || !g.IsActive() || g.Platform != PlatformOpenAI || g.SubscriptionType != SubscriptionTypeStandard || !GroupAllowsImageGeneration(g) || !g.ModelAllowlistEnabled() || len(g.ModelAllowlist.Models) != 1 || g.ModelAllowlist.Models[0] != model || !g.ImageCountBilling || !g.ImageRateIndependent || g.ImageRateMultiplier != 1 || len(g.ModelPricing) > 0 {
		return false
	}
	tier, ok := ClassifyImageBillingTier(size)
	p := g.GetImagePrice(tier)
	return ok && p != nil && *p == .20
}
func monoImageSKUs(ctx context.Context, a *Account, g *Group) []monomedia.SKU {
	if g == nil || !isMonoImageBase(a) || !a.IsOpenAIApiKey() || a.IsVideoOnly() || a.ProxyID != nil || a.GetOpenAIApiKey() == "" || len(a.GroupIDs) != 1 || a.GroupIDs[0] != g.ID {
		return nil
	}
	raw, configured := a.Extra[MonoVariantsExtraKey]
	if !configured {
		if monoImagePrice(g) > 0 && monoImageAccount(ctx, a, g.ID) {
			return []monomedia.SKU{legacyImageSKU()}
		}
		return nil
	}
	mapping := a.GetModelMapping()
	var out []monomedia.SKU
	for _, s := range monomedia.Parse(raw) {
		tier := normalizeOpenAIImageSizeTier(s.Size())
		if !strings.HasPrefix(s.ID, "mono-") || !isMonoImageModel(s.Model) || s.Fen >= 20 || !imageGroupPriced(g, s.Model, s.Size()) || len(mapping) != 1 || mapping[s.Model] != s.Model || !a.IsSchedulableForModelWithContext(ctx, s.Model) || !a.SupportsOpenAIImageSizeTier(tier) {
			continue
		}
		out = append(out, s)
	}
	return out
}
func (i *monoInput) match(specs []monomedia.SKU) (monomedia.SKU, bool) {
	for _, s := range specs {
		if i != nil && s.Model == i.Model && s.ID == i.ID && s.Size() == i.Size && s.Quality == i.Quality && s.Ratio == i.Ratio && s.MatchAssets(i.Assets) {
			return s, true
		}
	}
	return monomedia.SKU{}, false
}
func imageRow(g *Group, lang string, specs []monomedia.SKU) UserImageModel {
	m := specs[0].Model
	kind, brand, icon := MediaCategory(m)
	row := UserImageModel{PriceCNY: .2, GroupID: g.ID, GroupName: g.I18n.LocalizeName(lang, g.Name), Model: m, MediaType: kind, Brand: brand, IconKey: icon, Unit: "image", Prices: map[string]float64{}, MaxImages: 1, Available: true}
	for _, s := range specs {
		row.Variants = append(row.Variants, MediaVariant{ID: s.ID, Mode: s.Mode(), Size: s.Size(), Quality: s.Quality, Ratio: s.Ratio, N: 1, Unit: "image", Assets: s.Rules(), Price: .2, PriceCNY: .2, Cost: .2, TotalCost: .2, TotalCNY: .2, Available: true})
		row.Prices[s.Size()] = .2
		row.Sizes = append(row.Sizes, s.Size())
		row.Qualities = append(row.Qualities, s.Quality)
		row.SupportsEdit = row.SupportsEdit || s.Images > 0
	}
	return row
}
