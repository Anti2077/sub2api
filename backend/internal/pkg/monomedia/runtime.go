package monomedia

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// SKU is private, versioned by the operator. A price record cannot switch it on.
// Width and height are explicit delivery requirements, never inferred from a tier.
type SKU struct {
	kind             string
	Unit             string   `json:"unit,omitempty"`
	RetailFen        int      `json:"retail_fen,omitempty"`
	ID               string   `json:"id"`
	Model            string   `json:"model"`
	Group            string   `json:"group"`
	Quality          string   `json:"quality"`
	Ratio            string   `json:"ratio"`
	Width            int      `json:"width"`
	Height           int      `json:"height"`
	Formats          []string `json:"formats,omitempty"`
	Seconds          int      `json:"seconds,omitempty"`
	Images           int      `json:"images,omitempty"`
	Videos           int      `json:"videos,omitempty"`
	Audio            int      `json:"audio,omitempty"`
	ReferenceSeconds int      `json:"reference_seconds,omitempty"`
	Frames           bool     `json:"frames,omitempty"`
	Fen              int      `json:"purchase_fen"`
}
type Asset struct {
	Type string `json:"type"`
	Role string `json:"role"`
	URL  string `json:"url"`
}
type Rule struct {
	Type       string   `json:"type"`
	Role       string   `json:"role"`
	Min        int      `json:"min"`
	Max        int      `json:"max"`
	MaxBytes   int      `json:"max_bytes"`
	MaxSeconds int      `json:"max_seconds,omitempty"`
	MIME       []string `json:"mime_types"`
}

func Kind(model string) string { return profiles[model].Kind }
func (s SKU) Size() string     { return fmt.Sprintf("%dx%d", s.Width, s.Height) }
func (s SKU) Mode() string {
	if s.Kind() == "image" {
		if s.Images > 0 {
			return "image_to_image"
		}
		return "text_to_image"
	}
	if s.Frames {
		return "first_last_frame"
	}
	if s.Videos+s.Audio > 0 {
		return "reference_to_video"
	}
	if s.Images > 0 {
		return "image_to_video"
	}
	return "text_to_video"
}
func (s SKU) Rules() []Rule {
	rules := []Rule{}
	add := func(kind, role string, n, limit, seconds int, mime ...string) {
		if n > 0 {
			rules = append(rules, Rule{kind, role, n, n, limit, seconds, mime})
		}
	}
	image := func(role string, n int) { add("image", role, n, 12<<20, 0, "image/jpeg", "image/png", "image/webp") }
	if s.Frames {
		image("first_frame", 1)
		image("last_frame", 1)
	} else {
		image("reference", s.Images)
	}
	add("video", "reference", s.Videos, 64<<20, min(60, s.ReferenceSeconds), "video/mp4")
	add("audio", "reference", s.Audio, 12<<20, 60, "audio/mpeg", "audio/wav")
	return rules
}
func (s SKU) Selection() Selection {
	ratio := s.Ratio
	if s.Kind() == "image" && Kind(s.Model) != "" && len(profiles[s.Model].Ratios) == 0 {
		ratio = ""
	}
	return Selection{Model: s.Model, Group: s.Group, Ratio: ratio, Quality: s.Quality, Seconds: s.Seconds, Images: s.Images, Videos: s.Videos, Audio: s.Audio, ReferenceSeconds: s.ReferenceSeconds, Frames: s.Frames}
}

var skuID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,80}$`)

func (s SKU) Valid() bool {
	if !skuID.MatchString(s.ID) || s.Width < 64 || s.Height < 64 || s.Width > 8192 || s.Height > 8192 || s.Width*s.Height > 20<<20 || s.Images+s.Videos+s.Audio > 50 || s.ReferenceSeconds > 60*s.Videos {
		return false
	}
	x, y, ok := strings.Cut(s.Ratio, ":")
	w, e := strconv.Atoi(x)
	h, f := strconv.Atoi(y)
	if !ok || e != nil || f != nil || w < 1 || h < 1 || w > 100 || h > 100 || fmt.Sprintf("%d:%d", w, h) != s.Ratio || math.Abs(float64(s.Width*h)/float64(s.Height*w)-1) > .02 {
		return false
	}
	if s.kind != "" {
		if !s.configuredQuote() {
			return false
		}
	} else if s.Unit != "" || s.RetailFen != 0 {
		return false
	}
	// Existing products keep their verified procurement and restrictions.
	if s.kind == "" || Kind(s.Model) != "" {
		fen, err := EstimateFen(s.Selection())
		if err != nil || fen != s.Fen || Kind(s.Model) != s.Kind() {
			return false
		}
	}
	if s.Kind() == "image" {
		if len(s.Formats) == 0 || len(s.Formats) > 3 || s.Frames || s.Audio+s.Videos != 0 {
			return false
		}
		for _, v := range s.Formats {
			if v != "png" && v != "jpeg" && v != "webp" {
				return false
			}
		}
		return true
	}
	return len(s.Formats) == 0 && s.Seconds > 0
}
func Parse(raw any) []SKU {
	var cfg struct {
		Enabled  bool  `json:"enabled"`
		Variants []SKU `json:"variants"`
	}
	b, e := json.Marshal(raw)
	if e != nil || len(b) > 256<<10 {
		return nil
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(&cfg) != nil || !cfg.Enabled || len(cfg.Variants) > 256 {
		return nil
	}
	seen := map[string]bool{}
	group := ""
	for _, s := range cfg.Variants {
		if !s.Valid() || seen[s.ID] || group != "" && group != s.Group {
			return nil
		}
		seen[s.ID] = true
		group = s.Group
	}
	return cfg.Variants
}
func (s SKU) MatchAssets(a []Asset) bool {
	if len(a) != s.Images+s.Videos+s.Audio {
		return false
	}
	for _, r := range s.Rules() {
		for range r.Min {
			if len(a) == 0 || a[0].Type != r.Type || a[0].Role != r.Role {
				return false
			}
			a = a[1:]
		}
	}
	return len(a) == 0
}
func (s SKU) ImageBody(prompt string, assets []Asset) ([]byte, error) {
	if !s.Valid() || s.Kind() != "image" || !s.MatchAssets(assets) || strings.TrimSpace(prompt) == "" {
		return nil, ErrSpec
	}
	body := map[string]any{"model": s.Model, "prompt": prompt, "size": s.Size(), "n": 1, "async": false}
	if s.Quality != "default" {
		body["quality"] = s.Quality
	}
	if ratio := s.Selection().Ratio; ratio != "" {
		body["aspect_ratio"] = ratio
	}
	if len(assets) > 0 {
		urls := make([]string, len(assets))
		for i, a := range assets {
			urls[i] = a.URL
		}
		body["image_urls"] = urls
	}
	return json.Marshal(body)
}
func (s SKU) AcceptFormat(format string) bool { return slices.Contains(s.Formats, format) }
