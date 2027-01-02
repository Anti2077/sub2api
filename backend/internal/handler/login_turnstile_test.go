//go:build unit

package handler

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type loginCredentialProbe struct{ service.UserRepository }

func (loginCredentialProbe) GetByEmail(context.Context, string) (*service.User, error) {
	return nil, service.ErrUserNotFound
}

func TestLoginTurnstilePolicyAndEnforcement(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const allowed = "192.0.2.17"
	const proxy = "10.0.0.1:8000"
	cfg := &config.Config{Server: config.ServerConfig{TrustedProxiesConfigured: true, TrustedProxies: []string{"10.0.0.1/32"}}}
	repo := &oauthCaptchaSettingRepo{values: map[string]string{
		service.SettingKeyTurnstileEnabled:        "true",
		service.SettingKeyTurnstileSecretKey:      "test",
		service.SettingKeyBackendModeEnabled:      "true",
		service.SettingKeyTurnstileLoginAllowlist: `["192.0.2.17","198.51.100.0/26","2001:db8::/48","10.0.0.1"]`,
	}}
	settings := service.NewSettingService(repo, cfg)
	ts := service.NewTurnstileService(settings, nil)
	auth := service.NewAuthService(nil, loginCredentialProbe{}, nil, nil, cfg, settings, nil, ts, nil, nil, nil, nil, nil)
	h := &AuthHandler{cfg: cfg, settingSvc: settings, authService: auth}
	router := gin.New()
	router.Use(middleware.PrivateNoStore(), middleware.BackendModeAuthGuard(settings))
	router.GET("/api/v1/auth/login/turnstile", h.LoginTurnstile)
	router.POST("/api/v1/auth/login", h.Login)
	for _, tc := range []struct {
		name, peer      string
		cf              []string
		trustCF, exempt bool
	}{
		{"direct", allowed + ":123", nil, false, true},
		{"direct mapped", "[::ffff:192.0.2.17]:321", nil, false, true},
		{"direct spoofed XFF and real IP", "192.0.2.18:123", nil, true, false},
		{"direct spoofed CF", "192.0.2.18:123", []string{allowed}, true, false},
		{"CIDR last", "198.51.100.63:123", nil, false, true},
		{"CIDR outside", "198.51.100.64:123", nil, false, false},
		{"IPv6", "[2001:db8:0:1::23]:123", nil, false, true},
		{"proxy without opt-in", proxy, []string{allowed}, false, false},
		{"verified CF", proxy, []string{allowed}, true, true},
		{"CF overrides XFF", proxy, []string{"192.0.2.18"}, true, false},
		{"absent CF", proxy, nil, true, false},
		{"duplicate CF", proxy, []string{allowed, allowed}, true, false},
		{"combined CF", proxy, []string{allowed + ", 192.0.2.18"}, true, false},
		{"bad CF", proxy, []string{"invalid"}, true, false},
		{"invalid peer", "invalid", []string{allowed}, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg.Turnstile.TrustCFConnectingIP = tc.trustCF
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				path := "/api/v1/auth/login"
				if method == http.MethodGet {
					path += "/turnstile"
				}
				req := httptest.NewRequest(method, path, strings.NewReader(`{"email":"demo@example.org","password":"local-test","turnstile_required":false}`))
				req.RemoteAddr = tc.peer
				req.Header.Set("X-Forwarded-For", allowed)
				req.Header.Set("X-Real-IP", allowed)
				for _, value := range tc.cf {
					req.Header.Add("CF-Connecting-IP", value)
				}
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, req)
				require.Equal(t, "private, no-store", rec.Header().Get("Cache-Control"))
				if method == http.MethodGet {
					require.Equal(t, http.StatusOK, rec.Code)
					require.JSONEq(t, fmt.Sprintf(`{"code":0,"message":"success","data":{"turnstile_required":%t}}`, !tc.exempt), rec.Body.String())
				} else if tc.exempt {
					require.Equal(t, http.StatusUnauthorized, rec.Code)
					require.Contains(t, rec.Body.String(), "INVALID_CREDENTIALS")
				} else {
					require.Equal(t, http.StatusBadRequest, rec.Code)
					require.Contains(t, rec.Body.String(), "TURNSTILE_VERIFICATION_FAILED")
				}
			}
		})
	}
}

func TestLoginTurnstileInvalidProxyConfig(t *testing.T) {
	cfg := &config.Config{}
	cfg.Server.TrustedProxiesConfigured = true
	cfg.Turnstile.TrustCFConnectingIP = true
	h := &AuthHandler{cfg: cfg}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	c.Request.RemoteAddr = "192.0.2.7:1234"
	c.Request.Header.Set("CF-Connecting-IP", "192.0.2.17")
	for _, rules := range [][]string{{"0.0.0.0/0"}, {"::/0"}, {"192.0.2.7", "malformed"}} {
		cfg.Server.TrustedProxies = rules
		require.Empty(t, h.loginClientIP(c))
	}
}

func TestLoginTurnstilePublicSettingsPrivacy(t *testing.T) {
	repo := &settingHandlerPublicRepoStub{values: map[string]string{
		service.SettingKeyTurnstileEnabled:        "true",
		service.SettingKeyTurnstileLoginAllowlist: `["192.0.2.17"]`,
	}}
	h := NewSettingHandler(service.NewSettingService(repo, &config.Config{}), "test")
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/settings/public", nil)
	c.Request.RemoteAddr = "192.0.2.17:1234"
	h.GetPublicSettings(c)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), `"turnstile_enabled":true`)
	require.NotContains(t, rec.Body.String(), "192.0.2.17")
	require.NotContains(t, rec.Body.String(), service.SettingKeyTurnstileLoginAllowlist)
}
