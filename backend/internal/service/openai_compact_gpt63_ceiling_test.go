package service

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestCompactFallbackGPT63PersistentCeiling(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, route := range []string{"native", "passthrough"} {
		for _, failure := range []string{"http", "sse_buffered", "sse_streaming"} {
			for _, form := range []string{"effort", "configuration", "experimental"} {
				for _, policy := range []string{"deny", "downgrade", "unlimited"} {
					t.Run(route+"/"+failure+"/"+form+"/"+policy, func(t *testing.T) {
						stream := failure == "sse_streaming"
						reasoning := `"reasoning":{"effort":"disabled"}`
						input := `[{"type":"message","role":"user","content":"hello"},{"type":"compaction_trigger"}]`
						checkPath := "reasoning.effort"
						switch form {
						case "configuration":
							reasoning = `"reasoning":{"effort":"low"}`
							input = `[{"type":"configuration_update","reasoning":{"effort":"disabled"}},{"type":"compaction_trigger"}]`
							checkPath = "input.0.reasoning.effort"
						case "experimental":
							reasoning = `"reasoning":{"experimental":{"persistent":{}}}`
						}
						body := []byte(fmt.Sprintf(`{"model":"gpt-5.5","stream":%t,"instructions":"compact-test",%s,"input":%s}`, stream, reasoning, input))
						rec := httptest.NewRecorder()
						c, _ := gin.CreateTestContext(rec)
						c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(body))
						c.Request.Header.Set("Content-Type", "application/json")
						MarkOpenAINativeCompactionV2(c)
						first := &http.Response{StatusCode: http.StatusBadRequest, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"error":{"code":"context_length_exceeded","message":"context window exceeded"}}`))}
						if failure != "http" {
							first = &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader("event: response.failed\ndata: {\"type\":\"response.failed\",\"response\":{\"status\":\"failed\",\"error\":{\"code\":\"context_length_exceeded\",\"message\":\"context window exceeded\"}}}\n\n"))}
						}
						upstream := &httpUpstreamRecorder{responses: []*http.Response{first, {StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"id":"resp_compact","status":"completed","model":"gpt-6.3-astra","output":[],"usage":{"input_tokens":1,"output_tokens":1}}`))}}}
						if stream {
							upstream.responses[1] = &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader("event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_compact\",\"status\":\"completed\",\"model\":\"gpt-6.3-astra\",\"output\":[],\"usage\":{\"input_tokens\":1,\"output_tokens\":1}}}\n\n"))}
						}
						svc := &OpenAIGatewayService{cfg: &config.Config{Gateway: config.GatewayConfig{OpenAICompactModel: "gpt-6.3-astra"}}, httpUpstream: upstream}
						account := &Account{ID: 1, Name: "test", Platform: PlatformOpenAI, Type: AccountTypeOAuth, Concurrency: 1, Credentials: map[string]any{"access_token": "test-token", "chatgpt_account_id": "test-account"}, Status: StatusActive, Schedulable: true}
						ctx := context.Background()
						if policy != "unlimited" {
							// A second application of mappings would incorrectly turn high into low.
							ctx = WithOpenAIReasoningEffortPolicy(ctx, "high", []ReasoningEffortMapping{{From: "high", To: "low"}}, policy)
						}
						var result *OpenAIForwardResult
						var err error
						if route == "native" {
							result, err = svc.Forward(ctx, c, account, body)
						} else {
							result, err = svc.forwardOpenAIPassthrough(ctx, c, account, body, body, "gpt-5.5", false, nil, stream, time.Now())
						}
						if policy == "deny" {
							require.True(t, IsReasoningEffortPolicyDenied(err), "err=%v", err)
							require.Nil(t, result)
							require.Len(t, upstream.bodies, 1, "denied fallback must never reach upstream")
							require.Equal(t, http.StatusForbidden, rec.Code)
							require.True(t, IsResponseCommitted(c))
							return
						}
						require.NoError(t, err)
						require.NotNil(t, result)
						require.Len(t, upstream.bodies, 2)
						retry := upstream.bodies[1]
						require.Equal(t, "gpt-6.3-astra", gjson.GetBytes(retry, "model").String())
						require.True(t, HasCompactionTriggerInInput(retry))
						if policy == "downgrade" {
							require.Equal(t, "high", gjson.GetBytes(retry, checkPath).String())
							require.NotNil(t, result.ReasoningEffort)
							require.Equal(t, "high", *result.ReasoningEffort)
							require.False(t, gjson.GetBytes(retry, "reasoning.experimental.persistent").Exists())
						} else if form == "experimental" {
							require.True(t, gjson.GetBytes(retry, "reasoning.experimental.persistent").Exists())
						} else {
							require.Equal(t, "disabled", gjson.GetBytes(retry, checkPath).String())
						}
					})
				}
			}
		}
	}
}
