package monomedia

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestVariantContracts(t *testing.T) {
	raw, err := os.ReadFile("../../server/routes/testdata/mono_variants.json")
	require.NoError(t, err)
	var cases []struct {
		Spec   SKU
		Reject bool
	}
	require.NoError(t, json.Unmarshal(raw, &cases))
	seen := map[string]bool{}
	for _, c := range cases {
		s := c.Spec
		t.Run(s.Model+"-"+s.ID, func(t *testing.T) {
			seen[s.Model] = true
			require.Empty(t, Parse(map[string]any{"enabled": false, "variants": []SKU{s}}))
			require.Empty(t, Parse(map[string]any{"enabled": true, "variants": []SKU{s, s}}))
			if s.Model == "magi-2.5-pack" {
				require.False(t, s.Valid())
				return
			}
			require.True(t, s.Valid(), "%+v", s)
			require.Len(t, Parse(map[string]any{"enabled": true, "variants": []SKU{s}}), 1)
			drift := s
			drift.Fen++
			require.False(t, drift.Valid())
			wrong := s
			wrong.Group = "wrong"
			require.False(t, wrong.Valid())
			var assets []Asset
			for _, rule := range s.Rules() {
				for range rule.Min {
					assets = append(assets, Asset{rule.Type, rule.Role, "https://example.org/a"})
				}
			}
			require.True(t, s.MatchAssets(assets))
			require.False(t, s.MatchAssets(append(assets, Asset{})))
			if Kind(s.Model) == "image" {
				body, e := s.ImageBody("cloud", assets)
				require.NoError(t, e)
				require.Contains(t, string(body), s.Size())
				require.Equal(t, s.Fen >= 20, c.Reject)
			}
		})
	}
	require.Len(t, seen, len(profiles))
}
