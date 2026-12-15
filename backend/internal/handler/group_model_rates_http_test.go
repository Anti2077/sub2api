//go:build unit

package handler

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type modelRateUpstream struct{ service.HTTPUpstream }

func (*modelRateUpstream) Do(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	data, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	m := gjson.GetBytes(data, "model").String()
	payload := fmt.Sprintf(`{"id":"resp_test","object":"response","model":%q,"status":"completed","output":[],"usage":{"input_tokens":100,"output_tokens":2,"total_tokens":102}}`, m)
	ct := "application/json"
	if gjson.GetBytes(data, "stream").Bool() {
		ct = "text/event-stream"
		payload = "event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":" + payload + "}\n\n"
	}
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{ct}}, Body: io.NopCloser(strings.NewReader(payload))}, nil
}
func TestReleaseRateHTTP(t *testing.T) {
	cfg := &config.Config{RunMode: config.RunModeSimple}
	cfg.Default.RateMultiplier = 1
	groupID := int64(9)
	group := &service.Group{ID: groupID, Platform: service.PlatformOpenAI, Status: service.StatusActive, RateMultiplier: .3, ModelRateMultipliers: map[string]float64{"gpt-6.3-astra": .12}}
	repo := &openAIWSFailoverHandlerAccountRepoStub{accounts: []service.Account{{ID: 9911, Name: "mock", Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Status: service.StatusActive, Schedulable: true, Credentials: map[string]any{"api_key": "fixture", "base_url": "https://api.example.test"}, Extra: map[string]any{"openai_passthrough": true}}}}
	usage := &openAIWSUsageHandlerUsageLogRepoStub{created: make(chan *service.UsageLog, 8)}
	cache := service.NewBillingCacheService(nil, nil, nil, nil, nil, nil, cfg, nil)
	t.Cleanup(cache.Stop)
	gw := service.NewOpenAIGatewayService(repo, usage, nil, nil, nil, nil, nil, cfg, nil, nil, service.NewBillingService(cfg, nil), nil, cache, &modelRateUpstream{}, &service.DeferredService{}, nil, nil, nil, nil, nil, nil, nil)
	h := NewOpenAIGatewayHandler(gw, service.NewConcurrencyService(nil), cache, service.NewAPIKeyService(nil, nil, nil, nil, nil, nil, cfg), nil, nil, nil, nil, cfg)
	for _, stream := range []bool{false, true} {
		for _, m := range []string{"gpt-6.3-astra", "gpt-5.6-sol", "gpt-6.3-astra"} {
			want := .30
			if m == "gpt-6.3-astra" {
				want = .12
			}
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/openai/v1/responses", strings.NewReader(fmt.Sprintf(`{"model":%q,"input":"hello","stream":%t}`, m, stream)))
			c.Request.Header.Set("Content-Type", "application/json")
			c.Set(string(middleware.ContextKeyAPIKey), &service.APIKey{ID: 1803, UserID: 1703, GroupID: &groupID, User: &service.User{ID: 1703, Status: service.StatusActive}, Group: group})
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 1703})
			h.Responses(c)
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			require.Contains(t, rec.Body.String(), "completed")
			select {
			case l := <-usage.created:
				t.Logf("stream=%t model=%s rate=%g base=%g actual=%g", stream, l.RequestedModel, l.RateMultiplier, l.TotalCost, l.ActualCost)
				require.Equal(t, m, l.RequestedModel)
				require.Equal(t, want, l.RateMultiplier)
				require.Positive(t, l.TotalCost)
				require.InDelta(t, want*l.TotalCost, l.ActualCost, 1e-12)
			case <-time.After(2 * time.Second):
				t.Fatal("missing usage")
			}
		}
	}
}
