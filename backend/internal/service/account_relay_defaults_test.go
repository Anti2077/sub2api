package service

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRelayCreateDefaultsAndExplicitOverrides(t *testing.T) {
	off := false
	for _, tc := range []struct {
		name                          string
		credentials                   map[string]any
		probe, rate                   *bool
		wantPool, wantProbe, wantRate bool
	}{
		{"defaults", map[string]any{"base_url": "https://relay.example/v1"}, nil, nil, true, true, true},
		{"explicit off", map[string]any{"base_url": "https://relay.example/v1", "pool_mode": false, "custom_error_codes_enabled": false, "custom_error_codes": []int{429}}, &off, &off, false, false, false},
		{"probe off disables inherited sync", map[string]any{"base_url": "https://relay.example/v1"}, &off, nil, true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := &CreateAccountInput{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: tc.credentials, ProbeEnabled: tc.probe, RateSyncEnabled: tc.rate}
			account, err := buildAccountForCreate(input, nil)
			require.NoError(t, err)
			require.Equal(t, tc.wantPool, account.IsPoolMode())
			require.Equal(t, tc.wantProbe, upstreamBillingProbeEnabled(account))
			require.Equal(t, tc.wantRate, account.Extra[UpstreamBillingRateSyncEnabledExtraKey] == true)
			switch tc.name {
			case "defaults":
				require.Equal(t, []int{403}, account.Credentials["custom_error_codes"])
				require.NotContains(t, tc.credentials, "pool_mode")
			case "explicit off":
				require.Equal(t, []int{429}, account.Credentials["custom_error_codes"])
				require.Equal(t, false, account.Extra[UpstreamBillingProbeEnabledExtraKey])
			}
		})
	}
}
func TestRelayDefaultsExcludeOfficialOAuthAndDirect(t *testing.T) {
	for _, tc := range []struct{ platform, typ, url, template string }{
		{PlatformOpenAI, AccountTypeAPIKey, "https://api.openai.com/v1", ""},
		{PlatformOpenAI, AccountTypeAPIKey, "https://API.OPENAI.COM.:443/v1", ""},
		{PlatformGemini, AccountTypeAPIKey, "https://generativelanguage.googleapis.com/v1", ""},
		{PlatformTypeSafe, AccountTypeAPIKey, "https://custom.example", ""},
		{PlatformMiniMax, AccountTypeAPIKey, "https://api.minimaxi.com/v1", ""},
		{PlatformKimi, AccountTypeAPIKey, "https://api.moonshot.ai/v1", ""},
		{PlatformZhipu, AccountTypeAPIKey, "https://api.z.ai/api/paas/v4", ""},
		{PlatformOpenAI, AccountTypeOAuth, "https://relay.example/v1", ""},
		{PlatformOpenAI, AccountTypeAPIKey, "https://relay.example/v1", "direct"},
		{PlatformOpenAI, AccountTypeAPIKey, "not-a-url", ""},
	} {
		t.Run(tc.platform+tc.typ+tc.url+tc.template, func(t *testing.T) {
			input := &CreateAccountInput{Platform: tc.platform, Type: tc.typ, Credentials: map[string]any{"base_url": tc.url}, AccountTemplate: tc.template}
			account, err := buildAccountForCreate(input, nil)
			require.NoError(t, err)
			require.False(t, account.IsPoolMode())
			require.NotEqual(t, true, account.Extra[UpstreamBillingRateSyncEnabledExtraKey])
		})
	}
}
func TestRelayTemplateValidation(t *testing.T) {
	on, off := true, false
	for _, input := range []*CreateAccountInput{
		{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, AccountTemplate: "relay", Credentials: map[string]any{"base_url": "https://api.openai.com"}},
		{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, AccountTemplate: "unknown"},
		{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"base_url": "https://relay.example"}, RateSyncEnabled: &on, ProbeEnabled: &off},
	} {
		_, err := buildAccountForCreate(input, nil)
		require.Error(t, err)
	}
}

func TestRelayCreateTagsKeepLegacyAndMatchExistingFolders(t *testing.T) {
	// Decoded JSON arrays and typed arrays share validation; create and copy
	// call the same builder. The folder labels are fixed production rules.
	for _, tags := range []any{[]string{"供应商：biubiu", "用途：生图", "keep"}, []any{"供应商：biubiu", "用途：生图", "keep"}, []string{"上游:biubiu", "用途:生图", "keep"}} {
		extra := map[string]any{AccountTagsExtraKey: tags}
		a, err := buildAccountForCreate(&CreateAccountInput{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"base_url": "https://relay.example"}}, extra)
		require.NoError(t, err)
		require.Contains(t, a.Extra[AccountTagsExtraKey], "上游:biubiu")
		require.Contains(t, a.Extra[AccountTagsExtraKey], "用途:生图")
		require.Contains(t, a.Extra[AccountTagsExtraKey], "keep")
		if values, ok := tags.([]string); ok && values[0] == "上游:biubiu" {
			require.Len(t, a.Extra[AccountTagsExtraKey], 3)
		} else {
			require.Contains(t, a.Extra[AccountTagsExtraKey], "供应商：biubiu")
			require.Contains(t, a.Extra[AccountTagsExtraKey], "用途：生图")
			require.Len(t, a.Extra[AccountTagsExtraKey], 5)
		}
	}
}

func TestRelayCreateTagAliasesRespectLimit(t *testing.T) {
	tags := []string{"供应商：biubiu"}
	for i := 1; i < MaxAccountTags; i++ {
		tags = append(tags, fmt.Sprint("tag-", i))
	}
	_, err := buildAccountForCreate(&CreateAccountInput{Platform: PlatformOpenAI, Type: AccountTypeAPIKey}, map[string]any{AccountTagsExtraKey: tags})
	require.Error(t, err) // Never drop a legacy label to make room for an alias.
}
