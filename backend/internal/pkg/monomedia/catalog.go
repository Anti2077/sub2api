// Package monomedia validates supplier capabilities and estimates procurement
// offline. A successful estimate is never permission to publish or submit.
package monomedia

import (
	_ "embed"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
)

// Public media catalog, 2027-01-01 18:05 CST. No account or key data.
//
//go:embed catalog.json
var snapshot []byte

type tariff struct {
	Quality      string `json:"quality"`
	Unit         string `json:"unit"`
	Fen          int    `json:"fen"`
	Input        *bool  `json:"input_video"`
	AddReference bool   `json:"include_reference_seconds"`
}
type profile struct {
	Group       string   `json:"group"`
	Kind        string   `json:"kind"`
	Resolutions []string `json:"resolutions"`
	Ratios      []string `json:"aspect_ratios"`
	Min         int      `json:"min_duration"`
	Max         int      `json:"max_duration"`
	Images      bool     `json:"supports_reference_image"`
	Videos      bool     `json:"supports_reference_video"`
	Audio       bool     `json:"supports_reference_audio"`
	MaxImages   int      `json:"max_reference_images"`
	MaxVideos   int      `json:"max_reference_videos"`
	MaxAudio    int      `json:"max_reference_audios"`
	Frames      *bool    `json:"frames_allowed"`
	Modes       []string `json:"modes"`
	Tiers       []tariff `json:"tiers"`
}

var profiles = func() map[string]profile {
	var v map[string]profile
	if json.Unmarshal(snapshot, &v) != nil {
		return nil
	}
	return v
}()

var (
	ErrSpec   = errors.New("unknown or unsupported media combination")
	ErrPrice  = errors.New("missing or conflicting media tariff")
	ErrMargin = errors.New("image procurement meets or exceeds customer price")
)

// Selection describes a supplier quote. ReferenceSeconds is the aggregate
// measured video length in whole seconds, never a customer billing input.
type Selection struct {
	Group, Model, Quality, Ratio                     string
	Seconds, Images, Videos, Audio, ReferenceSeconds int
	Frames                                           bool
	Mode                                             string
}

func hasResolution(p profile, q string) bool {
	return slices.ContainsFunc(p.Resolutions, func(s string) bool { return strings.EqualFold(s, q) })
}
func countOK(n int, allowed bool, maxCount int) bool {
	return n == 0 || n > 0 && allowed && n <= maxCount
}
func (p profile) accepts(s Selection) bool {
	if s.Group != p.Group || s.Quality == "" || !countOK(s.Images, p.Images, p.MaxImages) || !countOK(s.Videos, p.Videos, p.MaxVideos) || !countOK(s.Audio, p.Audio, p.MaxAudio) ||
		s.ReferenceSeconds < 0 || s.ReferenceSeconds > 86400 || (s.Videos > 0) != (s.ReferenceSeconds > 0) ||
		s.Frames && (p.Frames == nil || !*p.Frames || s.Images != 2 || s.Videos+s.Audio != 0) {
		return false
	}
	if s.Mode != "" && !slices.Contains(p.Modes, s.Mode) {
		return false
	}
	if p.Kind == "image" {
		// Empty supplier capabilities allow an unspecified axis only. A quality
		// with a rate but no pixel mapping may be estimated, never inferred.
		return s.Seconds == 0 && (s.Ratio == "" || slices.Contains(p.Ratios, s.Ratio)) &&
			(s.Quality == "default" || len(p.Resolutions) == 0 || hasResolution(p, s.Quality))
	}
	if p.Kind != "video" || !hasResolution(p, s.Quality) || !slices.Contains(p.Ratios, s.Ratio) ||
		s.Seconds < p.Min || s.Seconds > p.Max || s.Seconds <= 0 || s.Seconds > 60 {
		return false
	}
	switch s.Model {
	case "h3":
		return s.Quality != "2k" || s.Seconds <= 15
	case "hw":
		return s.Seconds >= 4 // description is stricter than min_duration
	case "sd-2.5-lz":
		return s.Quality != "480p" || s.Seconds >= 13
	case "hh-1-edit":
		return s.Videos == 1
	case "wan3.0-r2v-1080p":
		return s.Images+s.Videos+s.Audio > 0
	case "sd-2.6-flash-480c", "sd-2.6-flash-gf":
		return s.Videos == 0 || s.Images > 0
	case "muse-video-2.0":
		switch s.Mode {
		case "videoEdit2video", "videoExtend2video":
			return s.Videos > 0 && !s.Frames && s.Seconds <= 30
		case "text2video":
			return s.Images+s.Videos+s.Audio == 0
		case "image2video":
			return s.Images > 0 && !s.Frames && s.Videos+s.Audio == 0
		case "frames2video":
			return s.Frames
		case "multimodal":
			return !s.Frames && s.Images+s.Videos+s.Audio > 0
		}
	}
	return true
}

