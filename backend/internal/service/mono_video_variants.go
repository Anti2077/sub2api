package service

import (
	"context"
	"crypto/sha256"
	"fmt"
	"slices"

	"github.com/Wei-Shaw/sub2api/internal/pkg/asyncvideo"
	"github.com/Wei-Shaw/sub2api/internal/pkg/monomedia"
	"github.com/shopspring/decimal"
)

// The tariff's costs are a procurement ceiling per retail unit. SKU.Fen pins
// the entire supplier quote including any clip surcharge. Only the latter
// enters the reservation. A receipt is recorded independently of both.
func monoVideoCatalog(a *Account, t asyncvideo.Tariff, public asyncvideo.Model) asyncvideo.Model {
	filtered := map[string]float64{}
	for _, spec := range a.mediaSKUs() {
		if spec.Model != public.Model || spec.Kind() != "video" || public.Format != "prompt" {
			continue
		}
		p := public.Prices[spec.Quality]
		units := 1
		if public.Unit == "second" {
			units = spec.Seconds
		}
		charge := videoTotal(p, units)
		ceiling := videoTotal(t.Costs[spec.Quality], units)
		cost := float64(spec.Fen) / 100
		if pinned := videoSpecs[spec.Model]; charge <= cost || spec.RetailFen == 0 && ceiling < cost || pinned.Retail > 0 && (charge != pinned.Retail || public.Unit != "request" || spec.Quality != pinned.Resolution) {
			continue
		}
		filtered[spec.Quality] = p
		public.SKUs = append(public.SKUs, spec)
	}
	public.Prices = filtered
	return public
}

func videoTotal(rate float64, n int) float64 {
	return decimal.NewFromFloat(rate).Mul(decimal.NewFromInt(int64(n))).InexactFloat64()
}

func monoVideoInfo(m asyncvideo.Model) *VideoCapabilities {
	_, brand, icon := MediaCategory(m.Model)
	c := &VideoCapabilities{MediaType: "video", Brand: brand, IconKey: icon, Available: true}
	for _, s := range m.SKUs {
		price := m.Prices[s.Quality]
		total := price
		if m.Unit == "second" {
			total = videoTotal(price, s.Seconds)
		}
		c.Variants = append(c.Variants, MediaVariant{ID: s.ID, Mode: s.Mode(), Resolution: s.Quality, Seconds: s.Seconds, Ratio: s.Ratio, Assets: s.Rules(), Unit: m.Unit, Price: price, Cost: total, TotalCost: total, PriceCNY: price, TotalCNY: total, Available: true})
		if !slices.Contains(c.Resolutions, s.Quality) {
			c.Resolutions = append(c.Resolutions, s.Quality)
		}
		if !slices.Contains(c.Durations, s.Seconds) {
			c.Durations = append(c.Durations, s.Seconds)
		}
		if !slices.Contains(c.Ratios, s.Ratio) {
			c.Ratios = append(c.Ratios, s.Ratio)
		}
		c.SupportsImage = c.SupportsImage || s.Images > 0
	}
	return c
}

func (o videoOffer) matchMono(r asyncvideo.Request) (monomedia.SKU, bool) {
	for _, s := range o.public.SKUs {
		if s.ID == r.VariantID && s.Model == r.Model && s.Quality == r.Resolution && s.Seconds == r.Length() && s.Ratio == r.Ratio && len(r.Content)+len(r.Images) == 0 && s.MatchAssets(r.Assets) {
			return s, true
		}
	}
	return monomedia.SKU{}, false
}

func (v *VideoRuntime) validateMonoVideo(ctx context.Context, j *VideoJob, r asyncvideo.Result) bool {
	if r.Model != "" && r.Model != j.Model || r.Spend == nil || *r.Spend != j.Quote.Purchase {
		return false
	}
	data, mime, err := v.gateway.fetchMono(ctx, j.AccountID, r.URL, 128<<20, []string{"video/mp4", "application/octet-stream"})
	if err != nil {
		return false
	}
	if _, ok := probeMono(ctx, data, mime, j.Width, j.Height, j.Seconds); !ok || videoExpired(r.ExpiresAt) {
		return false
	}
	j.Digest = fmt.Sprintf("%x", sha256.Sum256(data))
	return true
}
