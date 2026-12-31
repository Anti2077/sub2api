package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSafetyRefusalPolicy_LegacyConfigCannotEnableBanCounting(t *testing.T) {
	for _, raw := range []string{"", `{}`, `{"cyber_policy_exclude_from_ban_count":false}`, `{"cyber_policy_exclude_from_ban_count":true}`} {
		t.Run(raw, func(t *testing.T) {
			cfg, err := parseContentModerationConfig(raw)
			require.NoError(t, err)
			require.True(t, cfg.CyberPolicyExcludeFromBanCount)
		})
	}
}

func TestSafetyRefusalPolicy_OrdinaryModerationStillBansAndExcludesLegacyRefusals(t *testing.T) {
	uid := int64(42)
	repo := &banCountArgsTestRepo{}
	for _, action := range []string{ContentModerationActionCyberPolicy, ContentModerationActionClaudeSafeguard, ContentModerationActionOpenAISafety} {
		require.NoError(t, repo.CreateLog(context.Background(), &ContentModerationLog{
			UserID: &uid, Action: action, Flagged: true, Mode: "post_upstream", CreatedAt: time.Now(),
		}))
	}
	userRepo := &contentModerationTestUserRepo{user: &User{ID: uid, Role: RoleUser, Status: StatusActive}}
	svc := NewContentModerationService(nil, repo, nil, nil, userRepo, nil, nil, nil)
	cfg, err := parseContentModerationConfig(`{"cyber_policy_exclude_from_ban_count":false,"auto_ban_enabled":true,"ban_threshold":2,"violation_window_hours":24}`)
	require.NoError(t, err)
	first := &ContentModerationLog{UserID: &uid, Flagged: true, Mode: ContentModerationModePreBlock, Action: "block", CreatedAt: time.Now()}
	require.False(t, svc.applyFlaggedAccountSideEffects(context.Background(), cfg, first))
	require.Equal(t, 1, first.ViolationCount, "historical upstream safety refusals must be excluded")
	require.Equal(t, StatusActive, userRepo.user.Status)
	require.NoError(t, repo.CreateLog(context.Background(), first))
	second := &ContentModerationLog{UserID: &uid, Flagged: true, Mode: ContentModerationModePreBlock, Action: "block", CreatedAt: time.Now()}
	require.True(t, svc.applyFlaggedAccountSideEffects(context.Background(), cfg, second))
	require.Equal(t, 2, second.ViolationCount)
	require.Equal(t, StatusDisabled, userRepo.user.Status, "ordinary moderation must retain its threshold behavior")
	require.Equal(t, []bool{true, true}, repo.snapshotCountCalls())
}
