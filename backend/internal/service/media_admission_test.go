//go:build unit

package service

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

// Even an active, explicitly mapped single-model test account must not turn
// supplier discovery into customer availability.
func TestMonoCatalogAdmission(t *testing.T) {
	raw, err := os.ReadFile("../pkg/monomedia/catalog.json")
	require.NoError(t, err)
	var all map[string]struct {
		Kind string `json:"kind"`
	}
	require.NoError(t, json.Unmarshal(raw, &all))
	require.Len(t, all, 98)
	for model, p := range all {
		t.Run(model, func(t *testing.T) {
			g := monoTestImageGroup()
			g.ModelAllowlist.Models = []string{model}
			g.VideoRateIndependent = true
			g.VideoRateMultiplier = 1
			g.RateMultiplier = 1
			u := &User{ID: 4, Status: StatusActive}
			k := &APIKey{ID: 32, UserID: u.ID, User: u, Group: g, GroupID: &g.ID}
			a := monoTestImageAccount()
			a.Credentials["model_mapping"] = map[string]any{model: model}
			repo := &museCatalogAccounts{account: *a}
			s := &OpenAIGatewayService{accountRepo: repo, settingService: NewSettingService(&museTestSettings{values: map[string]string{}}, nil)}
			if p.Kind == "image" {
				offers, e := s.KeyImageModels(t.Context(), k, "zh")
				require.NoError(t, e)
				if model == "sr-5.5" {
					require.Len(t, offers, 1)
				} else {
					require.Empty(t, offers)
				}
				return
			}
			res, charge, cost := "720p", 3.0, 0.40
			if model == "magi-2-pack" {
				res, charge, cost = "1080p", 5.90, 4.68
			}
			costs := map[string]float64{res: cost}
			repo.account.Extra = map[string]any{VideoAdapterExtraKey: map[string]any{"enabled": true, "models": []any{map[string]any{"model": model, "unit": "request", "format": "prompt", "prices": map[string]float64{res: charge}, "costs": costs}}}}
			offers, e := s.AsyncVideoModels(t.Context(), k)
			require.NoError(t, e)
			if model == "muse-video-2.0" || model == "magi-2-pack" {
				require.Len(t, offers, 1)
				costs[res] = cost + 0.01
				drift, e := s.AsyncVideoModels(t.Context(), k)
				require.NoError(t, e)
				require.Empty(t, drift)
			} else {
				require.Empty(t, offers)
			}
		})
	}
}
