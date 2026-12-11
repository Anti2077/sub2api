package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	coderws "github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestOpenAIWSHTTPBridgeRejectsUnresolvedPreviousResponseID(t *testing.T) {
	gin.SetMode(gin.TestMode)

	for _, tc := range []struct {
		name         string
		priorPayload string
		terminal     string
		responseID   string
	}{
		{name: "fresh_connection"},
		{name: "mismatching_parent", priorPayload: `{"input":[{"role":"user","content":"first"}]}`, terminal: "response.completed", responseID: "resp_other"},
		{name: "empty_history", priorPayload: `{}`, terminal: "response.completed", responseID: "resp_parent"},
		{name: "missing_response_id", priorPayload: `{"input":[{"role":"user","content":"first"}]}`, terminal: "response.completed"},
		{name: "failed_parent", priorPayload: `{"input":[{"role":"user","content":"first"}]}`, terminal: "response.failed", responseID: "resp_parent"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			upstream := &httpUpstreamRecorder{}
			if tc.priorPayload != "" {
				body := fmt.Sprintf("data: {\"type\":%q,\"response\":{\"id\":%q,\"output\":[]}}\n\n", tc.terminal, tc.responseID)
				if tc.terminal == "response.failed" {
					body = `data: {"type":"response.failed","response":{"id":"resp_parent","output":[],"error":{"type":"invalid_request_error","code":"invalid_value","message":"invalid input"}}}` + "\n\n"
				}
				upstream.responses = append(upstream.responses, &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(body))})
			}
			upstream.responses = append(upstream.responses, &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader("data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_should_not_post\",\"output\":[]}}\n\n"))})
			cfg := &config.Config{}
			cfg.Gateway.OpenAIWS.Enabled = true
			cfg.Gateway.OpenAIWS.APIKeyEnabled = true
			cfg.Gateway.OpenAIWS.ResponsesWebsocketsV2 = true
			cfg.Gateway.OpenAIWS.ModeRouterV2Enabled = true
			cfg.Gateway.OpenAIWS.ReadTimeoutSeconds = 3
			cfg.Gateway.OpenAIWS.WriteTimeoutSeconds = 3
			svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: upstream, cache: &stubGatewayCache{}, openaiWSResolver: NewOpenAIWSProtocolResolver(cfg)}
			account := &Account{
				ID: 9005, Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
				Credentials: map[string]any{"api_key": "sk-test"},
				Extra:       map[string]any{"openai_apikey_responses_websockets_v2_mode": OpenAIWSIngressModeHTTPBridge},
				Status:      StatusActive, Schedulable: true, Concurrency: 1,
			}
			errCh := make(chan error, 1)
			wsServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				conn, err := coderws.Accept(w, r, nil)
				if err != nil {
					errCh <- err
					return
				}
				defer func() { _ = conn.CloseNow() }()
				readCtx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
				_, firstMessage, err := conn.Read(readCtx)
				cancel()
				if err != nil {
					errCh <- err
					return
				}
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = r.Clone(r.Context())
				proxyErr := svc.ProxyResponsesWebSocketFromClient(r.Context(), c, conn, account, "sk-test", firstMessage, nil)
				var closeErr *OpenAIWSClientCloseError
				if errors.As(proxyErr, &closeErr) {
					_ = conn.Close(closeErr.StatusCode(), closeErr.Reason())
				}
				errCh <- proxyErr
			}))
			defer wsServer.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			client, _, err := coderws.Dial(ctx, "ws"+strings.TrimPrefix(wsServer.URL, "http"), nil)
			require.NoError(t, err)
			defer func() { _ = client.CloseNow() }()
			priorTurns := 0
			if tc.priorPayload != "" {
				priorTurns = 1
				priorFrame := `{"type":"response.create","model":"gpt-6.1-sol",` + strings.TrimPrefix(tc.priorPayload, "{")
				if tc.priorPayload == `{}` {
					priorFrame = `{"type":"response.create","model":"gpt-6.1-sol"}`
				}
				require.NoError(t, client.Write(ctx, coderws.MessageText, []byte(priorFrame)))
				_, event, err := client.Read(ctx)
				require.NoError(t, err)
				require.Equal(t, tc.terminal, gjson.GetBytes(event, "type").String())
			}
			require.NoError(t, client.Write(ctx, coderws.MessageText, []byte(`{"type":"response.create","model":"gpt-6.1-sol","previous_response_id":"resp_parent","input":[{"role":"user","content":"delta needing parent"}]}`)))
			_, event, readErr := client.Read(ctx)
			require.Equal(t, coderws.StatusPolicyViolation, coderws.CloseStatus(readErr), "unresolved parent must fail closed, received: %s", event)
			require.Contains(t, readErr.Error(), "previous_response_id")
			require.Contains(t, readErr.Error(), "full input")
			select {
			case proxyErr := <-errCh:
				var closeErr *OpenAIWSClientCloseError
				require.ErrorAs(t, proxyErr, &closeErr)
			case <-time.After(5 * time.Second):
				t.Fatal("timed out waiting for websocket bridge rejection")
			}
			require.Len(t, upstream.bodies, priorTurns, "never POST a delta whose parent cannot be reconstructed")
		})
	}

	t.Run("bound_apikey_cross_connection_turn1_allowed_but_store_false_rejected", func(t *testing.T) {
		upstream := &httpUpstreamRecorder{
			responses: []*http.Response{
				{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
					Body:       io.NopCloser(strings.NewReader("data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_next\",\"output\":[]}}\n\n")),
				},
			},
		}
		cfg := &config.Config{}
		cfg.Gateway.OpenAIWS.Enabled = true
		cfg.Gateway.OpenAIWS.APIKeyEnabled = true
		cfg.Gateway.OpenAIWS.ResponsesWebsocketsV2 = true
		cfg.Gateway.OpenAIWS.ModeRouterV2Enabled = true
		cfg.Gateway.OpenAIWS.ReadTimeoutSeconds = 3
		cfg.Gateway.OpenAIWS.WriteTimeoutSeconds = 3
		svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: upstream, cache: &stubGatewayCache{}, openaiWSResolver: NewOpenAIWSProtocolResolver(cfg)}
		account := &Account{
			ID: 9006, Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
			Credentials: map[string]any{"api_key": "sk-test"},
			Extra:       map[string]any{"openai_apikey_responses_websockets_v2_mode": OpenAIWSIngressModeHTTPBridge},
			Status:      StatusActive, Schedulable: true, Concurrency: 1,
		}
		require.NoError(t, svc.getOpenAIWSStateStore().BindResponseAccount(context.Background(), 0, "resp_bound", account.ID, time.Hour))

		runTurn1 := func(frame string) (int, coderws.StatusCode) {
			wsServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				conn, err := coderws.Accept(w, r, nil)
				if err != nil {
					return
				}
				defer func() { _ = conn.CloseNow() }()
				readCtx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
				_, firstMessage, err := conn.Read(readCtx)
				cancel()
				if err != nil {
					return
				}
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = r.Clone(r.Context())
				proxyErr := svc.ProxyResponsesWebSocketFromClient(r.Context(), c, conn, account, "sk-test", firstMessage, nil)
				var closeErr *OpenAIWSClientCloseError
				if errors.As(proxyErr, &closeErr) {
					_ = conn.Close(closeErr.StatusCode(), closeErr.Reason())
				}
			}))
			defer wsServer.Close()

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			client, _, err := coderws.Dial(ctx, "ws"+strings.TrimPrefix(wsServer.URL, "http"), nil)
			require.NoError(t, err)
			defer func() { _ = client.CloseNow() }()
			require.NoError(t, client.Write(ctx, coderws.MessageText, []byte(frame)))
			_, event, readErr := client.Read(ctx)
			if readErr != nil {
				return len(upstream.bodies), coderws.CloseStatus(readErr)
			}
			require.Equal(t, "response.completed", gjson.GetBytes(event, "type").String())
			_ = client.Close(coderws.StatusNormalClosure, "done")
			return len(upstream.bodies), coderws.StatusNormalClosure
		}

		posts, status := runTurn1(`{"type":"response.create","model":"gpt-6.1-sol","store":false,"previous_response_id":"resp_bound","input":[{"role":"user","content":"delta"}]}`)
		require.Equal(t, coderws.StatusPolicyViolation, status)
		require.Zero(t, posts)

		posts, status = runTurn1(`{"type":"response.create","model":"gpt-6.1-sol","previous_response_id":"resp_bound","input":[{"role":"user","content":"delta"}]}`)
		require.Equal(t, coderws.StatusNormalClosure, status)
		require.Equal(t, 1, posts)
		require.Equal(t, "resp_bound", gjson.GetBytes(upstream.bodies[0], "previous_response_id").String())
		require.Equal(t, "delta", gjson.GetBytes(upstream.bodies[0], "input.0.content").String())
	})
}

