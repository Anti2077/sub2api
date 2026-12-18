package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log"
	"strconv"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"
	"golang.org/x/sync/singleflight"
)

const (
	sub2apiBalanceRefreshInterval = 5 * time.Minute
	sub2apiBalanceSnapshotKey     = "sub2api_balance_snapshot"
)

// A persisted snapshot survives restarts. The fingerprint prevents displaying
// another upstream's balance after credentials, routing or proxy settings change.
type sub2apiBalanceSnapshot struct {
	Fingerprint string `json:"fingerprint"`
	PoolBalance
	UpdatedAt   *time.Time `json:"updated_at,omitempty"`
	AttemptedAt time.Time  `json:"attempted_at"`
	Failed      bool       `json:"failed"`
}

type sub2apiBalanceCache struct {
	repo      AccountRepository
	fetcher   Sub2APIBalanceFetcher
	flight    singleflight.Group
	startOnce sync.Once
	stopOnce  sync.Once
	cancel    context.CancelFunc
	wg        sync.WaitGroup
}

func poolBalanceFingerprint(account *Account) string {
	proxy := ""
	if account.Proxy != nil {
		proxy = account.Proxy.URL()
	}
	payload, _ := json.Marshal(struct {
		Credentials map[string]any
		Proxy       string
		ProxyID     *int64
	}{account.Credentials, proxy, account.ProxyID})
	return fmt.Sprintf("%x", sha256.Sum256(payload))
}

func readPoolBalanceSnapshot(account *Account) sub2apiBalanceSnapshot {
	var snapshot sub2apiBalanceSnapshot
	raw, err := json.Marshal(account.Extra[sub2apiBalanceSnapshotKey])
	if err != nil || json.Unmarshal(raw, &snapshot) != nil || snapshot.Fingerprint != poolBalanceFingerprint(account) {
		return sub2apiBalanceSnapshot{Fingerprint: poolBalanceFingerprint(account)}
	}
	return snapshot
}

func poolBalanceUsage(snapshot sub2apiBalanceSnapshot) *UsageInfo {
	if snapshot.Source == "" {
		snapshot.Source = poolSourceSub2API
	}
	info := &UsageInfo{
		Source: "cache", BalanceSource: snapshot.Source,
		Balance: snapshot.Balance, UpdatedAt: snapshot.UpdatedAt,
		BalanceScope: snapshot.Scope, BalanceUnit: snapshot.Unit, BalanceUnlimited: snapshot.Unlimited,
	}
	if snapshot.Source == poolSourceNewAPI && snapshot.Scope == "account" && snapshot.Unit == "quota" && snapshot.Balance != nil && !snapshot.RawQuotaOnly && !snapshot.Unlimited {
		estimate := *snapshot.Balance / newAPIDefaultQuotaPerUnit
		info.BalanceEstimate = &estimate
	}
	if snapshot.Failed {
		// Never persist or return transport errors that may contain credentials.
		info.Error = "Upstream balance refresh failed"
	}
	return info
}

func (s *sub2apiBalanceCache) get(ctx context.Context, account *Account, force bool) (*UsageInfo, error) {
	if !force {
		return poolBalanceUsage(readPoolBalanceSnapshot(account)), nil
	}
	return s.refresh(ctx, account)
}

func (s *sub2apiBalanceCache) refresh(ctx context.Context, account *Account) (*UsageInfo, error) {
	_, err, _ := s.flight.Do(strconv.FormatInt(account.ID, 10), func() (any, error) {
		// Recheck access and configuration even when a caller holds an older row.
		current, err := s.repo.GetByID(ctx, account.ID)
		if err != nil {
			return nil, err
		}
		if err := scopedAccountAccess(ctx, s.repo, current, "accounts.usage.read", true); err != nil {
			return nil, err
		}
		if current == nil || !current.IsPoolMode() {
			return nil, fmt.Errorf("account is not in pool mode")
		}
		snapshot := readPoolBalanceSnapshot(current)
		balance, fetchErr := s.fetcher.FetchBalance(ctx, current)
		now := time.Now().UTC()
		snapshot.AttemptedAt = now
		snapshot.Failed = fetchErr != nil
		if fetchErr == nil {
			snapshot.PoolBalance = balance
			snapshot.UpdatedAt = &now
		}
		// A concurrent credential edit must not publish the old upstream's result.
		latest, err := s.repo.GetByID(ctx, account.ID)
		if err != nil {
			return nil, err
		}
		if err := scopedAccountAccess(ctx, s.repo, latest, "accounts.usage.read", true); err != nil {
			return nil, err
		}
		if latest == nil || !latest.IsPoolMode() || poolBalanceFingerprint(latest) != snapshot.Fingerprint {
			return &UsageInfo{Source: "cache", BalanceSource: "sub2api"}, nil
		}
		if err := s.repo.UpdateExtra(ctx, account.ID, map[string]any{sub2apiBalanceSnapshotKey: snapshot}); err != nil {
			return nil, err
		}
		return poolBalanceUsage(snapshot), nil
	})
	if err != nil {
		return nil, err
	}
	// Each reader was authorized before joining a shared refresh. Revalidate the
	// returned account as well; the winning flight can belong to a different key.
	current, err := s.repo.GetByID(ctx, account.ID)
	if err != nil {
		return nil, err
	}
	if err := scopedAccountAccess(ctx, s.repo, current, "accounts.usage.read", true); err != nil {
		return nil, err
	}
	if current == nil || !current.IsPoolMode() {
		return &UsageInfo{Source: "cache", BalanceSource: "sub2api"}, nil
	}
	return poolBalanceUsage(readPoolBalanceSnapshot(current)), nil
}

func (s *sub2apiBalanceCache) runOnce(ctx context.Context) {
	accounts, err := s.repo.ListAllWithFilters(ctx, "", "", "", "", 0, "")
	if err != nil {
		log.Printf("[PoolBalance] list accounts failed")
		return
	}
	g, ctx := errgroup.WithContext(ctx)
	g.SetLimit(4)
	for i := range accounts {
		account := &accounts[i]
		if !account.IsPoolMode() || account.Status == StatusDisabled || ctx.Err() != nil {
			continue
		}
		g.Go(func() error {
			if _, err := s.refresh(ctx, account); err != nil && ctx.Err() == nil {
				log.Printf("[PoolBalance] refresh account %d failed", account.ID)
			}
			return nil
		})
	}
	_ = g.Wait()
}

func (s *AccountUsageService) StartPoolBalanceRefresh() {
	if s == nil || s.poolBalanceCache == nil || s.accountRepo == nil {
		return
	}
	cache := s.poolBalanceCache
	cache.startOnce.Do(func() {
		ctx, cancel := context.WithCancel(context.Background())
		cache.cancel = cancel
		cache.wg.Add(1)
		go func() {
			defer cache.wg.Done()
			// Refresh on startup, then independently of account-page visits.
			cache.runOnce(ctx)
			ticker := time.NewTicker(sub2apiBalanceRefreshInterval)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					cache.runOnce(ctx)
				}
			}
		}()
	})
}

func (s *AccountUsageService) StopPoolBalanceRefresh() {
	if s == nil || s.poolBalanceCache == nil {
		return
	}
	cache := s.poolBalanceCache
	cache.stopOnce.Do(func() {
		if cache.cancel != nil {
			cache.cancel()
		}
	})
	cache.wg.Wait()
}
