package service

import (
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/asyncvideo"
)

const monoMediaHost = "bd-canvas-migration-sg-20260814-1348939546.cos.ap-singapore.myqcloud.com"
const magiVideoModel = "magi-2-pack"
const monoImageModel = "sr-5.5"

// Only these text-only SKUs have a customer playback policy. A supplier
// catalog entry alone cannot enable an offer or authorize a price.
type videoSpec struct {
	brand, icon, resolution string
	seconds                 int
	cost                    float64
}

var videoSpecs = map[string]videoSpec{
	museVideoModel: {"Muse", "muse", "720p", 5, 0.40},
	magiVideoModel: {"MAGI", "magi", "1080p", 7, 4.68},
}

func ManagedVideo(model string) bool { _, ok := videoSpecs[model]; return ok }
func videoExpired(at int64) bool     { return at != 0 && at <= time.Now().Unix() }
func validManagedInput(r asyncvideo.Request) bool {
	spec, ok := videoSpecs[r.Model]
	return ok && r.Length() == spec.seconds && r.Resolution == spec.resolution && r.Ratio == "16:9" && len(r.Images) == 0 && len(r.Content) == 0
}

type KeyVideoModel struct {
	asyncvideo.Model
	*VideoCapabilities
}
type VideoCapabilities struct {
	MediaType     string   `json:"media_type"`
	Brand         string   `json:"brand"`
	IconKey       string   `json:"icon_key"`
	Available     bool     `json:"available"`
	Resolutions   []string `json:"resolutions"`
	Durations     []int    `json:"durations"`
	Ratios        []string `json:"ratios"`
	SupportsImage bool     `json:"supports_image"`
}

func videoModelInfo(m asyncvideo.Model) KeyVideoModel {
	out := KeyVideoModel{Model: m}
	if spec, ok := videoSpecs[m.Model]; ok {
		out.VideoCapabilities = &VideoCapabilities{MediaType: "video", Brand: spec.brand, IconKey: spec.icon, Available: true, Resolutions: []string{spec.resolution}, Durations: []int{spec.seconds}, Ratios: []string{"16:9"}}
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
