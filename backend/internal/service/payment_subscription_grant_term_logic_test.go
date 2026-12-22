//go:build unit

package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestPaymentSubscriptionGrantTermActualIntervals(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	before := UserSubscription{ID: 1, UserID: 2, GroupID: 3, StartsAt: now.AddDate(0, 0, -30), ExpiresAt: now, Status: SubscriptionStatusActive}
	after := before
	after.ExpiresAt = now.AddDate(0, 0, 5)
	tests := []struct {
		name          string
		before, after *UserSubscription
		recovered     bool
		status        string
		start, end    time.Time
	}{
		{"new", nil, &after, false, "recorded", after.StartsAt, after.ExpiresAt},
		{"active renewal tail", &before, &after, false, "recorded", before.ExpiresAt, after.ExpiresAt},
		{"recovered note never reconstructs", &before, &after, true, "unknown_recovered_note", time.Time{}, time.Time{}},
		{"missing assignment", &before, nil, false, "unknown_invalid_term", time.Time{}, time.Time{}},
	}
	expiredAfter := after
	expiredAfter.StartsAt = now.Add(time.Hour)
	tests = append(tests, struct {
		name          string
		before, after *UserSubscription
		recovered     bool
		status        string
		start, end    time.Time
	}{"expired restart", &before, &expiredAfter, false, "recorded", expiredAfter.StartsAt, expiredAfter.ExpiresAt})
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := snapshotPaymentSubscriptionGrantTerm(tt.before, tt.after, tt.recovered)
			require.Equal(t, tt.status, got.Status)
			if tt.status == "recorded" {
				require.NotNil(t, got.GrantStartsAt)
				require.NotNil(t, got.GrantExpiresAt)
				require.True(t, tt.start.Equal(*got.GrantStartsAt))
				require.True(t, tt.end.Equal(*got.GrantExpiresAt))
			} else {
				require.Nil(t, got.GrantStartsAt)
				require.Nil(t, got.GrantExpiresAt)
			}
		})
	}
}

func TestPaymentSubscriptionGrantTermCapsDoNotInventDaysOrRevenue(t *testing.T) {
	before := UserSubscription{ID: 1, UserID: 2, GroupID: 3, StartsAt: MaxExpiresAt.AddDate(0, 0, -30), ExpiresAt: MaxExpiresAt.Add(-time.Hour)}
	after := before
	after.ExpiresAt = MaxExpiresAt
	got := snapshotPaymentSubscriptionGrantTerm(&before, &after, false)
	require.Equal(t, "recorded", got.Status)
	require.Equal(t, time.Hour, got.GrantExpiresAt.Sub(*got.GrantStartsAt))
	before = after
	got = snapshotPaymentSubscriptionGrantTerm(&before, &after, false)
	require.Equal(t, "no_extension", got.Status)
	require.Nil(t, got.GrantStartsAt)
	require.Nil(t, got.GrantExpiresAt)
	// A mismatched subscription cannot be used as the order's grant proof.
	after.ID++
	got = snapshotPaymentSubscriptionGrantTerm(&before, &after, false)
	require.Equal(t, "unknown_invalid_term", got.Status)
	require.Nil(t, got.GrantStartsAt)
}
