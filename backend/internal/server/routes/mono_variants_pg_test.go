//go:build integration

package routes

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/pkg/monomedia"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type variantCase struct {
	Spec   monomedia.SKU
	Unit   string
	Reject bool
}

func variantCases(t *testing.T) []variantCase {
	raw, e := os.ReadFile("testdata/mono_variants.json")
	require.NoError(t, e)
	var cases []variantCase
	require.NoError(t, json.Unmarshal(raw, &cases))
	seen := map[string]bool{}
	for _, c := range cases {
		seen[c.Spec.Model] = true
	}
	require.Len(t, seen, 98)
	return cases
}

type variantVendor struct {
	protocol string
	service.HTTPUpstream
	variantCase
	t                               *testing.T
	cache                           map[string][]byte
	mode, id                        string
	posts, polls, downloads, assets int
	delivered                       []byte
}

func (v *variantVendor) configure(g *service.Group, a *service.Account) {
	s := v.Spec
	g.ModelAllowlist.Models = []string{s.Model}
	a.Credentials["model_mapping"] = map[string]any{s.Model: s.Model}
	if a.Extra == nil {
		a.Extra = map[string]any{}
	}
	if v.protocol != "" {
		kind := "video"
		if s.Seconds == 0 {
			kind = "image"
			price := float64(s.RetailFen) / 100
			g.ImagePrice1K = &price
			g.ModelAllowlist.Models = append(g.ModelAllowlist.Models, "plain-text")
		}
		a.Credentials["base_url"] = "https://edge.example.org/v1"
		a.Extra = map[string]any{service.MediaCatalogExtraKey: map[string]any{"enabled": v.mode != "off", "protocol": v.protocol, "media_type": kind, "variants": []monomedia.SKU{s}}}
		return
	}
	a.Extra[service.MonoVariantsExtraKey] = map[string]any{"enabled": v.mode != "off", "variants": []monomedia.SKU{s}}
	if s.Seconds == 0 {
		return
	}
	// Synthetic retail units for the private test database only.
	price, capRate := 100., 99.
	if s.Model == "muse-video-2.0" {
		price, capRate = 3, .4
	}
	a.Extra[service.VideoAdapterExtraKey] = map[string]any{"enabled": true, "models": []any{map[string]any{"model": s.Model, "unit": v.Unit, "format": "prompt", "prices": map[string]float64{s.Quality: price}, "costs": map[string]float64{s.Quality: capRate}}}}
}
func (v *variantVendor) fixture(format string, w, h, n int) []byte {
	key := fmt.Sprintf("%s-%d-%d-%d", format, w, h, n)
	if b := v.cache[key]; b != nil {
		return b
	}
	var buf bytes.Buffer
	switch format {
	case "png":
		require.NoError(v.t, png.Encode(&buf, image.NewGray(image.Rect(0, 0, w, h))))
	case "jpeg":
		require.NoError(v.t, jpeg.Encode(&buf, image.NewGray(image.Rect(0, 0, w, h)), nil))
	default:
		args := []string{"-v", "error", "-f", "lavfi", "-i", fmt.Sprintf("color=blue:s=%dx%d:r=5", w, h), "-threads", "1"}
		switch format {
		case "mp4":
			args = append(args, "-t", strconv.Itoa(n), "-c:v", "libx264", "-preset", "ultrafast", "-movflags", "frag_keyframe+empty_moov", "-f", "mp4", "pipe:1")
		case "wav":
			args = []string{"-v", "error", "-f", "lavfi", "-i", "anullsrc=r=16000:cl=mono", "-t", "2", "-f", "wav", "pipe:1"}
		case "webp":
			args = append(args, "-frames:v", "1", "-c:v", "libwebp", "-f", "webp", "pipe:1")
		}
		cmd := exec.CommandContext(v.t.Context(), "/usr/bin/ffmpeg", args...)
		cmd.Stdout = &buf
		require.NoError(v.t, cmd.Run())
		if format == "wav" {
			b := buf.Bytes()
			binary.LittleEndian.PutUint32(b[4:8], uint32(len(b)-8))
			i := bytes.Index(b, []byte("data"))
			require.Positive(v.t, i)
			binary.LittleEndian.PutUint32(b[i+4:], uint32(len(b)-i-8))
		}
	}
	v.cache[key] = buf.Bytes()
	return buf.Bytes()
}
func (v *variantVendor) inputs() []monomedia.Asset {
	var assets []monomedia.Asset
	for _, rule := range v.Spec.Rules() {
		for i := 0; i < rule.Min; i++ {
			assets = append(assets, monomedia.Asset{Type: rule.Type, Role: rule.Role, URL: fmt.Sprintf("https://%s/%s/%s/%d", testMonoHost, rule.Type, rule.Role, i)})
		}
	}
	return assets
}
func (v *variantVendor) Do(r *http.Request, proxy string, account int64, _ int) (*http.Response, error) {
	t, s := v.t, v.Spec
	require.EqualValues(t, 702, account)
	require.Empty(t, proxy)
	require.True(t, service.HTTPUpstreamPublicHostsOnly(r.Context()))
	require.True(t, service.HTTPUpstreamRedirectsDisabled(r.Context()))
	require.Empty(t, r.Header.Get("Cookie"))
	require.Empty(t, r.Header.Get("Idempotency-Key"))
	reply := func(code int, mime string, b []byte) (*http.Response, error) {
		return &http.Response{StatusCode: code, Header: http.Header{"Content-Type": {mime}}, Body: io.NopCloser(bytes.NewReader(b)), ContentLength: int64(len(b))}, nil
	}
	if r.URL.Host == testMonoHost {
		require.Equal(t, "GET", r.Method)
		require.Empty(t, r.Header.Get("Authorization"))
		if strings.HasPrefix(r.URL.Path, "/image/") {
			v.assets++
			return reply(200, "image/png", v.fixture("png", 128, 128, 0))
		}
		if strings.HasPrefix(r.URL.Path, "/video/") {
			v.assets++
			if v.mode == "bad_ref" {
				return reply(200, "video/mp4", v.fixture("mp4", 160, 120, 3))
			}
			return reply(200, "video/mp4", v.fixture("mp4", 160, 120, 2))
		}
		if strings.HasPrefix(r.URL.Path, "/audio/") {
			v.assets++
			return reply(200, "audio/wav", v.fixture("wav", 0, 0, 2))
		}
		v.downloads++
		if v.mode == "timeout" {
			return nil, context.DeadlineExceeded
		}
		w, h, n := s.Width, s.Height, s.Seconds
		if v.mode == "size" {
			w += 16
		}
		if v.mode == "length" {
			n++
		}
		if s.Seconds > 0 {
			v.delivered = v.fixture("mp4", w, h, n)
			if v.mode == "changed" && v.downloads > 1 {
				return reply(200, "video/mp4", v.fixture("mp4", 160, 120, 2))
			}
			return reply(200, "video/mp4", v.delivered)
		}
		v.delivered = v.fixture(s.Formats[0], w, h, 0)
		return reply(200, "image/"+s.Formats[0], v.delivered)
	}
	if v.protocol != "" {
		require.Equal(t, "edge.example.org", r.URL.Host)
	} else {
		require.Equal(t, "ops.monoai.cc", r.URL.Host)
	}
	require.Equal(t, "Bearer mock-upstream", r.Header.Get("Authorization"))
	path := "/v1/videos"
	if s.Seconds == 0 {
		path = "/v1/images/generations"
	}
	if r.Method == "POST" {
		v.posts++
		require.Nil(t, r.GetBody)
		require.Equal(t, path, r.URL.Path)
		b, e := io.ReadAll(r.Body)
		require.NoError(t, e)
		want := map[string]any{"model": s.Model, "prompt": "cloud"}
		if s.Seconds == 0 {
			want["async"] = false
			want["n"] = 1
			want["size"] = s.Size()
			if s.Quality != "default" {
				want["quality"] = s.Quality
			}
			if s.Selection().Ratio != "" {
				want["aspect_ratio"] = s.Ratio
			}
		} else {
			want["duration"] = s.Seconds
			want["resolution"] = s.Quality
			if s.ReferenceSeconds > 0 {
				want["reference_video_seconds"] = s.ReferenceSeconds
			}
			want["aspect_ratio"] = s.Ratio
		}
		for _, a := range v.inputs() {
			if a.Role == "reference" {
				want[a.Type+"_urls"] = []string{a.URL}
			} else {
				want[a.Role+"_url"] = a.URL
			}
		}
		expected, e := json.Marshal(want)
		require.NoError(t, e)
		require.JSONEq(t, string(expected), string(b))
		if v.mode == "post_timeout" {
			return nil, context.DeadlineExceeded
		}
		if v.mode == "missing_final" {
			return reply(202, "application/json", fmt.Appendf(nil, `{"id":%q,"status":"queued","usage":{"currency":"CNY","cost_rmb":%.2f}}`, v.id, float64(s.Fen)/100))
		}
		if s.Seconds > 0 || v.mode == "async" {
			return reply(202, "application/json", fmt.Appendf(nil, `{"id":%q,"status":"queued"}`, v.id))
		}
	} else {
		require.Equal(t, "GET", r.Method)
		require.Equal(t, path+"/"+v.id, r.URL.Path)
		v.polls++
	}
	state := "succeeded"
	if v.mode == "failed" {
		state = "failed"
	}
	cost := float64(s.Fen) / 100
	if v.mode == "price" {
		cost += .01
	}
	wire := map[string]any{"id": v.id, "model": s.Model, "status": state, "expires_at": time.Now().Unix() + 3600, "usage": map[string]any{"currency": "CNY", "cost_rmb": cost}}
	if s.Seconds > 0 {
		wire["video_url"] = "https://" + testMonoHost + "/result.mp4"
	} else {
		if v.mode == "missing_final" {
			delete(wire, "usage")
		}
		item := map[string]any{"url": "https://" + testMonoHost + "/result"}
		if v.mode == "inline" {
			v.delivered = v.fixture(s.Formats[0], s.Width, s.Height, 0)
			item = map[string]any{"b64_json": base64.StdEncoding.EncodeToString(v.delivered)}
		}
		wire["data"] = []any{item}
	}
	data, e := json.Marshal(wire)
	require.NoError(t, e)
	return reply(200, "application/json", data)
}

