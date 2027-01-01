// Package asyncvideo implements the asynchronous video API contract. A catalog
// is an explicit allowlist. Vendor defaults never determine a customer's bill.
package asyncvideo

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Wei-Shaw/sub2api/internal/pkg/monomedia"
	"github.com/Wei-Shaw/sub2api/internal/util/urlvalidator"
	"github.com/shopspring/decimal"
)

var (
	ErrConfig  = errors.New("invalid video adapter configuration")
	ErrRequest = errors.New("invalid video request or unpriced selection")
)

type Config struct {
	Enabled bool     `json:"enabled"`
	Models  []Tariff `json:"models"`
}

// Model is the only catalog representation exposed to API clients.
type Model struct {
	SKUs   []monomedia.SKU    `json:"-"`
	Model  string             `json:"model"`
	Format string             `json:"format"`
	Unit   string             `json:"unit"`
	Prices map[string]float64 `json:"prices"`
}

type Tariff struct {
	Model
	Costs map[string]float64 `json:"costs"`
}

func Parse(raw any) (Config, error) {
	if raw == nil {
		return Config{}, nil
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return Config{}, ErrConfig
	}
	var cfg Config
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(&cfg) != nil {
		return Config{}, ErrConfig
	}
	if !cfg.Enabled {
		return Config{}, nil
	}
	if len(cfg.Models) == 0 || len(cfg.Models) > 256 {
		return Config{}, ErrConfig
	}
	seen := make(map[string]bool)
	for _, t := range cfg.Models {
		name := t.Model.Model
		if name == "" || len(name) > 128 || strings.TrimSpace(name) != name || strings.Contains(name, "*") || strings.IndexFunc(name, unicode.IsControl) >= 0 || seen[name] ||
			(t.Format != "content" && t.Format != "prompt") || (t.Unit != "request" && t.Unit != "second") ||
			len(t.Prices) == 0 || len(t.Prices) != len(t.Costs) {
			return Config{}, ErrConfig
		}
		seen[name] = true
		for tier, p := range t.Prices {
			allowed := validResolution(tier) || (extendedResolution(tier) && monomedia.Kind(name) == "video") || (tier == "default" && len(t.Prices) == 1)
			if !allowed || !validRate(p) || !validRate(t.Costs[tier]) {
				return Config{}, ErrConfig
			}
		}
	}
	return cfg, nil
}

func validRate(v float64) bool {
	return v > 0 && v <= 1e8 && decimal.NewFromFloat(v).Exponent() >= -8
}

func extendedResolution(s string) bool { return s == "768p" || s == "2k" || s == "4k" }
func validResolution(s string) bool    { return s == "480p" || s == "720p" || s == "1080p" }

// Public applies the effective group multiplier once, before the UI or server
// multiplies by duration. Both sides use the same eight-decimal unit price.
func (t Tariff) Public(multiplier float64) (Model, error) {
	if multiplier <= 0 || math.IsNaN(multiplier) || math.IsInf(multiplier, 0) {
		return Model{}, ErrConfig
	}
	m := t.Model
	m.Prices = make(map[string]float64, len(t.Prices))
	for tier, rate := range t.Prices {
		price := decimal.NewFromFloat(rate).Mul(decimal.NewFromFloat(multiplier)).Round(8).InexactFloat64()
		if !validRate(price) {
			return Model{}, ErrConfig
		}
		m.Prices[tier] = price
	}
	return m, nil
}

type Quote struct {
	Base, Charge, Purchase float64
}

func (t Tariff) Quote(r Request, multiplier float64) (Quote, error) {
	if r.Model != t.Model.Model || (t.Format == "content") != (len(r.Content) > 0) {
		return Quote{}, ErrRequest
	}
	m, err := t.Public(multiplier)
	if err != nil {
		return Quote{}, err
	}
	tier := r.Resolution
	if _, ok := m.Prices["default"]; ok {
		tier = "default"
	}
	if m.Prices[tier] <= 0 {
		return Quote{}, ErrRequest
	}
	units := 1
	if t.Unit == "second" {
		units = r.Length()
	}
	if units < 1 || units > 60 {
		return Quote{}, ErrRequest
	}
	total := func(rate float64) float64 {
		return decimal.NewFromFloat(rate).Mul(decimal.NewFromInt(int64(units))).InexactFloat64()
	}
	return Quote{Base: total(t.Prices[tier]), Charge: total(m.Prices[tier]), Purchase: total(t.Costs[tier])}, nil
}

