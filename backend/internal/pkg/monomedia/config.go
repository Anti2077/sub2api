package monomedia

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
)

// Catalog is an operator-owned list of exact offers, never client input.
// Each account has one wire contract, media type and procurement group.
type Catalog struct {
	Enabled  bool   `json:"enabled"`
	Protocol string `json:"protocol"`
	Type     string `json:"media_type"`
	Variants []SKU  `json:"variants"`
}

const ReceiptV1 = "mono_v1"

var modelName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._/-]{0,127}$`)
var qualityName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,31}$`)
var resolutionName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,9}$`)
var aspect = regexp.MustCompile(`^([1-9][0-9]?|100):([1-9][0-9]?|100)$`)

func VideoGeometry(q, ratio string) bool {
	return q != "default" && resolutionName.MatchString(q) && aspect.MatchString(ratio)
}

func ReadCatalog(raw any) (Catalog, error) {
	var c Catalog
	b, e := json.Marshal(raw)
	if e != nil || len(b) > 256<<10 {
		return Catalog{}, ErrSpec
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(&c) != nil || c.Protocol != ReceiptV1 || (c.Type != "image" && c.Type != "video") || len(c.Variants) > 256 || c.Enabled && len(c.Variants) == 0 {
		return Catalog{}, ErrSpec
	}
	seen := map[string]bool{}
	units := map[string]string{}
	rates := map[[2]string]int{}
	for i := range c.Variants {
		s := &c.Variants[i]
		s.kind = c.Type
		tier := s.Quality
		if c.Type == "image" {
			tier = s.Size()
		}
		k := [2]string{s.Model, tier}
		if !s.Valid() || seen[s.ID] || s.Group != c.Variants[0].Group || units[s.Model] != "" && units[s.Model] != s.Unit || rates[k] != 0 && rates[k] != s.RetailFen {
			return Catalog{}, ErrSpec
		}
		seen[s.ID] = true
		units[s.Model] = s.Unit
		rates[k] = s.RetailFen
	}
	return c, nil
}

func (s SKU) Kind() string {
	if s.kind != "" {
		return s.kind
	}
	return Kind(s.Model)
}

func (s SKU) configuredQuote() bool {
	if !modelName.MatchString(s.Model) || !qualityName.MatchString(s.Quality) || len(s.Group) > 128 || strings.TrimSpace(s.Group) == "" || s.Fen <= 0 || s.Fen > 100000000 || s.RetailFen <= 0 || s.RetailFen > 100000000 {
		return false
	}
	if s.Images < 0 || s.Images > 50 || s.Videos < 0 || s.Videos > 50 || s.Audio < 0 || s.Audio > 50 || s.ReferenceSeconds < 0 || (s.Videos > 0) != (s.ReferenceSeconds > 0) || s.Frames && (s.Images != 2 || s.Videos+s.Audio != 0) {
		return false
	}
	n := 1
	switch s.kind {
	case "image":
		if s.Seconds != 0 || s.Unit != "image" {
			return false
		}
	case "video":
		if !VideoGeometry(s.Quality, s.Ratio) || s.Seconds < 1 || s.Seconds > 60 || (s.Unit != "request" && s.Unit != "second") {
			return false
		}
		if s.Unit == "second" {
			n = s.Seconds
		}
	default:
		return false
	}
	return int64(s.RetailFen)*int64(n) > int64(s.Fen)
}
