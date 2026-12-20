package service

import (
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"net/url"
	"strings"
)

// Explicit credential values (including false and empty arrays) always win.
// Custom domains are a conservative default, not proof of a billing API.
func isRelayAccountEndpoint(platform, typ string, credentials map[string]any) bool {
	if !IsUpstreamBillingProbeIdentity(platform, typ) || platform == PlatformTypeSafe {
		return false
	}
	base, _ := credentials["base_url"].(string)
	account := &Account{Platform: platform, Type: typ, Credentials: credentials}
	if account.RoutesProtocolByInbound() && account.IsAdaptiveAPIProtocol() {
		base = account.GetCNProtocolBaseURL(APIProtocolChatCompletions)
	}
	parsed, err := url.Parse(strings.TrimSpace(base))
	return err == nil && (parsed.Scheme == "https" || parsed.Scheme == "http") && parsed.Hostname() != "" && parsed.User == nil && !upstreamBillingProbeTargetIsOfficialAPI(base)
}
func accountSettingBool(extra map[string]any, key string) *bool {
	if value, ok := extra[key].(bool); ok {
		return &value
	}
	return nil
}

func applyRelayCreateDefaults(input *CreateAccountInput, extra map[string]any) error {
	template := input.AccountTemplate
	if template == "" {
		template, _ = extra["account_connection_template"].(string)
	}
	if template != "" && template != "auto" && template != "relay" && template != "direct" {
		return infraerrors.BadRequest("INVALID_ACCOUNT_TEMPLATE", "Select auto, relay or direct account template")
	}
	relay := isRelayAccountEndpoint(input.Platform, input.Type, input.Credentials)
	if template == "relay" && !relay {
		return infraerrors.BadRequest("INVALID_RELAY_TEMPLATE", "Relay template requires an API-key account with a custom HTTP endpoint")
	}
	if template != "" {
		extra["account_connection_template"] = template
	}
	if template == "direct" || !relay {
		return nil
	}
	// Clone before filling defaults; callers may retain the original map.
	credentials := make(map[string]any, len(input.Credentials)+3)
	for k, v := range input.Credentials {
		credentials[k] = v
	}
	for k, v := range map[string]any{"pool_mode": true, "custom_error_codes_enabled": true, "custom_error_codes": []int{403}} {
		if _, exists := credentials[k]; !exists {
			credentials[k] = v
		}
	}
	input.Credentials = credentials
	if input.ProbeEnabled == nil {
		value := true
		input.ProbeEnabled = &value
	}
	if input.RateSyncEnabled == nil {
		value := input.ProbeEnabled != nil && *input.ProbeEnabled
		input.RateSyncEnabled = &value
	}
	return nil
}