func runtimeBalance(t *testing.T, db *sql.DB) float64 {
	var b, f float64
	require.NoError(t, db.QueryRow("SELECT balance,frozen_balance FROM users WHERE id=700").Scan(&b, &f))
	require.Zero(t, f)
	return b
}

func checkRuntimeVideos(t *testing.T, db *sql.DB) {
	_, e := db.Exec("UPDATE users SET balance=100000 WHERE id=700")
	require.NoError(t, e)
	cache := map[string][]byte{}
	for _, c := range variantCases(t) {
		s := c.Spec
		if s.Seconds == 0 {
			continue
		}
		modes := []string{"ok"}
		if s.Videos > 0 {
			modes = append(modes, "bad_ref")
		}
		if slicesRuntime(s.Model) && s.Images+s.Videos == 0 {
			modes = append(modes, "off", "failed", "size", "timeout", "length", "price", "changed")
		}
		for _, mode := range modes {
			t.Run(s.Model+"-"+s.ID+"-"+mode, func(t *testing.T) {
				v := &variantVendor{t: t, variantCase: c, cache: cache, mode: mode, id: "mock-" + uuid.NewString()}
				r, w, _ := newVideoFlow(t, db, &mockVideoVendor{custom: v, muse: true, mono: true})
				before := runtimeBalance(t, db)
				keyList := videoHTTP(r, museKey, "GET", "/models", "", "")
				require.Equal(t, 200, keyList.Code)
				list := museRead(t, r, "self", "models", 200)
				if c.Reject || mode == "off" {
					denied, err := json.Marshal(map[string]any{"model": s.Model, "prompt": "cloud", "duration": strconv.Itoa(s.Seconds), "resolution": s.Quality, "ratio": s.Ratio, "variant_id": s.ID, "assets": v.inputs()})
					require.NoError(t, err)
					require.GreaterOrEqual(t, musePost(r, uuid.NewString(), string(denied), "100").Code, 400)
					require.Zero(t, v.posts)
					require.Equal(t, before, runtimeBalance(t, db))
					require.NotContains(t, list, s.ID)
					require.NotContains(t, keyList.Body.String(), s.ID)
					t.Logf("DENY %s %s", s.Model, mode)
					return
				}
				require.Contains(t, list, s.ID)
				require.Contains(t, keyList.Body.String(), s.ID)
				require.NotContains(t, keyList.Body.String(), "purchase_fen")
				price := 100
				if c.Unit == "second" {
					price *= s.Seconds
				}
				if s.Model == "muse-video-2.0" {
					price = 3
				}
				body, e := json.Marshal(map[string]any{"model": s.Model, "prompt": "cloud", "variant_id": s.ID, "duration": strconv.Itoa(s.Seconds), "ratio": s.Ratio, "resolution": s.Quality, "assets": v.inputs()})
				require.NoError(t, e)
				token := uuid.NewString()
				require.Equal(t, 412, musePost(r, token, string(body), "0.01").Code)
				require.Zero(t, v.posts)
				if mode == "bad_ref" {
					require.Equal(t, 400, musePost(r, token, string(body), strconv.Itoa(price)).Code)
					require.Zero(t, v.posts)
					require.Equal(t, before, runtimeBalance(t, db))
					t.Logf("REJECT_REFERENCE %s length mismatch post=0 charge=0", s.Model)
					return
				}
				post := func() service.VideoReceipt {
					response := musePost(r, token, string(body), strconv.Itoa(price))
					require.Equal(t, 202, response.Code, response.Body.String())
					var j service.VideoReceipt
					require.NoError(t, json.Unmarshal(response.Body.Bytes(), &j))
					return j
				}
				j := post()
				require.Equal(t, "queued", string(j.Status))
				require.Equal(t, j.ID, post().ID)
				monoPoll(t, db, w)
				done := post()
				require.Equal(t, j.ID, done.ID)
				require.Equal(t, 1, v.posts)
				require.Equal(t, 1, v.polls)
				require.Equal(t, len(v.inputs()), v.assets)
				var matched int
				require.NoError(t, db.QueryRow("SELECT count(*) FROM usage_logs JOIN usage_billing_dedup USING(request_id) WHERE request_id=$1 AND actual_cost=$2 AND account_stats_cost=$3 AND video_resolution=$4 AND video_duration_seconds=$5", j.ID, price, float64(s.Fen)/100, s.Quality, s.Seconds).Scan(&matched))
				var receipt bool
				require.NoError(t, db.QueryRow("SELECT upstream_id=$2 AND mono_variant=$3 AND reference_seconds=$4 AND vendor_spend_cny IS NOT NULL FROM async_video_jobs WHERE id=$1", j.ID, v.id, s.ID, s.ReferenceSeconds).Scan(&receipt))
				require.True(t, receipt)
				if mode != "ok" && mode != "changed" {
					require.Equal(t, "failed", string(done.Status))
					require.Zero(t, matched)
					require.Equal(t, before, runtimeBalance(t, db))
					require.Empty(t, done.URL)
					t.Logf("ZERO %s %s post=1 poll=1 charge=0", s.Model, mode)
					return
				}
				require.Equal(t, "completed", string(done.Status))
				require.Equal(t, 1, matched)
				require.Equal(t, before-float64(price), runtimeBalance(t, db))
				require.Equal(t, "/v1/videos/"+j.ID+"/content", done.URL)
				file := videoHTTP(r, museKey, "GET", "/"+j.ID+"/content", "", "")
				if mode == "changed" {
					require.Equal(t, 502, file.Code)
					return
				}
				require.Equal(t, 200, file.Code)
				require.Equal(t, sha256.Sum256(v.delivered), sha256.Sum256(file.Body.Bytes()))
				require.Equal(t, 2, v.downloads)
				path := "tasks/" + j.ID + "/content"
				require.Contains(t, museRead(t, r, "self", "tasks?task_id="+j.ID, 200), path)
				require.Equal(t, sha256.Sum256(v.delivered), sha256.Sum256([]byte(museRead(t, r, "self", path, 200))))
				museRead(t, r, "other", path, 404)
				require.Equal(t, 3, v.downloads)
				require.Equal(t, 404, videoHTTP(r, "sk-mock-other", "GET", "/"+j.ID+"/content", "", "").Code)
				t.Logf("DELIVER %s %s %s %dx%d %ds %s refs=%d ref_s=%d post=1 poll=1 reads=3 fen=%d bill=1 sha=%x", s.ID, s.Model, s.Quality, s.Width, s.Height, s.Seconds, c.Unit, v.assets, s.ReferenceSeconds, s.Fen, sha256.Sum256(v.delivered))
			})
		}
	}
}
func slicesRuntime(model string) bool {
	switch model {
	case "sd-2.0", "sd-2.0-pro", "hw", "muse-2":
		return true
	}
	return false
}

