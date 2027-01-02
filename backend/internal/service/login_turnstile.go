package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ip"
)

// Keep the whole list closed on corruption, including a malformed trailing item.
func parseLoginAllowlist(raw string) []string {
	if raw == "" || raw == "[]" {
		return []string{}
	}
	var entries []string
	if json.Unmarshal([]byte(raw), &entries) != nil {
		return []string{}
	}
	normalized, err := normalizeLoginAllowlist(entries)
	if err != nil {
		return []string{}
	}
	return normalized
}

func normalizeLoginAllowlist(entries []string) ([]string, error) {
	if len(entries) > 256 {
		return nil, fmt.Errorf("Turnstile login allowlist supports at most 256 entries")
	}
	result := make([]string, 0, len(entries))
	seen := make(map[string]bool)
	for i, entry := range entries {
		entry = strings.TrimSpace(entry)
		if addr, err := netip.ParseAddr(entry); err == nil && addr.Zone() == "" {
			entry = addr.Unmap().String()
		} else if prefix, err := netip.ParsePrefix(entry); err == nil && prefix.Bits() > 0 && !prefix.Addr().Is4In6() && prefix == prefix.Masked() {
			entry = prefix.String()
		} else {
			return nil, fmt.Errorf("Turnstile login allowlist entry %d must be an IP or network CIDR with a nonzero prefix", i+1)
		}
		if !seen[entry] {
			result = append(result, entry)
			seen[entry] = true
		}
	}
	return result, nil
}

func (cfg CaptchaProviderConfig) exemptLogin(clientIP string) bool {
	return cfg.TurnstileEnabled && !cfg.Tencent.Enabled && !cfg.Aliyun.Enabled &&
		strings.TrimSpace(cfg.TurnstileSecretKey) != "" && clientIP != "" &&
		ip.MatchesAnyPattern(clientIP, cfg.TurnstileLoginAllowlist)
}

// LoginTurnstileRequired is only a rendering hint. Login reads a fresh snapshot.
func (s *AuthService) LoginTurnstileRequired(ctx context.Context, clientIP string) (bool, error) {
	if s.settingService == nil {
		return true, ErrServiceUnavailable
	}
	cfg, err := s.settingService.GetCaptchaProviderConfig(ctx)
	if err != nil {
		return true, ErrServiceUnavailable
	}
	return cfg.TurnstileEnabled && (s.turnstileService == nil || !cfg.exemptLogin(clientIP)), nil
}