// EstimateFen returns integer CNY cents. Never substitute a default for a
// named tier, or a no-input rate for a reference clip.
func EstimateFen(s Selection) (int, error) {
	p, ok := profiles[s.Model]
	if !ok || !p.accepts(s) {
		return 0, ErrSpec
	}
	if s.Model == "magi-2.5-pack" {
		return 0, ErrPrice
	}
	var chosen tariff
	for _, t := range p.Tiers {
		if t.Quality != s.Quality || t.Input != nil && *t.Input != (s.Videos > 0) {
			continue
		}
		if chosen.Fen != 0 && (chosen.Input == nil) == (t.Input == nil) {
			return 0, ErrPrice
		}
		if chosen.Fen == 0 || t.Input != nil {
			chosen = t
		}
	}
	if chosen.Fen <= 0 {
		return 0, ErrPrice
	}
	switch chosen.Unit {
	case "output_second":
		if p.Kind != "video" {
			return 0, ErrPrice
		}
		seconds := s.Seconds
		if chosen.AddReference {
			seconds += s.ReferenceSeconds
		}
		return seconds * chosen.Fen, nil
	case "per_call":
		extra := 0
		switch s.Model {
		case "sd-2.6-flash-hj":
			extra = 12
		case "sd-2.5-flash-hj":
			if s.Quality == "480p" {
				extra = 8
			} else {
				extra = 16
			}
		}
		return chosen.Fen + extra*s.ReferenceSeconds, nil
	}
	return 0, ErrPrice
}

// TextDraft is a dry-run wire template, not a transport. Keep omitted
// quality/ratio absent, including default-only Image2 models. Only confirmed
// dimensions may be used for delivery. Unsupported assets never reach a POST.
func TextDraft(s Selection, prompt string) ([]byte, error) {
	if strings.TrimSpace(prompt) == "" || s.Images != 0 || s.Videos != 0 || s.Audio != 0 || s.Frames || s.Mode != "" {
		return nil, ErrSpec
	}
	fen, e := EstimateFen(s)
	if e != nil {
		return nil, e
	}
	body := map[string]any{"model": s.Model, "prompt": prompt}
	if profiles[s.Model].Kind == "image" {
		if fen >= 20 {
			return nil, ErrMargin
		}
		body["n"] = 1
		body["async"] = false
		if s.Quality != "default" {
			body["quality"] = s.Quality
		}
		if s.Ratio != "" {
			body["aspect_ratio"] = s.Ratio
		}
		if s.Ratio == "1:1" {
			switch s.Quality {
			case "1k":
				body["size"] = "1024x1024"
			case "2k":
				body["size"] = "2048x2048"
			}
		}
	} else {
		body["duration"] = strconv.Itoa(s.Seconds)
		body["resolution"] = s.Quality
		body["ratio"] = s.Ratio
	}
	return json.Marshal(body)
}
