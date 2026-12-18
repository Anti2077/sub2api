package service

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

type poolProtocolHTTP struct {
	sub2APIBalanceHTTPStub
	test        *testing.T
	replies     map[string]string
	paths       []string
	failure     int
	stallStatus bool
}

func (stub *poolProtocolHTTP) Do(req *http.Request, _ string, accountID int64, _ int) (*http.Response, error) {
	path := req.URL.Path
	stub.paths = append(stub.paths, path)
	require.Equal(stub.test, int64(42), accountID)
	require.Equal(stub.test, "pool.example.test", req.URL.Host)
	require.True(stub.test, HTTPUpstreamRedirectsDisabled(req.Context()))
	require.Nil(stub.test, headerOverrideScopeFromContext(req.Context()))
	require.Equal(stub.test, http.MethodGet, req.Method)
	require.Empty(stub.test, req.URL.RawQuery)
	if strings.HasSuffix(path, "/api/status") {
		require.Empty(stub.test, req.Header.Get("Authorization"))
		require.Empty(stub.test, req.Header.Get("X-Pool-Route"))
		if stub.stallStatus {
			<-req.Context().Done()
			return nil, req.Context().Err()
		}
	} else {
		require.Equal(stub.test, "Bearer test-key", req.Header.Get("Authorization"))
	}
	body, found := stub.replies[path]
	status := http.StatusOK
	if stub.failure != 0 {
		status = stub.failure
	} else if !found {
		status = http.StatusNotFound
	}
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestPoolBalanceNewAPIAccountAndCachedProtocol(t *testing.T) {
	account := poolBalanceAccount(42)
	account.Credentials["base_url"] = "https://pool.example.test/relay/v1/"
	account.Credentials[credKeyHeaderOverrideEnabled] = true
	account.Credentials[credKeyHeaderOverrides] = map[string]string{"x-pool-route": "static-route"}
	const token = "/relay/api/usage/token/"
	const status = "/relay/api/status"
	upstream := &poolProtocolHTTP{test: t, replies: map[string]string{
		"/relay/v1/usage": "<!doctype html><html>app</html>",
		token:             `{"code":true,"data":{"object":"token_usage","unlimited_quota":true,"total_available":9999,"user_quota":{"total_available":0}}}`,
		status:            `{"success":true,"data":{"quota_per_unit":250000,"quota_display_type":"CNY","usd_exchange_rate":7.25}}`,
	}}
	repo := newPoolBalanceRepo(account)
	svc := &AccountUsageService{accountRepo: repo}
	svc.SetSub2APIBalanceFetcher(NewSub2APIBalanceFetcherService(upstream, nil))
	ctx := WithHeaderOverrideRequestScope(context.Background(), 101, 202, nil)
	get := func(force bool) *UsageInfo {
		usage, err := svc.GetUsage(ctx, account.ID, force)
		require.NoError(t, err)
		return usage
	}
	first := get(true)
	require.Empty(t, first.Error)
	require.Equal(t, 0.0, *first.Balance)
	require.False(t, first.BalanceUnlimited)
	require.Equal(t, "account", first.BalanceScope)
	require.Equal(t, "newapi", first.BalanceSource)
	require.Equal(t, "CNY", first.BalanceUnit)
	require.Equal(t, []string{"/relay/v1/usage", token, status}, upstream.paths)
	upstream.paths = nil
	require.Equal(t, first, get(false))
	require.Empty(t, upstream.paths)
	upstream.replies[token] = `{"code":true,"data":{"object":"token_usage","unlimited_quota":false,"total_available":1000,"user_quota":{"total_available":"500000"}}}`
	updated := get(true)
	require.Equal(t, 14.5, *updated.Balance)
	require.Equal(t, []string{token, status}, upstream.paths)
	upstream.paths = nil
	upstream.failure = http.StatusTooManyRequests
	failed := get(true)
	require.Equal(t, []string{token}, upstream.paths)
	require.NotEmpty(t, failed.Error)
	failed.Error = ""
	require.Equal(t, updated, failed)
	upstream.failure = 0
	delete(upstream.replies, token)
	upstream.replies["/relay/v1/usage"] = `{"balance":3}`
	require.Equal(t, "sub2api", get(true).BalanceSource)
}

func TestPoolBalanceProtocols(t *testing.T) {
	const token = "/api/usage/token/"
	const status = "/api/status"
	const limited = `{"success":true,"data":{"object":"token_usage","total_available":1500000,"unlimited_quota":false}}`
	for _, test := range []struct {
		name                string
		replies             map[string]string
		source, scope, unit string
		amount              float64
		count               int
	}{
		{"sub-key", map[string]string{"/v1/usage": `{"mode":"quota_limited","remaining":0}`}, "sub2api", "key", "USD", 0, 1},
		{"subscription", map[string]string{"/v1/usage": `{"remaining":2,"subscription":{}}`}, "sub2api", "subscription", "USD", 2, 1},
		{"key-usd", map[string]string{token: limited, status: `{"data":{"quota_per_unit":500000,"quota_display_type":"USD"}}`}, "newapi", "key", "USD", 3, 3},
		{"key-legacy", map[string]string{token: limited, status: `{"data":{"quota_per_unit":100000,"display_in_currency":true}}`}, "newapi", "key", "USD", 15, 3},
		{"raw", map[string]string{token: limited}, "newapi", "key", "quota", 1500000, 3},
		{"invalid-scale", map[string]string{token: limited, status: `{"data":{"quota_per_unit":0,"quota_display_type":"USD"}}`}, "newapi", "key", "quota", 1500000, 3},
		{"unlimited", map[string]string{token: `{"code":true,"data":{"object":"token_usage","unlimited_quota":true,"total_available":0}}`}, "newapi", "key", "", 0, 2},
		{"dashboard", map[string]string{"/dashboard/billing/subscription": `{"object":"billing_subscription","hard_limit_usd":"15.5"}`, "/dashboard/billing/usage": `{"object":"list","total_usage":325}`}, "billing", "estimate", "site", 12.25, 4},
		{"dashboard-v1", map[string]string{"/v1/dashboard/billing/subscription": `{"hard_limit_usd":3}`, "/v1/dashboard/billing/usage": `{"total_usage":350}`}, "billing_v1", "estimate", "site", -0.5, 5},
		{"dashboard-sentinel", map[string]string{"/dashboard/billing/subscription": `{"hard_limit_usd":100000000}`}, "billing", "key", "", 0, 3},
	} {
		t.Run(test.name, func(t *testing.T) {
			upstream := &poolProtocolHTTP{test: t, replies: test.replies}
			result, err := NewSub2APIBalanceFetcherService(upstream, nil).FetchBalance(context.Background(), poolBalanceAccount(42))
			require.NoError(t, err)
			require.Equal(t, test.source, result.Source)
			require.Equal(t, test.scope, result.Scope)
			require.Equal(t, test.unit, result.Unit)
			require.Len(t, upstream.paths, test.count)
			if test.unit == "" {
				require.True(t, result.Unlimited)
				require.Nil(t, result.Balance)
			} else {
				require.False(t, result.Unlimited)
				require.Equal(t, test.amount, *result.Balance)
			}
		})
	}
}

func TestPoolBalanceNewAPIWalletDisplay(t *testing.T) {
	const token = `/api/usage/token/`
	const status = `/api/status`
	const wallet = `{"data":{"object":"token_usage","total_available":42,"user_quota":{"total_available":971492}}}`
	for _, tc := range []struct {
		name, fields, unit string
		amount             float64
		estimate           bool
	}{
		{"missing", `{}`, "quota", 971492, true},
		{"tokens", `{"quota_display_type":"TOKENS","quota_per_unit":500000}`, "quota", 971492, false},
		{"legacy-raw", `{"display_in_currency":false}`, "quota", 971492, false},
		{"bad-scale", `{"quota_display_type":"USD","quota_per_unit":0}`, "quota", 971492, false},
		{"no-rate", `{"quota_display_type":"CUSTOM","quota_per_unit":500000}`, "quota", 971492, false},
		{"custom", `{"quota_display_type":"CUSTOM","quota_per_unit":"250000","custom_currency_exchange_rate":"2.5"}`, "site", 9.71492, false},
		{"wallet", `{"quota_display_type":"CUSTOM","quota_per_unit":500000,"custom_currency_exchange_rate":1}`, "site", 1.942984, false},
		{"usd", `{"quota_display_type":"usd","quota_per_unit":500000}`, "USD", 1.942984, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			upstream := &poolProtocolHTTP{test: t, replies: map[string]string{token: wallet, status: `{"data":` + tc.fields + `}`}}
			result, err := NewSub2APIBalanceFetcherService(upstream, nil).FetchBalance(context.Background(), poolBalanceAccount(42))
			require.NoError(t, err)
			info := poolBalanceUsage(sub2apiBalanceSnapshot{PoolBalance: result})
			require.Equal(t, "account", info.BalanceScope)
			require.Equal(t, tc.unit, info.BalanceUnit)
			require.InDelta(t, tc.amount, *info.Balance, 1e-10)
			require.Equal(t, tc.estimate, info.BalanceEstimate != nil)
		})
	}
}

