package service

import "time"

// paymentSubscriptionGrantTerm records entitlement facts, not recognized revenue.
// In particular, a recovered note cannot prove the original order's interval.
type paymentSubscriptionGrantTerm struct {
	Version        int                           `json:"version"`
	Status         string                        `json:"status"`
	SubscriptionID int64                         `json:"subscriptionId"`
	GrantStartsAt  *time.Time                    `json:"grantStartsAt"`
	GrantExpiresAt *time.Time                    `json:"grantExpiresAt"`
	Before         *paymentSubscriptionTermState `json:"before"`
	After          *paymentSubscriptionTermState `json:"after"`
}

type paymentSubscriptionTermState struct {
	StartsAt  time.Time `json:"startsAt"`
	ExpiresAt time.Time `json:"expiresAt"`
	Status    string    `json:"status"`
}

func snapshotPaymentSubscriptionGrantTerm(before, after *UserSubscription, recovered bool) paymentSubscriptionGrantTerm {
	result := paymentSubscriptionGrantTerm{Version: 1, Status: "unknown_invalid_term"}
	if recovered {
		result.Status = "unknown_recovered_note"
		return result
	}
	if after == nil || after.ID <= 0 || after.StartsAt.IsZero() || !after.ExpiresAt.After(after.StartsAt) {
		return result
	}
	result.SubscriptionID = after.ID
	result.After = &paymentSubscriptionTermState{after.StartsAt, after.ExpiresAt, after.Status}
	start := after.StartsAt
	if before != nil {
		result.Before = &paymentSubscriptionTermState{before.StartsAt, before.ExpiresAt, before.Status}
		if before.ID != after.ID || before.UserID != after.UserID || before.GroupID != after.GroupID || before.ExpiresAt.IsZero() {
			return result
		}
		switch {
		case after.StartsAt.Equal(before.StartsAt):
			// An active renewal grants only the tail beyond the locked old expiry.
			start = before.ExpiresAt
		case !after.StartsAt.Before(before.ExpiresAt):
			// Expired renewal starts a new term; its actual start is returned by the assignment.
			start = after.StartsAt
		default:
			return result
		}
	}
	if after.ExpiresAt.Equal(start) {
		result.Status = "no_extension"
		return result
	}
	if after.ExpiresAt.Before(start) {
		return result
	}
	end := after.ExpiresAt
	result.Status, result.GrantStartsAt, result.GrantExpiresAt = "recorded", &start, &end
	return result
}
