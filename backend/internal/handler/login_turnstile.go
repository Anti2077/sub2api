package handler

import (
	"net/netip"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ip"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// Never use legacy forwarded headers for exemptions. A proxy trusted for XFF
// need not sanitize CF-Connecting-IP, so accepting that header is opt-in.
func (h *AuthHandler) loginClientIP(c *gin.Context) string {
	raw := c.Request.RemoteAddr
	peer, err := netip.ParseAddr(raw)
	if err != nil {
		ap, err := netip.ParseAddrPort(raw)
		if err != nil {
			return ""
		}
		peer = ap.Addr()
	}
	if peer.Zone() != "" {
		return ""
	}
	direct := peer.Unmap().String()
	if h.cfg == nil || !h.cfg.Server.TrustedProxiesConfigured {
		return direct
	}
	// A malformed proxy list must not partially enable header trust.
	for _, rule := range h.cfg.Server.TrustedProxies {
		if !ip.ValidateIPPattern(rule) {
			return ""
		}
		if prefix, err := netip.ParsePrefix(rule); err == nil && (prefix.Bits() == 0 || prefix.Addr().Is4In6()) {
			return ""
		}
	}
	if !ip.MatchesAnyPattern(direct, h.cfg.Server.TrustedProxies) {
		return direct
	}
	// An absent or ambiguous client address must never match the proxy itself.
	values := c.Request.Header.Values("CF-Connecting-IP")
	if !h.cfg.Turnstile.TrustCFConnectingIP || len(values) != 1 {
		return ""
	}
	addr, err := netip.ParseAddr(strings.TrimSpace(values[0]))
	if err != nil || addr.Zone() != "" {
		return ""
	}
	return addr.Unmap().String()
}

func (h *AuthHandler) LoginTurnstile(c *gin.Context) {
	required, err := h.authService.LoginTurnstileRequired(c.Request.Context(), h.loginClientIP(c))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"turnstile_required": required})
}
