package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/util/urlvalidator"
)

const (
	sub2apiBalanceRequestTimeout = 15 * time.Second
	sub2apiBalanceMaxBodyBytes   = 256 * 1024
	newAPIStatusTimeout          = 3 * time.Second
	newAPIDefaultQuotaPerUnit    = 500_000
)

type Sub2APIBalanceFetcherService struct {
	httpUpstream HTTPUpstream
	cfg          *config.Config
}

func NewSub2APIBalanceFetcherService(httpUpstream HTTPUpstream, cfg *config.Config) *Sub2APIBalanceFetcherService {
	return &Sub2APIBalanceFetcherService{httpUpstream: httpUpstream, cfg: cfg}
}

const (
	poolSourceSub2API   = "sub2api"
	poolSourceNewAPI    = "newapi"
	poolSourceBilling   = "billing"
	poolSourceBillingV1 = "billing_v1"
)

var errPoolUnsupported = errors.New("unsupported upstream balance protocol")

type PoolBalance struct {
	Balance      *float64 `json:"balance,omitempty"`
	Source       string   `json:"balance_source,omitempty"`
	Scope        string   `json:"balance_scope,omitempty"`
	Unit         string   `json:"balance_unit,omitempty"`
	Unlimited    bool     `json:"balance_unlimited,omitempty"`
	RawQuotaOnly bool     `json:"raw_quota_only,omitempty"`
}

func (usage *UsageInfo) IsKnownPoolBalance() bool {
	switch usage.BalanceSource {
	case poolSourceSub2API, poolSourceNewAPI, poolSourceBilling, poolSourceBillingV1:
	default:
		return false
	}
	switch usage.BalanceScope {
	case "", "account", "key", "subscription", "estimate":
	default:
		return false
	}
	switch usage.BalanceUnit {
	case "", "USD", "CNY", "quota", "site":
		return true
	default:
		return false
	}
}

type poolProbe struct {
	transport HTTPUpstream
	account   *Account
	apiKey    string
	root      url.URL
	usageURL  string
}

func (s *Sub2APIBalanceFetcherService) FetchBalance(ctx context.Context, account *Account) (PoolBalance, error) {
	if account == nil || !account.IsPoolMode() || s == nil || s.httpUpstream == nil {
		return PoolBalance{}, errors.New("pool balance unavailable")
	}
	apiKey := strings.TrimSpace(account.GetCredential("api_key"))
	base, err := validateSub2APIBalanceBaseURL(strings.TrimSpace(account.GetCredential("base_url")), s.cfg)
	if err != nil || apiKey == "" {
		return PoolBalance{}, errors.New("invalid pool balance configuration")
	}
	root, err := url.Parse(base)
	if err != nil || root.User != nil || root.Host == "" {
		return PoolBalance{}, errors.New("invalid pool base URL")
	}
	root.Path = strings.TrimSuffix(strings.TrimSuffix(strings.TrimRight(root.Path, "/"), "/v1/usage"), "/v1")
	root.RawPath, root.Fragment, root.RawQuery, root.ForceQuery = "", "", "", false
	probe := poolProbe{transport: s.httpUpstream, account: account, apiKey: apiKey, root: *root, usageURL: buildOpenAIEndpointURL(base, "/v1/usage")}
	requestCtx, cancel := context.WithTimeout(withoutHeaderOverrideRequestScope(ctx), sub2apiBalanceRequestTimeout)
	defer cancel()
	requestCtx = WithHTTPUpstreamRedirectsDisabled(requestCtx)
	preferred := readPoolBalanceSnapshot(account).Source
	sources := []string{poolSourceSub2API, poolSourceNewAPI, poolSourceBilling, poolSourceBillingV1}
	for index, source := range sources {
		if source == preferred {
			copy(sources[1:index+1], sources[:index])
			sources[0] = source
			break
		}
	}
	for _, source := range sources {
		result, probeErr := probe.fetch(requestCtx, source)
		if !errors.Is(probeErr, errPoolUnsupported) {
			return result, probeErr
		}
	}
	return PoolBalance{}, errPoolUnsupported
}

func (probe *poolProbe) endpoint(path string) string {
	target := probe.root
	target.Path += path
	return target.String()
}

