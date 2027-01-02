//go:build integration

package routes

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type receiptAccounts struct {
	service.AccountRepository
	rows []service.Account
}

func (a *receiptAccounts) GetByID(_ context.Context, id int64) (*service.Account, error) {
	for _, r := range a.rows {
		if id == r.ID {
			return &r, nil
		}
	}
	return nil, service.ErrNoAvailableAccounts
}
func (a *receiptAccounts) ListSchedulableByGroupIDAndPlatform(context.Context, int64, string) ([]service.Account, error) {
	return a.rows, nil
}
func (a *receiptAccounts) ListSchedulableByPlatform(context.Context, string) ([]service.Account, error) {
	return a.rows, nil
}
func (a *receiptAccounts) ListSchedulableUngroupedByPlatform(context.Context, string) ([]service.Account, error) {
	return a.rows, nil
}

type receiptVendor struct {
	service.HTTPUpstream
	t               *testing.T
	db              *sql.DB
	token, mode, id string
	reply, picture  []byte
	posts, gets     int
}

func (v *receiptVendor) Do(r *http.Request, proxy string, account int64, _ int) (*http.Response, error) {
	t := v.t
	require.True(t, service.HTTPUpstreamPublicHostsOnly(r.Context()))
	require.True(t, service.HTTPUpstreamRedirectsDisabled(r.Context()))
	require.Empty(t, proxy)
	require.Empty(t, r.Header.Get("X-Image-Request-Id"))
	var state string
	var id sql.NullString
	var spend sql.NullFloat64
	require.NoError(t, v.db.QueryRow("SELECT state,upstream_id,purchase_cny FROM image_purchase_receipts WHERE token_hash=$1 AND account_id=$2", service.HashIdempotencyKey(v.token), account).Scan(&state, &id, &spend))
	if r.Method == "POST" {
		v.posts++
		require.Equal(t, "submitting", state)
		require.Equal(t, "https://ops.monoai.cc/v1/images/generations", r.URL.String())
		require.Equal(t, "Bearer mock-upstream", r.Header.Get("Authorization"))
		require.Nil(t, r.GetBody)
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.JSONEq(t, `{"model":"sr-5.5","prompt":"cloud","size":"1024x1024","quality":"1k","aspect_ratio":"1:1","n":1,"async":false}`, string(body))
		if v.mode == "lost" {
			return nil, context.DeadlineExceeded
		}
		code := 200
		if v.mode == "invalid_result" {
			code = 502
		}
		return &http.Response{StatusCode: code, Body: io.NopCloser(bytes.NewReader(v.reply))}, nil
	}
	require.Equal(t, "GET", r.Method)
	require.Equal(t, testMonoHost, r.URL.Host)
	require.Empty(t, r.Header.Get("Authorization"))
	require.Equal(t, "acknowledged", state)
	require.Equal(t, v.id, id.String)
	require.Equal(t, 0.16, spend.Float64)
	v.gets++
	switch v.mode {
	case "timeout":
		return nil, context.DeadlineExceeded
	case "download_failed":
		return nil, io.ErrUnexpectedEOF
	}
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"image/png"}}, Body: io.NopCloser(bytes.NewReader(v.picture))}, nil
}