type Image struct {
	URL string `json:"url"`
}
type Part struct {
	Type  string `json:"type"`
	Text  string `json:"text,omitempty"`
	Image *Image `json:"image_url,omitempty"`
}
type Request struct {
	ReferenceSeconds int               `json:"-"` // counted locally, never sourced from the client
	Assets           []monomedia.Asset `json:"assets,omitempty"`
	VariantID        string            `json:"variant_id,omitempty"`
	Model            string            `json:"model"`
	Prompt           string            `json:"prompt,omitempty"`
	Duration         string            `json:"duration,omitempty"`
	Images           []string          `json:"ref_images,omitempty"`
	Content          []Part            `json:"content,omitempty"`
	Seconds          int               `json:"seconds,omitempty"`
	Ratio            string            `json:"ratio"`
	Resolution       string            `json:"resolution"`
}

func (r Request) Length() int {
	if r.Duration != "" {
		n, _ := strconv.Atoi(r.Duration)
		return n
	}
	return r.Seconds
}

// Forward only the validated, re-encoded fields; never the caller's raw JSON.
func Decode(body []byte) (Request, error) {
	var r Request
	if len(body) > 128<<10 || !utf8.Valid(body) || !json.Valid(body) {
		return Request{}, ErrRequest
	}
	d := json.NewDecoder(bytes.NewReader(body))
	d.DisallowUnknownFields()
	if d.Decode(&r) != nil || r.Model == "" || len(r.Model) > 128 || !r.validGeometry() || r.Length() < 1 || r.Length() > 60 {
		return Request{}, ErrRequest
	}
	if len(r.Assets) > 0 {
		if len(r.Assets) > 50 || r.VariantID == "" || monomedia.Kind(r.Model) != "video" || len(r.Images)+len(r.Content) > 0 {
			return Request{}, ErrRequest
		}
		for _, a := range r.Assets {
			if !PublicURL(a.URL) {
				return Request{}, ErrRequest
			}
		}
	}
	if len(r.Content) > 0 {
		if r.Prompt != "" || r.Duration != "" || len(r.Images) > 0 || len(r.Content) > 51 {
			return Request{}, ErrRequest
		}
		for i, p := range r.Content {
			if i == 0 {
				if p.Type != "text" || strings.TrimSpace(p.Text) == "" || p.Image != nil {
					return Request{}, ErrRequest
				}
			} else if p.Type != "image_url" || p.Text != "" || p.Image == nil || !PublicURL(p.Image.URL) {
				return Request{}, ErrRequest
			}
		}
	} else {
		if strings.TrimSpace(r.Prompt) == "" || r.Seconds != 0 || strconv.Itoa(r.Length()) != r.Duration || len(r.Images) > 50 {
			return Request{}, ErrRequest
		}
		for _, img := range r.Images {
			if !PublicURL(img) {
				return Request{}, ErrRequest
			}
		}
	}
	return r, nil
}

func PublicURL(raw string) bool {
	if len(raw) > 8192 || strings.ContainsAny(raw, "\\#") || strings.IndexFunc(raw, unicode.IsSpace) >= 0 {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Hostname() == "" {
		return false
	}
	_, err = urlvalidator.ValidateHTTPSURL(raw, urlvalidator.ValidationOptions{})
	return err == nil
}

func Endpoint(base string) (string, error) {
	base = strings.TrimSpace(base)
	if !PublicURL(base) || strings.Contains(base, "?") {
		return "", ErrConfig
	}
	u, err := url.Parse(base)
	if err != nil || (u.EscapedPath() != "" && u.EscapedPath() != "/" && u.EscapedPath() != "/v1" && u.EscapedPath() != "/v1/") {
		return "", ErrConfig
	}
	return "https://" + u.Host + "/v1/videos", nil
}

func (r Request) validGeometry() bool {
	if validResolution(r.Resolution) && (r.Ratio == "16:9" || r.Ratio == "9:16" || r.Ratio == "1:1") {
		return true
	}
	if r.VariantID == "" || monomedia.Kind(r.Model) != "video" || !validResolution(r.Resolution) && !extendedResolution(r.Resolution) {
		return false
	}
	switch r.Ratio {
	case "16:9", "9:16", "1:1", "4:3", "3:4", "21:9", "3:2", "2:3":
		return true
	}
	return false
}
func (r Request) supplierBody() ([]byte, error) {
	body := map[string]any{"model": r.Model, "prompt": r.Prompt, "duration": r.Length(), "resolution": r.Resolution, "aspect_ratio": r.Ratio}
	if r.ReferenceSeconds > 0 {
		body["reference_video_seconds"] = r.ReferenceSeconds
	}
	for _, a := range r.Assets {
		switch {
		case a.Type == "image" && (a.Role == "first_frame" || a.Role == "last_frame"):
			body[a.Role+"_url"] = a.URL
		case a.Role == "reference" && (a.Type == "image" || a.Type == "video" || a.Type == "audio"):
			key := a.Type + "_urls"
			list, _ := body[key].([]string)
			body[key] = append(list, a.URL)
		default:
			return nil, ErrRequest
		}
	}
	return json.Marshal(body)
}