type runtimeUser struct {
	service.UserRepository
	db *sql.DB
}

func (u *runtimeUser) GetByID(ctx context.Context, id int64) (*service.User, error) {
	user := &service.User{ID: id, Status: service.StatusActive}
	err := u.db.QueryRowContext(ctx, "SELECT balance FROM users WHERE id=$1", id).Scan(&user.Balance)
	return user, err
}

type runtimeAccounts struct{ *receiptAccounts }

func (a *runtimeAccounts) ListByGroup(context.Context, int64) ([]service.Account, error) {
	return a.rows, nil
}

func imageRouter(t *testing.T, db *sql.DB, v *variantVendor) *gin.Engine {
	cfg := &config.Config{RunMode: config.RunModeStandard}
	cfg.Default.RateMultiplier = 1
	cfg.Gateway.MaxBodySize = 1 << 20
	settings := &videoFlowSettings{multiplier: "1"}
	price := .20
	group := &service.Group{Name: "Studio Image", RateMultiplier: 1, ID: 701, Platform: service.PlatformOpenAI, Status: service.StatusActive, Hydrated: true, SubscriptionType: service.SubscriptionTypeStandard, AllowImageGeneration: true, ImageCountBilling: true, ImageRateIndependent: true, ImageRateMultiplier: 1, ImagePrice1K: &price, ImagePrice2K: &price, ImagePrice4K: &price, ModelAllowlist: service.GroupModelAllowlist{Enabled: true}}
	a := service.Account{ID: 702, Name: "mock", GroupIDs: []int64{701}, Status: service.StatusActive, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Schedulable: true, Credentials: map[string]any{"api_key": "mock-upstream", "base_url": "https://ops.monoai.cc/v1"}}
	v.configure(group, &a)
	accounts := &runtimeAccounts{&receiptAccounts{rows: []service.Account{a}}}
	users := &runtimeUser{db: db}
	billing := service.NewBillingCacheService(nil, users, nil, nil, nil, nil, cfg, nil)
	t.Cleanup(billing.Stop)
	keys := &videoRouteAPIKeyRepo{keys: map[string]*service.APIKey{museKey: {ID: 703, Key: museKey, UserID: 700, Status: service.StatusActive, GroupID: &group.ID, Group: group, User: &service.User{ID: 700, Role: service.RoleUser, Status: service.StatusActive, Balance: 6, Concurrency: 0}}}}
	rates := &videoRouteRateRepo{}
	auth := service.NewAPIKeyService(keys, users, &videoRouteGroupRepo{groups: map[int64]*service.Group{701: group}}, nil, rates, nil, cfg)
	gw := service.NewOpenAIGatewayService(accounts, repository.NewUsageLogRepository(nil, db), repository.NewUsageBillingRepository(nil, db), nil, nil, rates, nil, cfg, nil, nil, service.NewBillingService(cfg, nil), nil, billing, v, service.NewDeferredService(accounts, nil, time.Minute), nil, nil, nil, nil, nil, service.NewSettingService(settings, cfg), nil)
	gw.ConfigureVideoJobs(repository.NewVideoJobs(db), nil, nil)
	t.Cleanup(gw.CloseOpenAIWSPool)
	h := &handler.Handlers{Gateway: &handler.GatewayHandler{}, OpenAIGateway: handler.NewOpenAIGatewayHandler(gw, service.NewConcurrencyService(nil), billing, auth, nil, nil, nil, nil, cfg), AsyncImage: handler.NewAsyncImageHandler(nil, nil)}
	router := gin.New()
	RegisterGatewayRoutes(router, h, middleware.NewAPIKeyAuthMiddleware(auth, nil, cfg), nil, nil, nil, nil, nil, cfg)
	return router
}