func TestOpenAIWSHTTPBridgeBoundParentKeepsIncompleteHistory(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name       string
		second     string
		third      string
		reject     bool
		failover   bool
		resetChain bool
	}{
		{
			name:   "native_parent_on_subsequent_turns",
			second: `{"previous_response_id":"resp_next","input":[{"role":"user","content":"second"}]}`,
			third:  `{"previous_response_id":"resp_third","input":[{"role":"user","content":"third"}]}`,
		},
		{
			name:   "store_false_cannot_replay_incomplete_chain",
			second: `{"store":false,"previous_response_id":"resp_next","input":[{"role":"user","content":"second"}]}`,
			reject: true,
		},
		{
			name:   "orphan_tool_output_cannot_replay_incomplete_chain",
			second: `{"input":[{"type":"function_call_output","call_id":"call_missing","output":"second"}]}`,
			reject: true,
		},
		{
			name:     "failover_never_replays_partial_history",
			second:   `{"previous_response_id":"resp_next","input":[{"role":"user","content":"second"}]}`,
			failover: true,
		},
		{
			name:       "self_contained_request_restores_complete_replay",
			second:     `{"input":[{"role":"user","content":"reset"}]}`,
			third:      `{"previous_response_id":"resp_third","input":[{"role":"user","content":"third"}]}`,
			resetChain: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			upstream := &httpUpstreamRecorder{}
			for _, id := range []string{"resp_next", "resp_third", "resp_final"} {
				body := fmt.Sprintf("data: {\"type\":\"response.completed\",\"response\":{\"id\":%q,\"output\":[{\"id\":%q,\"type\":\"message\",\"role\":\"assistant\",\"content\":[{\"type\":\"output_text\",\"text\":\"reply\"}]}]}}\n\n", id, "msg_"+id)
				upstream.responses = append(upstream.responses, &http.Response{
					StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}},
					Body: io.NopCloser(strings.NewReader(body)),
				})
			}
			if tc.failover {
				upstream.responses[1] = &http.Response{StatusCode: http.StatusTooManyRequests,
					Header: http.Header{"Content-Type": []string{"application/json"}},
					Body:   io.NopCloser(strings.NewReader(`{"error":{"type":"rate_limit_error","message":"rate limit exceeded"}}`))}
			}
			cfg := &config.Config{}
			cfg.Gateway.OpenAIWS.Enabled = true
			cfg.Gateway.OpenAIWS.APIKeyEnabled = true
			cfg.Gateway.OpenAIWS.ResponsesWebsocketsV2 = true
			cfg.Gateway.OpenAIWS.ModeRouterV2Enabled = true
			cfg.Gateway.OpenAIWS.ReadTimeoutSeconds = 3
			cfg.Gateway.OpenAIWS.WriteTimeoutSeconds = 3
			svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: upstream, cache: &stubGatewayCache{}, openaiWSResolver: NewOpenAIWSProtocolResolver(cfg)}
			account := &Account{ID: 9007, Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
				Credentials: map[string]any{"api_key": "sk-test"},
				Extra:       map[string]any{"openai_apikey_responses_websockets_v2_mode": OpenAIWSIngressModeHTTPBridge},
				Status:      StatusActive, Schedulable: true, Concurrency: 1}
			require.NoError(t, svc.getOpenAIWSStateStore().BindResponseAccount(context.Background(), 0, "resp_bound", account.ID, time.Hour))
			errCh := make(chan error, 1)
			wsServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				conn, err := coderws.Accept(w, r, nil)
				if err != nil {
					errCh <- err
					return
				}
				defer func() { _ = conn.CloseNow() }()
				_, first, err := conn.Read(r.Context())
				if err != nil {
					errCh <- err
					return
				}
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = r.Clone(r.Context())
				proxyErr := svc.ProxyResponsesWebSocketFromClient(r.Context(), c, conn, account, "sk-test", first, nil)
				var closeErr *OpenAIWSClientCloseError
				if errors.As(proxyErr, &closeErr) {
					_ = conn.Close(closeErr.StatusCode(), closeErr.Reason())
				}
				errCh <- proxyErr
			}))
			defer wsServer.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			client, _, err := coderws.Dial(ctx, "ws"+strings.TrimPrefix(wsServer.URL, "http"), nil)
			require.NoError(t, err)
			defer func() { _ = client.CloseNow() }()
			send := func(body string) {
				t.Helper()
				require.NoError(t, client.Write(ctx, coderws.MessageText, []byte(`{"type":"response.create","model":"gpt-6.1-sol",`+strings.TrimPrefix(body, "{"))))
			}
			readCompleted := func() {
				t.Helper()
				_, event, readErr := client.Read(ctx)
				require.NoError(t, readErr)
				require.Equal(t, "response.completed", gjson.GetBytes(event, "type").String())
			}
			send(`{"previous_response_id":"resp_bound","input":[{"role":"user","content":"delta"}]}`)
			readCompleted()
			send(tc.second)
			if tc.reject {
				_, _, err = client.Read(ctx)
				require.Equal(t, coderws.StatusPolicyViolation, coderws.CloseStatus(err))
				require.Contains(t, err.Error(), "previous_response_id")
				require.Error(t, <-errCh)
				require.Len(t, upstream.bodies, 1)
			} else if tc.failover {
				select {
				case proxyErr := <-errCh:
					retry, isCurrentTurn := OpenAIWSCurrentTurnRetryPayload(proxyErr)
					require.True(t, isCurrentTurn)
					require.Empty(t, retry, "an opaque ancestor must never be replayed on another account")
				case <-ctx.Done():
					t.Fatal("timed out waiting for current-turn failover")
				}
				require.Len(t, upstream.bodies, 2)
			} else {
				readCompleted()
				send(tc.third)
				readCompleted()
				require.NoError(t, client.Close(coderws.StatusNormalClosure, "done"))
				require.NoError(t, <-errCh)
				require.Len(t, upstream.bodies, 3)
			}
			require.Equal(t, "resp_bound", gjson.GetBytes(upstream.bodies[0], "previous_response_id").String())
			require.JSONEq(t, `[{"role":"user","content":"delta"}]`, gjson.GetBytes(upstream.bodies[0], "input").Raw)
			if tc.reject {
				return
			}
			if tc.resetChain {
				require.False(t, gjson.GetBytes(upstream.bodies[1], "previous_response_id").Exists())
				require.False(t, gjson.GetBytes(upstream.bodies[2], "previous_response_id").Exists())
				input := gjson.GetBytes(upstream.bodies[2], "input")
				require.Len(t, input.Array(), 3)
				require.Equal(t, "reset", input.Get("0.content").String())
				require.Equal(t, "assistant", input.Get("1.role").String())
				require.Equal(t, "third", input.Get("2.content").String())
				require.NotContains(t, input.Raw, "delta")
			} else {
				require.Equal(t, "resp_next", gjson.GetBytes(upstream.bodies[1], "previous_response_id").String())
				require.JSONEq(t, `[{"role":"user","content":"second"}]`, gjson.GetBytes(upstream.bodies[1], "input").Raw)
				if !tc.failover {
					require.Equal(t, "resp_third", gjson.GetBytes(upstream.bodies[2], "previous_response_id").String())
					require.JSONEq(t, `[{"role":"user","content":"third"}]`, gjson.GetBytes(upstream.bodies[2], "input").Raw)
				}
			}
		})
	}
}
