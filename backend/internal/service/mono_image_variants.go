package service

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/monomedia"
)

const legacyImageRetailFen = 20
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
	if d.Decode(&in) != nil || in.ID == "" || in.ID == monoImageVariant || in.Model != r.Model || in.Size != r.Size || in.N != 1 || in.Format != "b64_json" || strings.TrimSpace(in.Prompt) != r.Prompt || in.Ratio == "" || in.Quality == "" || len(in.Assets) > 50 {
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
func matchesImagePrice(values []string, price float64) bool {
	if price <= 0 || len(values) != 1 || len(values[0]) > 32 {
		return false
	}
	n, err := strconv.ParseFloat(values[0], 64)
	return err == nil && n == price
}
func imageRetail(g *Group, model, size string) float64 {
	if g == nil || !g.IsActive() || g.Platform != PlatformOpenAI || g.SubscriptionType != SubscriptionTypeStandard || !GroupAllowsImageGeneration(g) || !g.ModelAllowlistEnabled() || !slices.Contains(g.ModelAllowlist.Models, model) || !g.ImageCountBilling || !g.ImageRateIndependent || g.ImageRateMultiplier != 1 || len(g.ModelPricing) > 0 {
		return 0
	}
	tier, ok := ClassifyImageBillingTier(size)
	p := g.GetImagePrice(tier)
	if !ok || p == nil || !(*p > 0 && *p <= 1e8) {
		return 0
	}
	return *p
}
func monoImageSKUs(ctx context.Context, a *Account, g *Group) []monomedia.SKU {
	if g == nil || !isMonoImageBase(a) || !a.IsOpenAIApiKey() || a.IsVideoOnly() || a.ProxyID != nil || a.GetOpenAIApiKey() == "" || len(a.GroupIDs) != 1 || a.GroupIDs[0] != g.ID {
		return nil
	}
	_, configured := a.Extra[MonoVariantsExtraKey]
	_, explicit := a.Extra[MediaCatalogExtraKey]
	if !configured && !explicit {
		if monoImagePrice(g) > 0 && monoImageAccount(ctx, a, g.ID) {
			return []monomedia.SKU{legacyImageSKU()}
		}
		return nil
	}
	mapping := a.GetModelMapping()
	var out []monomedia.SKU
	for _, s := range a.mediaSKUs() {
		tier := normalizeOpenAIImageSizeTier(s.Size())
		price := imageRetail(g, s.Model, s.Size())
		retail := s.RetailFen
		// Legacy offers retain the dedicated-group and fixed-rate checks.
		// New catalogs bind every product to its own exact allowlist and mapping.
		legacy := !explicit || monomedia.Kind(s.Model) != ""
		if legacy && (len(mapping) != 1 || len(g.ModelAllowlist.Models) != 1 || (explicit && retail != legacyImageRetailFen)) {
			continue
		}
		if !explicit {
			retail = legacyImageRetailFen
		}
		if s.ID == monoImageVariant || s.Kind() != "image" || price != float64(retail)/100 || s.Fen >= retail || mapping[s.Model] != s.Model || !a.IsSchedulableForModelWithContext(ctx, s.Model) || !a.SupportsOpenAIImageSizeTier(tier) {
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
	_, brand, icon := MediaCategory(m)
	price := imageRetail(g, m, specs[0].Size())
	row := UserImageModel{PriceCNY: price, GroupID: g.ID, GroupName: g.I18n.LocalizeName(lang, g.Name), Model: m, MediaType: "image", Brand: brand, IconKey: icon, Unit: "image", Prices: map[string]float64{}, MaxImages: 1, Available: true}
	for _, s := range specs {
		price = imageRetail(g, m, s.Size())
		if row.PriceCNY != price {
			row.PriceCNY = 0
		}
		row.Variants = append(row.Variants, MediaVariant{ID: s.ID, Mode: s.Mode(), Size: s.Size(), Quality: s.Quality, Ratio: s.Ratio, N: 1, Unit: "image", Assets: s.Rules(), Price: price, PriceCNY: price, Cost: price, TotalCost: price, TotalCNY: price, Available: true})
		row.Prices[s.Size()] = price
		if !slices.Contains(row.Sizes, s.Size()) {
			row.Sizes = append(row.Sizes, s.Size())
		}
		if !slices.Contains(row.Qualities, s.Quality) {
			row.Qualities = append(row.Qualities, s.Quality)
		}
		row.SupportsEdit = row.SupportsEdit || s.Images > 0
	}
	return row
}