// Optional private evidence is never embedded in the public repository.
// CI uses a deterministic PNG with the same dimensions and a synthetic receipt.
func loadReceiptImage(t *testing.T) ([]byte, []byte, string) {
	var picture, reply []byte
	if dir := os.Getenv("MONO_IMAGE_FIXTURE"); dir != "" {
		var err error
		picture, err = os.ReadFile(filepath.Join(dir, "rio.png"))
		require.NoError(t, err)
		require.Equal(t, "cd7dde2230e3bbe4f43fc63c4134ec890d92238f55dfed00619aa735b47ef4fb", fmt.Sprintf("%x", sha256.Sum256(picture)))
		reply, err = os.ReadFile(filepath.Join(dir, "rio.json"))
		require.NoError(t, err)
	} else {
		var b bytes.Buffer
		now := time.Now().Unix()
		require.NoError(t, png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 1248, 832))))
		picture = b.Bytes()
		reply = []byte(fmt.Sprintf(`{"id":"img_test","model":"sr-5.5","resolved_model":"sr-5.5","created":%d,"expires_at":%d,"data":[{"url":"https://%s/redacted.png"}],"usage":{"cost_rmb":0.16,"currency":"CNY"}}`, now, now+86400, testMonoHost))
	}
	img, kind, err := image.Decode(bytes.NewReader(picture))
	require.NoError(t, err)
	require.Equal(t, "png", kind)
	require.Equal(t, image.Rect(0, 0, 1248, 832), img.Bounds())
	var data struct {
		ID      string `json:"id"`
		Created int64  `json:"created"`
		Expires int64  `json:"expires_at"`
	}
	require.NoError(t, json.Unmarshal(reply, &data))
	require.Equal(t, int64(86400), data.Expires-data.Created)
	t.Logf("PNG %v sha256=%x task=%s", img.Bounds(), sha256.Sum256(picture), data.ID)
	if data.Expires <= time.Now().Unix()+120 {
		reply = bytes.ReplaceAll(reply, fmt.Appendf(nil, "%d", data.Expires), fmt.Appendf(nil, "%d", time.Now().Unix()+86400))
	}
	return picture, reply, data.ID
}

