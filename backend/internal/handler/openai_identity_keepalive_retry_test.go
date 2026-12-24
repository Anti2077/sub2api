//go:build unit

package handler

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestIdentityProbeRetriesKeepaliveOnlyOnPinnedAccount(t *testing.T) {
	for _, path := range []string{"/v1/chat/completions", "/v1/messages"} {
		t.Run(path, func(t *testing.T) {
			accounts := preContentAccounts(2)
			rec, upstream := serveMessagesScenario(t, preContentFailoverScenario{
				path: path, accounts: accounts, identityTarget: accounts[0].ID,
				requestBody: `{"model":"gpt-5.4","max_tokens":32,"messages":[{"role":"user","content":"` + strings.Repeat("a", 70*1024) + `"}],"stream":true}`,
				respond: func(call int) (*http.Response, error) {
					if call == 1 {
						return chatKeepaliveStallThenEnd(preContentHandlerFailed), nil
					}
					return preContentSSEResponse(io.NopCloser(strings.NewReader(preContentHandlerSuccess))), nil
				},
			})
			body := rec.Body.String()
			require.Equal(t, 2, upstream.calls(), "body: %q", body)
			upstream.mu.Lock()
			hits := append([]int64(nil), upstream.hits...)
			upstream.mu.Unlock()
			require.Equal(t, []int64{accounts[0].ID, accounts[0].ID}, hits)
			if path == "/v1/messages" {
				require.True(t, strings.HasPrefix(body, "event: ping\ndata: "), "body: %q", body)
			} else {
				require.True(t, strings.HasPrefix(body, ":\n\n"), "body: %q", body)
			}
			require.Contains(t, body, "answer from second account")
			require.NotContains(t, body, "event: error")
			requireNoBareJSONLine(t, body)
		})
	}
}

func TestIdentityProbeSemanticOutputPreventsReplay(t *testing.T) {
	accounts := preContentAccounts(2)
	terminal := strings.LastIndex(preContentHandlerSuccess, `data: {"type":"response.completed"`)
	require.Positive(t, terminal)
	rec, upstream := serveMessagesScenario(t, preContentFailoverScenario{
		path: "/v1/chat/completions", accounts: accounts, identityTarget: accounts[0].ID,
		respond: func(int) (*http.Response, error) {
			return preContentSSEResponse(io.NopCloser(strings.NewReader(preContentHandlerSuccess[:terminal] + preContentHandlerFailed))), nil
		},
	})
	require.Equal(t, 1, upstream.calls(), "body: %q", rec.Body.String())
	require.Contains(t, rec.Body.String(), "answer from second account")
	requireNoBareJSONLine(t, rec.Body.String())
}

func TestIdentityProbeKeepaliveExhaustionStaysSSEAndNeverSwitches(t *testing.T) {
	accounts := preContentAccounts(2)
	rec, upstream := serveMessagesScenario(t, preContentFailoverScenario{
		path: "/v1/chat/completions", accounts: accounts, identityTarget: accounts[0].ID,
		requestBody: `{"model":"gpt-5.4","messages":[{"role":"user","content":"` + strings.Repeat("a", 70*1024) + `"}],"stream":true}`,
		respond: func(call int) (*http.Response, error) {
			if call == 1 {
				return chatKeepaliveStallThenEnd(preContentHandlerFailed), nil
			}
			return preContentSSEResponse(io.NopCloser(strings.NewReader(preContentHandlerFailed))), nil
		},
	})
	require.Equal(t, service.IdentityProbeMaxRetries+1, upstream.calls(), "body: %q", rec.Body.String())
	upstream.mu.Lock()
	hits := append([]int64(nil), upstream.hits...)
	upstream.mu.Unlock()
	for _, id := range hits {
		require.Equal(t, accounts[0].ID, id)
	}
	require.Contains(t, rec.Body.String(), "event: error\ndata: {")
	requireNoBareJSONLine(t, rec.Body.String())
}
