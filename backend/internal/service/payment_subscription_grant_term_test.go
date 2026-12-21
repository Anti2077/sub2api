//go:build unit

package service

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/ent/paymentauditlog"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/stretchr/testify/require"
)

// A later renewal changes the mutable subscription row. Each paid order must
// retain the actual interval it granted, including expiry caps and replay.
func TestPaymentSubscriptionGrantTermSurvivesLaterRenewal(t *testing.T) {
	ctx := context.Background()
	client := newPaymentConfigServiceTestClient(t)
	ensurePaymentAuditOrderActionUniqueIndex(t, ctx, client)
	order := createPaymentFulfillmentSubscriptionOrder(t, ctx, client, OrderStatusPaid, time.Now())
	initialExpiry := time.Now().UTC().AddDate(0, 0, 10).Truncate(time.Second)
	initial := UserSubscription{ID: 99, UserID: order.UserID, GroupID: *order.SubscriptionGroupID,
		StartsAt: initialExpiry.AddDate(0, 0, -30), ExpiresAt: initialExpiry, Status: SubscriptionStatusActive}
	stale := initial
	stale.ExpiresAt = initialExpiry.AddDate(0, 0, -20)
	repo := &lockingRenewalRepo{stale: stale, current: initial}
	groups := &subscriptionGroupRepoStub{group: &Group{ID: 7, Status: payment.EntityStatusActive, SubscriptionType: SubscriptionTypeSubscription}}
	svc := &PaymentService{entClient: client, groupRepo: groups, subscriptionSvc: NewSubscriptionService(groups, repo, nil, nil, nil)}
	require.NoError(t, svc.ensurePaymentSubscriptionAssigned(ctx, order, 7, 30))
	audit, err := client.PaymentAuditLog.Query().Where(paymentauditlog.OrderIDEQ(strconv.FormatInt(order.ID, 10)), paymentauditlog.ActionEQ("SUBSCRIPTION_ASSIGNED")).Only(ctx)
	require.NoError(t, err)
	var detail map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(audit.Detail), &detail))
	require.Contains(t, detail, "grantTerm", "an order/group/day audit cannot recover the actual granted interval after another renewal")
	var term struct {
		Status    string    `json:"status"`
		StartsAt  time.Time `json:"grantStartsAt"`
		ExpiresAt time.Time `json:"grantExpiresAt"`
	}
	require.NoError(t, json.Unmarshal(detail["grantTerm"], &term))
	require.Equal(t, "recorded", term.Status)
	require.True(t, term.StartsAt.Equal(initialExpiry))
	require.True(t, term.ExpiresAt.Equal(initialExpiry.AddDate(0, 0, 30)))
	// A distinct later grant mutates the row, while replay retains original proof.
	_, _, err = svc.subscriptionSvc.AssignOrExtendSubscription(ctx, &AssignSubscriptionInput{UserID: order.UserID, GroupID: 7, ValidityDays: 5})
	require.NoError(t, err)
	require.NoError(t, svc.ensurePaymentSubscriptionAssigned(ctx, order, 7, 30))
	reloaded, err := client.PaymentAuditLog.Get(ctx, audit.ID)
	require.NoError(t, err)
	require.Equal(t, audit.Detail, reloaded.Detail)
	current, err := repo.GetByID(ctx, initial.ID)
	require.NoError(t, err)
	require.True(t, current.ExpiresAt.Equal(initialExpiry.AddDate(0, 0, 35)))
}

type paymentGrantConcurrentCreationRepo struct {
	*lockingRenewalRepo
	lookups int
}

func (r *paymentGrantConcurrentCreationRepo) GetByUserIDAndGroupID(ctx context.Context, userID, groupID int64) (*UserSubscription, error) {
	r.lookups++
	if r.lookups == 1 {
		return nil, ErrSubscriptionNotFound
	}
	return r.lockingRenewalRepo.GetByUserIDAndGroupID(ctx, userID, groupID)
}

func TestPaymentSubscriptionGrantTermConcurrentCreationIsUnknown(t *testing.T) {
	ctx := context.Background()
	client := newPaymentConfigServiceTestClient(t)
	ensurePaymentAuditOrderActionUniqueIndex(t, ctx, client)
	order := createPaymentFulfillmentSubscriptionOrder(t, ctx, client, OrderStatusPaid, time.Now())
	initial := UserSubscription{ID: 99, UserID: order.UserID, GroupID: 7,
		StartsAt: time.Now().Add(-time.Hour), ExpiresAt: time.Now().AddDate(0, 0, 10), Status: SubscriptionStatusActive}
	repo := &paymentGrantConcurrentCreationRepo{lockingRenewalRepo: &lockingRenewalRepo{stale: initial, current: initial}}
	groups := &subscriptionGroupRepoStub{group: &Group{ID: 7, Status: payment.EntityStatusActive, SubscriptionType: SubscriptionTypeSubscription}}
	svc := &PaymentService{entClient: client, groupRepo: groups, subscriptionSvc: NewSubscriptionService(groups, repo, nil, nil, nil)}
	require.NoError(t, svc.ensurePaymentSubscriptionAssigned(ctx, order, 7, 30))
	audit, err := client.PaymentAuditLog.Query().Where(paymentauditlog.OrderIDEQ(strconv.FormatInt(order.ID, 10)), paymentauditlog.ActionEQ("SUBSCRIPTION_ASSIGNED")).Only(ctx)
	require.NoError(t, err)
	var detail struct {
		GrantTerm paymentSubscriptionGrantTerm `json:"grantTerm"`
	}
	require.NoError(t, json.Unmarshal([]byte(audit.Detail), &detail))
	require.Equal(t, "unknown_concurrent_renewal", detail.GrantTerm.Status)
	require.Nil(t, detail.GrantTerm.GrantStartsAt)
	require.Nil(t, detail.GrantTerm.GrantExpiresAt)
	current, err := repo.GetByID(ctx, initial.ID)
	require.NoError(t, err)
	require.True(t, current.ExpiresAt.Equal(initial.ExpiresAt.AddDate(0, 0, 30)), "recording unknown evidence must preserve the existing renewal behavior")
}