func TestPoolBalanceNewAPIStatusTimeoutAndStaleWallet(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		upstream := &poolProtocolHTTP{test: t, stallStatus: true, replies: map[string]string{
			"/api/usage/token/": `{"data":{"object":"token_usage","user_quota":{"total_available":971492}}}`,
		}}
		account := poolBalanceAccount(42)
		svc := &AccountUsageService{accountRepo: newPoolBalanceRepo(account)}
		svc.SetSub2APIBalanceFetcher(NewSub2APIBalanceFetcherService(upstream, nil))
		start := time.Now()
		first, err := svc.GetUsage(context.Background(), account.ID, true)
		require.NoError(t, err)
		require.Empty(t, first.Error)
		require.Equal(t, newAPIStatusTimeout, time.Since(start))
		require.Equal(t, 971492.0, *first.Balance)
		require.Equal(t, "quota", first.BalanceUnit)
		require.Equal(t, 1.942984, *first.BalanceEstimate)
		upstream.failure = http.StatusServiceUnavailable
		time.Sleep(time.Minute)
		stale, err := svc.GetUsage(context.Background(), account.ID, true)
		require.NoError(t, err)
		require.NotEmpty(t, stale.Error)
		require.Equal(t, first.UpdatedAt, stale.UpdatedAt)
		require.Equal(t, first.BalanceEstimate, stale.BalanceEstimate)
	})
}

