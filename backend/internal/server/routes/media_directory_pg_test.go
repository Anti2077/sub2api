//go:build integration

package routes

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type directoryGroups struct{ *videoRouteGroupRepo }

func (g directoryGroups) ListActive(context.Context) ([]service.Group, error) {
	return []service.Group{*g.groups[701]}, nil
}

type directoryChannels struct{ service.ChannelRepository }

func (directoryChannels) ListAll(context.Context) ([]service.Channel, error) { return nil, nil }

type directorySubscriptions struct {
	service.UserSubscriptionRepository
}

func (directorySubscriptions) ListActiveByUserID(context.Context, int64) ([]service.UserSubscription, error) {
	return nil, nil
}

type directorySettings struct{ service.SettingRepository }

func (directorySettings) GetMultiple(context.Context, []string) (map[string]string, error) {
	return map[string]string{service.SettingKeyModelPlazaEnabled: "true", service.SettingBalanceRechargeMult: "1"}, nil
}

// Run public and scoped handlers over the same account configuration as
// submission. Neither a channel price nor a model-name heuristic is supplied.
func checkDirectory(t *testing.T, db *sql.DB, v *variantVendor, deny bool) {
	cfg := &config.Config{RunMode: config.RunModeStandard}
	g := &service.Group{ID: 701, Name: "Studio", Platform: service.PlatformOpenAI, Status: service.StatusActive, Hydrated: true, SubscriptionType: service.SubscriptionTypeStandard, AllowImageGeneration: true, VideoRateIndependent: true, VideoRateMultiplier: 1, ImageCountBilling: true, ImageRateIndependent: true, ImageRateMultiplier: 1, ModelAllowlist: service.GroupModelAllowlist{Enabled: true}}
	a := &service.Account{ID: 702, GroupIDs: []int64{701}, Status: service.StatusActive, Schedulable: true, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Credentials: map[string]any{"api_key": "mock-upstream"}}
	v.configure(g, a)
	raw, e := json.Marshal(a.Extra)
	require.NoError(t, e)
	_, e = db.Exec("UPDATE accounts SET extra=$1::jsonb WHERE id=702", string(raw))
	require.NoError(t, e)
	// Rehydrate JSON exactly as a database-backed account.
	a.Extra = nil
	require.NoError(t, json.Unmarshal(raw, &a.Extra))
	accounts := &videoFakeAccounts{account: *a}
	groups := directoryGroups{&videoRouteGroupRepo{groups: map[int64]*service.Group{701: g}}}
	rates := &videoRouteRateRepo{}
	keys := service.NewAPIKeyService(nil, &consoleVideoUsers{}, groups, directorySubscriptions{}, rates, nil, cfg)
	settings := service.NewSettingService(directorySettings{}, cfg)
	gw := service.NewOpenAIGatewayService(accounts, nil, nil, nil, nil, rates, nil, cfg, nil, nil, nil, nil, nil, v, service.NewDeferredService(accounts, nil, time.Minute), nil, nil, nil, nil, nil, settings, nil)
	gw.ConfigureVideoJobs(repository.NewVideoJobs(db), nil, nil)
	t.Cleanup(gw.CloseOpenAIWSPool)
	plaza := handler.NewModelPlazaHandler(service.ProvideModelPlazaService(directoryChannels{}, groups, nil, nil, nil, gw), keys, settings)
	api := handler.ProvideAPIKeyHandler(keys, gw)
	r := gin.New()
	r.GET("/plaza", plaza.Get)
	r.GET("/groups", func(c *gin.Context) {
		uid := int64(700)
		if c.GetHeader("Other") == "1" {
			uid = 701
		}
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: uid})
	}, api.GetAvailableGroups)
	get := func(path, other string) string {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set("Other", other)
		r.ServeHTTP(w, req)
		require.Equal(t, 200, w.Code, w.Body.String())
		for _, secret := range []string{"edge.example.org", "purchase_fen", "mock-upstream", "fixture", "mono_v1"} {
			require.NotContains(t, w.Body.String(), secret)
		}
		return w.Body.String()
	}
	public := get("/plaza", "")
	scoped := get("/groups", "")
	if deny {
		require.NotContains(t, public, v.Spec.ID)
		require.NotContains(t, scoped, v.Spec.ID)
		return
	}
	if v.Spec.Unit == "image" {
		require.Empty(t, gjson.Get(scoped, "data.0.media_type").String(), scoped)
	}
	variant := gjson.Get(public, "data.groups.0.models.0.variants.0")
	require.Equal(t, v.Spec.ID, variant.Get("id").String(), public)
	require.JSONEq(t, variant.Raw, gjson.Get(scoped, "data.0.media_models.0.variants.0").Raw)
	require.Equal(t, v.Spec.Unit, variant.Get("unit").String())
	require.Equal(t, float64(v.Spec.RetailFen)/100, variant.Get("price").Float())
	require.Equal(t, float64(v.Spec.RetailFen*max(1, v.Spec.Seconds))/100, variant.Get("total_cost").Float())
	g.IsExclusive = true
	require.NotContains(t, get("/plaza", ""), v.Spec.ID)
	require.NotContains(t, get("/groups", "1"), v.Spec.ID)
	require.Contains(t, get("/groups", ""), v.Spec.ID)
	g.AllowImageGeneration = false
	require.NotContains(t, get("/groups", ""), v.Spec.ID)
	t.Logf("VISIBILITY %s plaza=groups price=%s total=%s exclusive=hidden owner=visible permission_off=hidden", v.Spec.Model, variant.Get("price"), variant.Get("total_cost"))
}
