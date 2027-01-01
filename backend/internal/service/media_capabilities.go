package service

import (
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/asyncvideo"
	"github.com/Wei-Shaw/sub2api/internal/pkg/monomedia"
)

const monoMediaHost = "bd-canvas-migration-sg-20260814-1348939546.cos.ap-singapore.myqcloud.com"
const magiVideoModel = "magi-2-pack"
const monoImageModel = "sr-5.5"

// Only these text-only SKUs have a customer playback policy. A supplier
// catalog entry alone cannot enable an offer or authorize a price.
type videoSpec struct {
	id, brand, icon, resolution string
	seconds                     int
	cost                        float64
}

var videoSpecs = map[string]videoSpec{
	museVideoModel: {"muse-720-5-landscape", "Muse", "muse", "720p", 5, 0.40},
	magiVideoModel: {"magi-1080-7-landscape", "MAGI", "magi", "1080p", 7, 4.68},
}

func ManagedVideo(model string) bool { _, ok := videoSpecs[model]; return ok }
func videoExpired(at int64) bool     { return at != 0 && at <= time.Now().Unix() }
func validManagedInput(r asyncvideo.Request) bool {
	spec, ok := videoSpecs[r.Model]
	return ok && (r.VariantID == "" || r.VariantID == spec.id) && r.Length() == spec.seconds && r.Resolution == spec.resolution && r.Ratio == "16:9" && len(r.Images) == 0 && len(r.Content) == 0
}

func (spec videoSpec) matchesSupplier(model string) bool {
	fen, err := monomedia.EstimateFen(monomedia.Selection{Group: "特价视频专线", Model: model, Quality: spec.resolution, Ratio: "16:9", Seconds: spec.seconds})
	return err == nil && float64(fen)/100 == spec.cost
}

// Public variants contain only retail prices. The balance charge can differ
// from the CNY total on legacy groups with a recharge multiplier.
type MediaVariant struct {
	ID             string           `json:"id"`
	Mode           string           `json:"mode"`
	Size           string           `json:"size,omitempty"`
	Quality        string           `json:"quality,omitempty"`
	N              int              `json:"n,omitempty"`
	Resolution     string           `json:"resolution,omitempty"`
	Seconds        int              `json:"seconds,omitempty"`
	Ratio          string           `json:"ratio"`
	Assets         []monomedia.Rule `json:"assets"`
	Unit           string           `json:"unit"`
	Price          float64          `json:"price"`
	Cost           float64          `json:"cost"`
	PriceCNY       float64          `json:"price_cny"`
	TotalCost      float64          `json:"total_cost"`
	TotalCNY       float64          `json:"total_cny"`
	Available      bool             `json:"available"`
	DisabledReason string           `json:"disabled_reason"`
}

type KeyVideoModel struct {
	asyncvideo.Model
	*VideoCapabilities
}
type VideoCapabilities struct {
	Variants       []MediaVariant `json:"variants"`
	DisabledReason string         `json:"disabled_reason"`
	MediaType      string         `json:"media_type"`
	Brand          string         `json:"brand"`
	IconKey        string         `json:"icon_key"`
	Available      bool           `json:"available"`
	Resolutions    []string       `json:"resolutions"`
	Durations      []int          `json:"durations"`
	Ratios         []string       `json:"ratios"`
	SupportsImage  bool           `json:"supports_image"`
}

func videoModelInfo(m asyncvideo.Model) KeyVideoModel {
	out := KeyVideoModel{Model: m}
	if len(m.SKUs) > 0 {
		out.VideoCapabilities = monoVideoInfo(m)
		return out
	}
	if spec, ok := videoSpecs[m.Model]; ok {
		charge := m.Prices[spec.resolution]
		cny := charge
		if m.Model == museVideoModel {
			cny = musePriceCNY
		}
		variant := MediaVariant{ID: spec.id, Mode: "text_to_video", Resolution: spec.resolution, Seconds: spec.seconds, Ratio: "16:9", Assets: []monomedia.Rule{}, Unit: m.Unit, Price: charge, Cost: charge, TotalCost: charge, PriceCNY: cny, TotalCNY: cny, Available: true}
		out.VideoCapabilities = &VideoCapabilities{Variants: []MediaVariant{variant}, MediaType: "video", Brand: spec.brand, IconKey: spec.icon, Available: true, Resolutions: []string{spec.resolution}, Durations: []int{spec.seconds}, Ratios: []string{"16:9"}}
	}
	return out
}
func VideoCatalogWithCapabilities(ms []asyncvideo.Model) []KeyVideoModel {
	out := make([]KeyVideoModel, 0, len(ms))
	for _, m := range ms {
		out = append(out, videoModelInfo(m))
	}
	return out
}

// Mixed and wildcard groups keep their platform icon.
func MediaCategory(model string) (kind, brand, icon string) {
	if spec, ok := videoSpecs[model]; ok {
		return "video", spec.brand, spec.icon
	}
	if model == monoImageModel {
		return "image", "Seedream", "seedream"
	}
	if kind := monomedia.Kind(model); kind != "" {
		for _, pair := range [][2]string{{"sr-", "Seedream"}, {"sd-", "Seedance"}, {"muse-", "Muse"}, {"kling-", "Kling"}, {"z-img", "ZImage"}, {"wan", "Wan"}, {"magi-", "MAGI"}, {"m-img", "Image2"}, {"gpt-img", "Image2"}, {"nb-", "NanoBanana"}, {"hw", "HappyWan"}} {
			if strings.HasPrefix(model, pair[0]) {
				return kind, pair[1], strings.ToLower(pair[1])
			}
		}
		return kind, "", ""
	}
	if strings.Contains(model, "*") {
		return "", "", ""
	}
	if IsGPTImageGenerationModel(model) {
		return "image", "OpenAI", "openai"
	}
	if isGeminiCompatibleImageModel(model) {
		return "image", "Gemini", "gemini"
	}
	if isGrokImageGenerationModel(model) {
		return "image", "Grok", "grok"
	}
	return "", "", ""
}
func (g *Group) DedicatedMediaType() string {
	if !g.ModelAllowlistEnabled() {
		return ""
	}
	var kind string
	for _, name := range g.ModelAllowlist.Models {
		k, _, _ := MediaCategory(name)
		if k == "" || kind != "" && kind != k {
			return ""
		}
		kind = k
	}
	return kind
}