func (probe *poolProbe) get(ctx context.Context, endpoint string, authenticated bool, dest any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil || req.URL.Scheme != probe.root.Scheme || req.URL.Host != probe.root.Host {
		return errors.New("invalid pool endpoint")
	}
	req.Header.Set("Accept", "application/json")
	if authenticated {
		req.Header.Set("Authorization", "Bearer "+probe.apiKey)
		probe.account.ApplyHeaderOverrides(req.Context(), req.Header)
	}
	proxyURL := ""
	if probe.account.Proxy != nil {
		proxyURL = probe.account.Proxy.URL()
	}
	resp, err := probe.transport.Do(req, proxyURL, probe.account.ID, maxInt(probe.account.Concurrency, 1))
	if err != nil || resp == nil || resp.Body == nil {
		return errors.New("pool balance request failed")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
		return errPoolUnsupported
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("pool balance HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, sub2apiBalanceMaxBodyBytes+1))
	if err != nil || len(body) > sub2apiBalanceMaxBodyBytes {
		return errors.New("invalid pool response size")
	}
	if strings.HasPrefix(strings.TrimSpace(string(body)), "<") {
		return errPoolUnsupported
	}
	var envelope struct {
		Error   json.RawMessage `json:"error"`
		Success *bool           `json:"success"`
		Code    json.RawMessage `json:"code"`
	}
	if json.Unmarshal(body, &envelope) != nil || (envelope.Success != nil && !*envelope.Success) || (len(envelope.Error) > 0 && string(envelope.Error) != "null") {
		return errors.New("pool endpoint returned an error")
	}
	switch string(envelope.Code) {
	case "", "true", "0", "200":
	default:
		return errors.New("pool endpoint rejected request")
	}
	if json.Unmarshal(body, dest) != nil {
		return errors.New("invalid pool balance response")
	}
	return nil
}

func (probe *poolProbe) fetch(ctx context.Context, source string) (PoolBalance, error) {
	switch source {
	case poolSourceNewAPI:
		return probe.newAPI(ctx)
	case poolSourceBilling, poolSourceBillingV1:
		return probe.billing(ctx, source)
	}
	var payload struct {
		Mode      string          `json:"mode"`
		Balance   json.RawMessage `json:"balance"`
		Remaining json.RawMessage `json:"remaining"`
		Quota     struct {
			Remaining json.RawMessage `json:"remaining"`
		} `json:"quota"`
		Subscription json.RawMessage `json:"subscription"`
		Unit         string          `json:"unit"`
	}
	if err := probe.get(ctx, probe.usageURL, true, &payload); err != nil {
		return PoolBalance{}, err
	}
	for index, raw := range []json.RawMessage{payload.Balance, payload.Remaining, payload.Quota.Remaining} {
		if amount, ok := parseSub2APIBalanceNumber(raw); ok {
			scope := "account"
			if payload.Mode == "quota_limited" || index == 2 {
				scope = "key"
			} else if len(payload.Subscription) > 0 {
				scope = "subscription"
			}
			unit := "USD"
			if payload.Unit == "CNY" {
				unit = "CNY"
			} else if payload.Unit != "" && payload.Unit != "USD" {
				unit = "quota"
			}
			return PoolBalance{Balance: &amount, Source: poolSourceSub2API, Scope: scope, Unit: unit}, nil
		}
	}
	if payload.Mode != "" || len(payload.Balance) > 0 || len(payload.Remaining) > 0 {
		return PoolBalance{}, errors.New("missing upstream balance")
	}
	return PoolBalance{}, errPoolUnsupported
}

func (probe *poolProbe) newAPI(ctx context.Context) (PoolBalance, error) {
	type quota struct {
		Available json.RawMessage `json:"total_available"`
	}
	var payload struct {
		Data struct {
			Object    string          `json:"object"`
			User      *quota          `json:"user_quota"`
			Unlimited *bool           `json:"unlimited_quota"`
			Available json.RawMessage `json:"total_available"`
		} `json:"data"`
	}
	if err := probe.get(ctx, probe.endpoint("/api/usage/token/"), true, &payload); err != nil {
		return PoolBalance{}, err
	}
	data := payload.Data
	if data.Object != "token_usage" && (data.Object != "" || data.Unlimited == nil) {
		return PoolBalance{}, errPoolUnsupported
	}
	raw, scope := data.Available, "key"
	if data.User != nil {
		raw, scope = data.User.Available, "account"
	} else if data.Unlimited != nil && *data.Unlimited {
		return PoolBalance{Source: poolSourceNewAPI, Scope: "key", Unlimited: true}, nil
	}
	amount, ok := parseSub2APIBalanceNumber(raw)
	if !ok {
		return PoolBalance{}, errors.New("missing New API quota")
	}
	var status struct {
		Data struct {
			PerUnit        json.RawMessage `json:"quota_per_unit"`
			Display        string          `json:"quota_display_type"`
			Currency       *bool           `json:"display_in_currency"`
			Exchange       json.RawMessage `json:"usd_exchange_rate"`
			CustomExchange json.RawMessage `json:"custom_currency_exchange_rate"`
		} `json:"data"`
	}
	budget := newAPIStatusTimeout
	if deadline, ok := ctx.Deadline(); ok {
		budget = min(budget, time.Until(deadline)/2)
	}
	statusCtx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	unit := "quota"
	previous := readPoolBalanceSnapshot(probe.account)
	rawOnly := previous.Source == poolSourceNewAPI && (previous.RawQuotaOnly || (previous.Unit != "" && previous.Unit != "quota"))
	if err := probe.get(statusCtx, probe.endpoint("/api/status"), false, &status); err == nil {
		meta := status.Data
		display := strings.ToUpper(strings.TrimSpace(meta.Display))
		perUnit, valid := parseSub2APIBalanceNumber(meta.PerUnit)
		if valid && perUnit > 0 {
			switch {
			case display == "CNY":
				if rate, ok := parseSub2APIBalanceNumber(meta.Exchange); ok && rate > 0 {
					amount, unit = amount/perUnit*rate, "CNY"
				}
			case display == "CUSTOM":
				if rate, ok := parseSub2APIBalanceNumber(meta.CustomExchange); ok && rate > 0 {
					amount, unit = amount/perUnit*rate, "site"
				}
			case display == "USD" || (display == "" && meta.Currency != nil && *meta.Currency):
				amount, unit = amount/perUnit, "USD"
			}
		}
		rawOnly = unit == "quota" && (rawOnly || display != "" || meta.Currency != nil || len(meta.PerUnit) > 0)
	}
	if ctx.Err() != nil || math.IsInf(amount, 0) || math.IsNaN(amount) {
		return PoolBalance{}, errors.New("invalid New API quota conversion")
	}
	return PoolBalance{Balance: &amount, Source: poolSourceNewAPI, Scope: scope, Unit: unit, RawQuotaOnly: rawOnly}, nil
}

func (probe *poolProbe) billing(ctx context.Context, source string) (PoolBalance, error) {
	prefix := "/dashboard/billing/"
	if source == poolSourceBillingV1 {
		prefix = "/v1" + prefix
	}
	var subscription struct {
		Object string          `json:"object"`
		Limit  json.RawMessage `json:"hard_limit_usd"`
	}
	if err := probe.get(ctx, probe.endpoint(prefix+"subscription"), true, &subscription); err != nil {
		return PoolBalance{}, err
	}
	limit, ok := parseSub2APIBalanceNumber(subscription.Limit)
	if !ok || (subscription.Object != "" && subscription.Object != "billing_subscription") {
		return PoolBalance{}, errPoolUnsupported
	}
	if limit == 100000000 {
		return PoolBalance{Source: source, Scope: "key", Unlimited: true}, nil
	}
	var usage struct {
		Used json.RawMessage `json:"total_usage"`
	}
	if err := probe.get(ctx, probe.endpoint(prefix+"usage"), true, &usage); err != nil {
		return PoolBalance{}, err
	}
	used, ok := parseSub2APIBalanceNumber(usage.Used)
	if !ok || used < 0 {
		return PoolBalance{}, errors.New("invalid dashboard usage")
	}
	remaining := limit - used/100
	if math.IsInf(remaining, 0) {
		return PoolBalance{}, errors.New("invalid dashboard amount")
	}
	return PoolBalance{Balance: &remaining, Source: source, Scope: "estimate", Unit: "site"}, nil
}

func validateSub2APIBalanceBaseURL(raw string, cfg *config.Config) (string, error) {
	if cfg == nil {
		return urlvalidator.ValidateURLFormat(raw, false)
	}
	if !cfg.Security.URLAllowlist.Enabled {
		return urlvalidator.ValidateURLFormat(raw, cfg.Security.URLAllowlist.AllowInsecureHTTP)
	}
	return urlvalidator.ValidateHTTPSURL(raw, urlvalidator.ValidationOptions{
		AllowedHosts:     cfg.Security.URLAllowlist.UpstreamHosts,
		RequireAllowlist: true,
		AllowPrivate:     cfg.Security.URLAllowlist.AllowPrivateHosts,
	})
}

func parseSub2APIBalanceNumber(raw json.RawMessage) (float64, bool) {
	if len(raw) == 0 || string(raw) == "null" {
		return 0, false
	}
	var number float64
	if err := json.Unmarshal(raw, &number); err == nil && !math.IsNaN(number) && !math.IsInf(number, 0) {
		return number, true
	}
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		parsed, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
		if err == nil && !math.IsNaN(parsed) && !math.IsInf(parsed, 0) {
			return parsed, true
		}
	}
	return 0, false
}
