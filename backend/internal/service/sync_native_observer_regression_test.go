package service

import (
	"bytes"
	"context"
	"fmt"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSyncNativeCompactAttemptObservation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, stream := range []bool{false, true} {
		for _, declare := range []bool{false, true} {
			t.Run(fmt.Sprintf("stream=%t/declare=%t", stream, declare), func(t *testing.T) {
				failed := `{"type":"response.failed","response":{"id":"failed","model":"gpt-5.5","service_tier":"priority","status":"failed","error":{"code":"context_length_exceeded","message":"context window exceeded"}}}`
				model := ""
				wantModel := ""
				if declare {
					model = `,"model":"gpt-6.3-astra"`
					wantModel = "gpt-6.3-astra"
				}
				success := fmt.Sprintf(`{"type":"response.completed","response":{"id":"ok"%s,"status":"completed","output":[],"usage":{"input_tokens":8,"output_tokens":3}}}`, model)
				response := func(event, body string) *http.Response {
					return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader("event: " + event + "\ndata: " + body + "\n\n"))}
				}
				upstream := &httpUpstreamRecorder{responses: []*http.Response{response("response.failed", failed), response("response.completed", success)}}
				svc := &OpenAIGatewayService{cfg: &config.Config{Gateway: config.GatewayConfig{OpenAICompactModel: "gpt-6.3-astra"}}, httpUpstream: upstream}
				account := &Account{ID: 1, Name: "test", Platform: PlatformOpenAI, Type: AccountTypeOAuth, Concurrency: 1, Credentials: map[string]any{"access_token": "test-token", "chatgpt_account_id": "test-account"}, Status: StatusActive, Schedulable: true}
				body := []byte(fmt.Sprintf(`{"model":"gpt-5.5","stream":%t,"instructions":"compact","input":[{"type":"compaction_trigger"}]}`, stream))
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(body))
				c.Request.Header.Set("Content-Type", "application/json")
				MarkOpenAINativeCompactionV2(c)
				result, err := svc.Forward(context.Background(), c, account, body)
				require.NoError(t, err)
				require.NotNil(t, result)
				require.Len(t, upstream.bodies, 2)
				require.Equal(t, "gpt-6.3-astra", result.UpstreamModel)
				require.Equal(t, wantModel, result.UpstreamResponseModel)
				require.False(t, result.UpstreamResponseModelConflict)
				require.Empty(t, result.UpstreamResponseServiceTier)
			})
		}
	}
}
