//go:build unit

package handler

import (
	"github.com/Wei-Shaw/sub2api/internal/service"
	coderws "github.com/coder/websocket"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestReleaseRateWSTurn(t *testing.T) {
	const astra = `{"type":"response.create","model":"gpt-6.3-astra","stream":true}`
	for _, mode := range []string{service.OpenAIWSIngressModePassthrough, service.OpenAIWSIngressModeCtxPool} {
		for _, tc := range []struct {
			name, one, two string
			a, b           float64
			gate           bool
		}{{"enter", wsGroupPricingFirst, astra, .30, .12, false}, {"leave", astra, wsGroupPricingFirst, .12, .30, false}, {"gate", wsGroupPricingFirst, astra, .30, .12, true}} {
			t.Run(mode+"/"+tc.name, func(t *testing.T) {
				r := newWSGroupPricingAPIKeyRepoStub(.30)
				r.group.ModelRateMultipliers = map[string]float64{"gpt-6.3-astra": .12}
				r.group.ProfitControlEnabled = tc.gate
				r.group.ProfitMinMargin = .1
				rate := .2
				got := runOpenAIResponsesWebSocketUsageLogCase(t, openAIResponsesWSUsageLogCase{firstPayload: tc.one, secondPayload: tc.two, ingressMode: mode, apiKeyService: newWSGroupPricingAPIKeyService(r), apiKeyCredential: wsGroupPricingKey, accountRateMultiplier: &rate, secondTurnCloseExpected: tc.gate, closeStatus: coderws.StatusTryAgainLater, closeReason: "no longer eligible for this connection"})
				if tc.gate {
					return
				}
				require.Len(t, got.logs, 2)
				for i, want := range []float64{tc.a, tc.b} {
					l := got.logs[i]
					t.Logf("turn=%d model=%s rate=%f base=%g cost=%g", i+1, l.RequestedModel, l.RateMultiplier, l.TotalCost, l.ActualCost)
					require.InDelta(t, want, l.RateMultiplier, 1e-12)
					require.Positive(t, l.TotalCost)
					require.InDelta(t, want*l.TotalCost, l.ActualCost, 1e-12)
				}
			})
		}
	}
}