func checkMonoImagePurchase(t *testing.T, db *sql.DB) {
	picture, reply, id := loadReceiptImage(t)
	cfg := &config.Config{RunMode: config.RunModeSimple}
	cfg.Gateway.MaxBodySize = 1 << 20
	settings := &videoFlowSettings{multiplier: "1"}
	price := 0.20
	group := &service.Group{ID: 701, Platform: service.PlatformOpenAI, Status: service.StatusActive, Hydrated: true, SubscriptionType: service.SubscriptionTypeStandard, AllowImageGeneration: true, ImageCountBilling: true, ImageRateIndependent: true, ImageRateMultiplier: 1, ImagePrice1K: &price, ModelAllowlist: service.GroupModelAllowlist{Enabled: true, Models: []string{"sr-5.5"}}}
	for _, mode := range []string{"size_mismatch", "download_failed", "timeout", "lost", "invalid_result"} {
		t.Run(mode, func(t *testing.T) {
			v := &receiptVendor{db: db, t: t, token: uuid.NewString(), mode: mode, id: id, picture: picture, reply: reply}
			accounts := &receiptAccounts{}
			for i := 0; i < 2; i++ {
				accounts.rows = append(accounts.rows, service.Account{ID: int64(702 + i), Name: "mock", GroupIDs: []int64{701}, Status: service.StatusActive, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Schedulable: true, Priority: i, Credentials: map[string]any{"api_key": "mock-upstream", "base_url": "https://ops.monoai.cc/v1", "model_mapping": map[string]any{"sr-5.5": "sr-5.5"}}})
			}
			for i := 0; i < 2; i++ {
				gateway := service.NewOpenAIGatewayService(accounts, nil, nil, nil, nil, nil, nil, cfg, nil, nil, nil, nil, nil, v, nil, nil, nil, nil, nil, nil, service.NewSettingService(settings, cfg), nil)
				gateway.ConfigureVideoJobs(repository.NewVideoJobs(db), nil, nil)
				t.Cleanup(gateway.CloseOpenAIWSPool)
				billing := service.NewBillingCacheService(nil, nil, nil, nil, nil, nil, cfg, nil)
				t.Cleanup(billing.Stop)
				h := handler.NewOpenAIGatewayHandler(gateway, service.NewConcurrencyService(nil), billing, service.NewAPIKeyService(nil, nil, nil, nil, nil, nil, cfg), nil, nil, nil, nil, cfg)
				w := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(w)
				c.Request = httptest.NewRequest("POST", "/v1/images/generations", strings.NewReader(`{"model":"sr-5.5","variant_id":"sr-square-1k","aspect_ratio":"1:1","size":"1024x1024","n":1,"quality":"1k","response_format":"b64_json","prompt":"cloud"}`))
				c.Request.Header.Set("Content-Type", "application/json")
				c.Request.Header.Set("X-Image-Request-Id", v.token)
				c.Request.Header.Set("X-Image-Expected-Cost", "0.20")
				c.Set(string(middleware.ContextKeyAPIKey), &service.APIKey{ID: int64(703 + i), UserID: 700, GroupID: &group.ID, Group: group, User: &service.User{ID: 700, Status: service.StatusActive, Balance: 6}})
				c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 700})
				h.Images(c)
				require.Equal(t, 409, w.Code, w.Body.String())
				require.Contains(t, w.Body.String(), "image_reconciliation_required")
				for _, secret := range []string{id, testMonoHost, "0.16", "mock-upstream", "balance_after"} {
					require.NotContains(t, w.Body.String(), secret)
				}
				require.Equal(t, 1, v.posts)
				accounts.rows = accounts.rows[1:]
			}
			var state string
			var upstream sql.NullString
			var spend sql.NullFloat64
			var width, height, expiry sql.NullInt64
			require.NoError(t, db.QueryRow(`SELECT state,upstream_id,purchase_cny,output_width,output_height,upstream_expires_at FROM image_purchase_receipts WHERE user_id=700 AND api_key_id=703 AND token_hash=$1 AND requested_size='1024x1024'`, service.HashIdempotencyKey(v.token)).Scan(&state, &upstream, &spend, &width, &height, &expiry))
			if mode == "lost" {
				require.False(t, spend.Valid)
				require.False(t, upstream.Valid)
				require.Equal(t, "timeout", state)
				require.Zero(t, v.gets)
			} else {
				require.Equal(t, id, upstream.String)
				require.Equal(t, 0.16, spend.Float64)
				require.True(t, expiry.Valid)
				require.Equal(t, mode, state)
				if mode == "invalid_result" {
					require.Zero(t, v.gets)
				} else {
					require.Equal(t, 1, v.gets)
				}
			}
			if mode == "size_mismatch" {
				require.Equal(t, int64(1248), width.Int64)
				require.Equal(t, int64(832), height.Int64)
			}
			t.Logf("2 requests, POST=%d GET=%d state=%s task=%v CNY=%v width=%d height=%d", v.posts, v.gets, state, upstream, spend, width.Int64, height.Int64)
		})
	}
	var unchanged bool
	require.NoError(t, db.QueryRow("SELECT balance=6 AND (SELECT count(*) FROM usage_logs)=0 AND (SELECT count(*) FROM image_purchase_receipts)=5 FROM users WHERE id=700").Scan(&unchanged))
	require.True(t, unchanged)
	t.Run("ConcurrentClaim", func(t *testing.T) {
		jobs := repository.NewVideoJobs(db)
		token := service.HashIdempotencyKey(uuid.NewString())
		type result struct {
			claimed bool
			err     error
		}
		results := make(chan result, 8)
		for i := 0; i < 8; i++ {
			go func() {
				ok, err := jobs.ClaimImagePurchase(t.Context(), service.ImagePurchase{RequestID: "image:" + uuid.NewString(), TokenHash: token, UserID: 700, KeyID: int64(703 + i), AccountID: int64(702 + i), GroupID: 701, Model: "sr-5.5", Size: "1024x1024"})
				results <- result{ok, err}
			}()
		}
		n := 0
		for range 8 {
			r := <-results
			require.NoError(t, r.err)
			if r.claimed {
				n++
			}
		}
		require.Equal(t, 1, n)
		t.Logf("8 concurrent claims, winners=%d", n)
	})
}

func (*videoFlowSettings) GetValue(context.Context, string) (string, error) {
	return "", service.ErrSettingNotFound
}
