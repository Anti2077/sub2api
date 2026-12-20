//go:build unit

package service

import (
	"context"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
	"net/http"
	"testing"
)

func TestRelayBalance403SkipsPermanentCounterButPolicyStillEscalates(t *testing.T) {
	repo := &rateLimitAccountRepoStub{}
	counter := &countingOpenAI403CounterCache{openAI403CounterCacheStub: openAI403CounterCacheStub{counts: []int64{3}}}
	svc := NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
	svc.SetOpenAI403CounterCache(counter)
	account := &Account{ID: 900, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"base_url": "https://relay.example/v1", "pool_mode": true, "custom_error_codes_enabled": true, "custom_error_codes": []int{403}}}
	for i := 0; i < 4; i++ {
		require.True(t, svc.HandleUpstreamError(context.Background(), account, http.StatusForbidden, http.Header{}, []byte(`{"error":{"code":"insufficient_user_quota","message":"recharge"}}`)))
	}
	require.Equal(t, 4, repo.tempCalls)
	require.Zero(t, repo.setErrorCalls)
	require.Zero(t, counter.increments)
	require.True(t, svc.HandleUpstreamError(context.Background(), account, http.StatusForbidden, http.Header{}, []byte(`{"error":{"code":"permission_denied","message":"policy"}}`)))
	require.Equal(t, 1, repo.setErrorCalls)
	require.Equal(t, 1, counter.increments)
}
func TestRelayBalance403RequiresStructuredAccountBalanceEvidence(t *testing.T) {
	account := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"base_url": "https://relay.example", "pool_mode": true}}
	for _, body := range []string{`<html>insufficient_balance</html>`, `{"error":{"message":"insufficient_balance"}}`, `{"error":{"code":"insufficient_quota"}}`, `{"error":{"code":"permission_denied"}}`, `{"error":{"type":"access_terminated_error"}}`, `{"error":{"code":403}}`} {
		require.False(t, isRelayBalance403(account, []byte(body)), body)
	}
	valid := []byte(`{"error":{"code":"insufficient_balance"}}`)
	require.True(t, isRelayBalance403(account, valid))
	account.Type = AccountTypeOAuth
	require.False(t, isRelayBalance403(account, valid))
	account.Type = AccountTypeAPIKey
	account.Credentials["base_url"] = "https://api.openai.com"
	require.False(t, isRelayBalance403(account, valid))
}

func TestRelayBalance403DisablesPoolReplay(t *testing.T) {
	account := &Account{ID: 901, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"base_url": "https://relay.example", "pool_mode": true, "pool_mode_retry_status_codes": []int{403}, "custom_error_codes_enabled": true, "custom_error_codes": []int{403}}}
	body := []byte(`{"error":{"code":"insufficient_balance"}}`)
	require.False(t, poolModeRetryableResponse(account, http.StatusForbidden, body))
	svc := &OpenAIGatewayService{}
	err := svc.newOpenAIAccountFailoverErrorWithClassificationHeaders(account, http.StatusForbidden, http.Header{}, http.Header{}, body, "balance exhausted", true, true)
	require.False(t, err.RetryableOnSameAccount)
	require.True(t, err.ShouldRetryNextAccount())
	require.True(t, poolModeRetryableResponse(account, http.StatusForbidden, []byte(`{"error":{"code":"permission_denied"}}`)))
	account.Credentials["custom_error_codes_enabled"] = false
	require.True(t, poolModeRetryableResponse(account, http.StatusForbidden, body))
}