func TestPoolBalanceRejectsErrors(t *testing.T) {
	for _, status := range []int{301, 401, 403, 429, 503} {
		upstream := &poolProtocolHTTP{test: t, failure: status}
		_, err := NewSub2APIBalanceFetcherService(upstream, nil).FetchBalance(context.Background(), poolBalanceAccount(42))
		require.Error(t, err)
		require.Len(t, upstream.paths, 1)
	}
	for _, replies := range []map[string]string{
		{"/v1/usage": `{"error":"SECRET","balance":15}`},
		{"/v1/usage": `{"balance":"NaN"}`},
		{"/v1/usage": strings.Repeat("x", sub2apiBalanceMaxBodyBytes+1)},
		{"/api/usage/token/": `{"code":false,"data":{"object":"token_usage","total_available":99}}`},
		{"/api/usage/token/": `{"code":true,"data":{"object":"token_usage","user_quota":{},"total_available":10}}`},
		{"/dashboard/billing/subscription": `{"hard_limit_usd":20}`, "/dashboard/billing/usage": `{"error":{"message":"SECRET"},"total_usage":0}`},
		{"/dashboard/billing/subscription": `{"hard_limit_usd":20}`},
	} {
		upstream := &poolProtocolHTTP{test: t, replies: replies}
		_, err := NewSub2APIBalanceFetcherService(upstream, nil).FetchBalance(context.Background(), poolBalanceAccount(42))
		require.Error(t, err)
		require.NotContains(t, err.Error(), "SECRET")
		require.NotContains(t, err.Error(), "test-key")
	}
}
