package service

import (
	"context"
	"math"
	"regexp"
	"strings"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

var rateModelID = regexp.MustCompile(`^[a-z0-9][a-z0-9._:/@+\-]{0,199}$`)

// A supplied map replaces the old map; {} restores inheritance. No wildcard
// matching or vendor-prefix stripping: only a public request ID sets the rate.
func normalizeModelRates(in map[string]float64) (map[string]float64, error) {
	if in == nil {
		return nil, nil
	}
	if len(in) > 256 {
		return nil, infraerrors.BadRequest("GROUP_MODEL_RATE_LIMIT", "at most 256 model rates per group")
	}
	out := make(map[string]float64, len(in))
	for name, v := range in {
		id := strings.ToLower(strings.TrimSpace(name))
		_, exists := out[id]
		if !rateModelID.MatchString(id) || exists || math.IsNaN(v) || math.IsInf(v, 0) || v < 0.0001 || v > 999999.9999 || math.Round(v*10000)/10000 != v {
			return nil, infraerrors.BadRequest("GROUP_MODEL_RATE_INVALID", "use unique exact model IDs and positive rates (0.0001–999999.9999, up to 4 decimals)")
		}
		out[id] = v
	}
	return out, nil
}

func (g *Group) modelRate(model string) (float64, bool) {
	if g == nil || len(g.ModelRateMultipliers) == 0 {
		return 0, false
	}
	rate, ok := g.ModelRateMultipliers[strings.ToLower(strings.TrimSpace(model))]
	return rate, ok && rate > 0 && rate <= 999999.9999
}

func (g *Group) rateForModel(model string) float64 {
	if rate, ok := g.modelRate(model); ok {
		return rate
	}
	return g.RateMultiplier
}

type rateModelKey struct{}

// WithRateModel binds public identity before channel/account rewriting. Usage
// workers also bind it from OriginalModel, independently of request lifetime.
func WithRateModel(ctx context.Context, model string) context.Context {
	return context.WithValue(ctx, rateModelKey{}, strings.TrimSpace(model))
}
func rateModel(ctx context.Context, fallback string) string {
	if ctx != nil {
		if name, _ := ctx.Value(rateModelKey{}).(string); name != "" {
			return name
		}
	}
	return fallback
}
