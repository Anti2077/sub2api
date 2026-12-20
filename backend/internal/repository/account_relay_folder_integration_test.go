//go:build integration

package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestRelayCreateAndCopyMatchCompleteProductionFolderIntegration(t *testing.T) {
	ctx := context.Background()
	accounts := newAccountRepositoryWithSQL(integrationEntClient, integrationDB, nil)
	// Exercise the real service -> shared builder -> repository, without enabling
	// network probes, group binding or any other external service in this fixture.
	admin := service.NewAdminService(
		&config.Config{}, nil, nil, accounts, nil, nil, nil, nil, nil, nil, nil, nil, nil,
		integrationEntClient, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
	)
	off := false
	cleanupAccount := func(id int64) {
		t.Cleanup(func() {
			_, _ = integrationDB.ExecContext(ctx, `DELETE FROM scheduler_outbox WHERE account_id=$1`, id)
			_, _ = integrationDB.ExecContext(ctx, `DELETE FROM account_groups WHERE account_id=$1`, id)
			_, _ = integrationDB.ExecContext(ctx, `DELETE FROM accounts WHERE id=$1`, id)
		})
	}
	assertStoredMatches := func(a *service.Account, parent, supplier bool) {
		t.Helper()
		// These are the FULL production parent and biubiu rules, not simplified
		// single-provider predicates. Evaluate the persisted service output itself.
		for _, tc := range []struct {
			rules string
			want  bool
		}{
			{`{"tags":["中转"],"tag_match":"all"}`, parent},
			{`{"tags":["中转","上游:biubiu"],"tag_match":"all"}`, supplier},
		} {
			var legacy, current bool
			err := integrationDB.QueryRowContext(ctx, `SELECT
    account_matches_smart_folder(platform,type,status,name,extra,schedulable,expires_at,$2::jsonb),
    account_matches_smart_folder(platform,type,status,name,extra,schedulable,expires_at,auto_pause_on_expired,rate_limit_reset_at,overload_until,temp_unschedulable_until,$2::jsonb)
    FROM accounts WHERE id=$1`, a.ID, tc.rules).Scan(&legacy, &current)
			require.NoError(t, err)
			require.Equal(t, tc.want, legacy, tc.rules)
			require.Equal(t, tc.want, current, tc.rules)
		}
		stored, err := accounts.GetByID(ctx, a.ID)
		require.NoError(t, err)
		require.False(t, stored.IsPoolMode())
		require.False(t, stored.IsCustomErrorCodesEnabled())
		require.Equal(t, false, stored.Extra[service.UpstreamBillingProbeEnabledExtraKey])
		require.Equal(t, false, stored.Extra[service.UpstreamBillingRateSyncEnabledExtraKey])
	}
	for _, tc := range []struct {
		name, rawExtra, platform, typ, endpoint, template string
		parent, supplier                                  bool
	}{
		{"empty extra", `{}`, "openai", "apikey", "https://relay.example", "", true, false},
		{"new provider without old labels", `{"account_tags":["上游:biubiu","用途:生图"]}`, "openai", "apikey", "https://relay.example", "auto", true, true},
		{"legacy JSON import", `{"account_tags":["供应商：biubiu","用途：生图","keep"]}`, "openai", "apikey", "https://relay.example", "", true, true},
		{"direct", `{"account_tags":["上游:biubiu"]}`, "openai", "apikey", "https://relay.example", "direct", false, false},
		{"legacy direct template", `{"account_tags":["上游:biubiu"],"account_connection_template":"direct"}`, "openai", "apikey", "https://relay.example", "", false, false},
		{"official", `{"account_tags":["上游:biubiu"]}`, "openai", "apikey", "https://api.openai.com", "", false, false},
		{"oauth", `{"account_tags":["上游:biubiu"]}`, "gemini", "oauth", "https://relay.example", "", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var extra map[string]any
			require.NoError(t, json.Unmarshal([]byte(tc.rawExtra), &extra))
			a, err := admin.CreateAccount(ctx, &service.CreateAccountInput{
				Name:     fmt.Sprintf("relay-folder-%s-%d", tc.name, time.Now().UnixNano()),
				Platform: tc.platform, Type: tc.typ, Extra: extra, AccountTemplate: tc.template,
				Credentials:  map[string]any{"base_url": tc.endpoint, "api_key": "fixture", "pool_mode": false, "custom_error_codes_enabled": false},
				ProbeEnabled: &off, RateSyncEnabled: &off, SkipDefaultGroupBind: true, Concurrency: 1,
			})
			require.NoError(t, err)
			cleanupAccount(a.ID)
			assertStoredMatches(a, tc.parent, tc.supplier)
			if tc.name == "legacy JSON import" {
				require.Contains(t, a.Extra[service.AccountTagsExtraKey], "供应商：biubiu")
				require.Contains(t, a.Extra[service.AccountTagsExtraKey], "用途：生图")
				require.Contains(t, a.Extra[service.AccountTagsExtraKey], "keep")
			}
		})
	}
	t.Run("copy adds identity without changing source", func(t *testing.T) {
		source := &service.Account{Name: fmt.Sprintf("relay-source-%d", time.Now().UnixNano()), Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Status: service.StatusActive, Schedulable: false, Concurrency: 1,
			Credentials: map[string]any{"base_url": "https://relay.example", "api_key": "fixture", "pool_mode": false, "custom_error_codes_enabled": false},
			Extra:       map[string]any{service.AccountTagsExtraKey: []string{"供应商：biubiu"}, service.UpstreamBillingProbeEnabledExtraKey: false, service.UpstreamBillingRateSyncEnabledExtraKey: false}}
		require.NoError(t, accounts.Create(ctx, source))
		cleanupAccount(source.ID)
		copied, err := admin.DuplicateAccount(ctx, source.ID, "admin:fixture", "")
		require.NoError(t, err)
		cleanupAccount(copied.ID)
		require.False(t, copied.Schedulable)
		assertStoredMatches(copied, true, true)
		assertStoredMatches(source, false, false)
	})
	t.Run("32 tag boundary persists no partial account on rejection", func(t *testing.T) {
		for _, count := range []int{31, 32} {
			tags := make([]string, count)
			for i := range tags {
				tags[i] = fmt.Sprint("keep-", i)
			}
			name := fmt.Sprintf("relay-limit-%d-%d", count, time.Now().UnixNano())
			a, err := admin.CreateAccount(ctx, &service.CreateAccountInput{Name: name, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Concurrency: 1, SkipDefaultGroupBind: true,
				Credentials: map[string]any{"base_url": "https://relay.example", "api_key": "fixture"}, Extra: map[string]any{service.AccountTagsExtraKey: tags}})
			if count == 31 {
				require.NoError(t, err)
				cleanupAccount(a.ID)
				require.Len(t, a.Extra[service.AccountTagsExtraKey], 32)
				for _, tag := range tags {
					require.Contains(t, a.Extra[service.AccountTagsExtraKey], tag)
				}
			} else {
				require.Error(t, err)
				var rows int
				require.NoError(t, integrationDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM accounts WHERE name=$1`, name).Scan(&rows))
				require.Zero(t, rows)
			}
		}
	})
}