func checkRuntimeImages(t *testing.T, db *sql.DB) {
	cache := map[string][]byte{}
	for _, c := range variantCases(t) {
		s := c.Spec
		if s.Seconds != 0 {
			continue
		}
		modes := []string{"ok"}
		if (s.Model == "m-img-2-fast" || s.Model == "muse-image") && s.Images == 0 {
			modes = append(modes, "off", "failed", "timeout", "size", "async", "inline", "post_timeout", "price", "missing_final")
		}
		for _, mode := range modes {
			t.Run(s.Model+"-"+s.ID+"-"+mode, func(t *testing.T) {
				v := &variantVendor{t: t, variantCase: c, cache: cache, mode: mode, id: "img_" + uuid.NewString()}
				router := imageRouter(t, db, v)
				token := uuid.NewString()
				before := runtimeBalance(t, db)
				input := map[string]any{"model": s.Model, "variant_id": s.ID, "prompt": "cloud", "size": s.Size(), "aspect_ratio": s.Ratio, "quality": s.Quality, "n": 1, "response_format": "b64_json"}
				if s.Images > 0 {
					input["assets"] = v.inputs()
				}
				body, e := json.Marshal(input)
				require.NoError(t, e)
				call := func(method, path, price string) *httptest.ResponseRecorder {
					w := httptest.NewRecorder()
					req := httptest.NewRequest(method, "/v1/images/"+path, bytes.NewReader(body))
					req.Header.Set("Content-Type", "application/json")
					req.Header.Set("Authorization", "Bearer "+museKey)
					req.Header.Set("X-Image-Request-Id", token)
					req.Header.Set("X-Image-Expected-Cost", price)
					router.ServeHTTP(w, req)
					return w
				}
				list := call("GET", "models", "0.20")
				require.Equal(t, 200, list.Code)
				if c.Reject || mode == "off" {
					require.NotContains(t, list.Body.String(), s.ID)
					require.GreaterOrEqual(t, call("POST", "generations", "0.20").Code, 400)
					require.Zero(t, v.posts)
					require.Equal(t, before, runtimeBalance(t, db))
					t.Logf("DENY %s %s", s.Model, mode)
					return
				}
				require.Contains(t, list.Body.String(), s.ID)
				require.NotContains(t, list.Body.String(), "purchase_fen")
				require.Equal(t, 412, call("POST", "generations", "0.21").Code)
				require.Zero(t, v.posts)
				first := call("POST", "generations", "0.20")
				again := call("POST", "generations", "0.20")
				require.Equal(t, 409, again.Code, again.Body.String())
				require.Equal(t, 1, v.posts)
				var charges int
				var state string
				var spend sql.NullFloat64
				var id sql.NullString
				require.NoError(t, db.QueryRow("SELECT p.state,p.purchase_cny,p.upstream_id,(SELECT count(*) FROM usage_logs u JOIN usage_billing_dedup d USING(request_id) WHERE u.request_id=p.request_id AND u.actual_cost=.20 AND u.image_count=1 AND u.model=p.model) FROM image_purchase_receipts p WHERE token_hash=$1", service.HashIdempotencyKey(token)).Scan(&state, &spend, &id, &charges))
				if mode != "post_timeout" {
					require.Equal(t, v.id, id.String)
					require.True(t, spend.Valid)
				}
				if mode != "ok" && mode != "async" && mode != "inline" {
					require.Equal(t, 409, first.Code)
					require.Zero(t, charges)
					require.Equal(t, before, runtimeBalance(t, db))
					t.Logf("ZERO %s %s post=1 state=%s charge=0", s.Model, mode, state)
					return
				}
				require.Equal(t, 200, first.Code)
				var reply struct {
					Data []struct {
						B string `json:"b64_json"`
					}
				}
				require.NoError(t, json.Unmarshal(first.Body.Bytes(), &reply))
				require.Len(t, reply.Data, 1)
				raw, err := base64.StdEncoding.DecodeString(reply.Data[0].B)
				require.NoError(t, err)
				require.Equal(t, sha256.Sum256(v.delivered), sha256.Sum256(raw))
				require.Equal(t, 1, charges)
				require.Equal(t, 2*len(v.inputs()), v.assets)
				require.InDelta(t, before-.2, runtimeBalance(t, db), 1e-8)
				require.Equal(t, "validated", state)
				require.Equal(t, float64(s.Fen)/100, spend.Float64)
				if mode == "async" {
					require.Equal(t, 1, v.polls)
				}
				t.Logf("DELIVER %s %s %s %s %s %s refs=%d post=1 poll=%d reads=%d fen=%d bill=1 sha=%x", s.ID, s.Model, s.Quality, s.Size(), s.Formats[0], mode, len(v.inputs()), v.polls, v.downloads, s.Fen, sha256.Sum256(raw))
			})
		}
	}
}
