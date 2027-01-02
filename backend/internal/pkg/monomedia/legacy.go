package monomedia

import (
	_ "embed"
	"encoding/json"
)

//go:embed legacy_rules.json
var frozenRules []byte

type policy struct {
	Min               int            `json:"minimum"`
	MinByTier         map[string]int `json:"min_by_tier"`
	MaxByTier         map[string]int `json:"max_by_tier"`
	RequiredVideos    int            `json:"required_videos"`
	NeedsReference    bool           `json:"needs_reference"`
	ClipRequiresImage bool           `json:"clip_requires_image"`
	ModeRules         bool           `json:"mode_rules"`
	ConflictingPrice  bool           `json:"conflicting_price"`
	ReferenceFen      int            `json:"reference_fen"`
	ReferenceByTier   map[string]int `json:"reference_by_tier"`
}

var policies = func() map[string]policy {
	var p map[string]policy
	if err := json.Unmarshal(frozenRules, &p); err != nil {
		panic(err)
	}
	return p
}()
