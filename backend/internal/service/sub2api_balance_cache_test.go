package service

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/stretchr/testify/require"
)

type poolBalanceRepo struct {
	AccountRepository
	mu       sync.Mutex
	accounts map[int64]*Account
}

func newPoolBalanceRepo(accounts ...*Account) *poolBalanceRepo {
	r := &poolBalanceRepo{accounts: map[int64]*Account{}}
	for _, a := range accounts {
		r.accounts[a.ID] = a
	}
	return r
}

func (r *poolBalanceRepo) GetByID(_ context.Context, id int64) (*Account, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.accounts[id] == nil {
		return nil, ErrAccountNotFound
	}
	raw, err := json.Marshal(r.accounts[id])
	if err != nil {
		return nil, err
	}
	var out Account
	err = json.Unmarshal(raw, &out)
	return &out, err
}

func (r *poolBalanceRepo) GetByIDs(ctx context.Context, ids []int64) ([]*Account, error) {
	var out []*Account
	for _, id := range ids {
		a, err := r.GetByID(ctx, id)
		if err == nil {
			out = append(out, a)
		}
	}
	return out, nil
}

func (r *poolBalanceRepo) ListAllWithFilters(ctx context.Context, _, _, _, _ string, _ int64, _ string) ([]Account, error) {
	r.mu.Lock()
	ids := make([]int64, 0, len(r.accounts))
	for id := range r.accounts {
		ids = append(ids, id)
	}
	r.mu.Unlock()
	var out []Account
	for _, id := range ids {
		a, err := r.GetByID(ctx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, *a)
	}
	return out, nil
}

func (r *poolBalanceRepo) UpdateExtra(_ context.Context, id int64, updates map[string]any) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	a := r.accounts[id]
	if a.Extra == nil {
		a.Extra = map[string]any{}
	}
	for k, v := range updates {
		a.Extra[k] = v
	}
	return nil
}

type poolBalanceFetcherFunc func(context.Context, *Account) (float64, error)

func (f poolBalanceFetcherFunc) FetchBalance(ctx context.Context, a *Account) (PoolBalance, error) {
	amount, err := f(ctx, a)
	return PoolBalance{Balance: &amount, Source: poolSourceSub2API}, err
}

func poolBalanceAccount(id int64) *Account {
	return &Account{ID: id, Type: AccountTypeAPIKey, Platform: PlatformOpenAI, Status: StatusActive,
		GroupIDs: []int64{1}, Credentials: map[string]any{"pool_mode": true, "api_key": "test-key", "base_url": "https://pool.example.test"}}
}

func TestPoolBalanceCacheReadsNeverProbeAndSurviveRestart(t *testing.T) {
	ctx := context.Background()
	repo := newPoolBalanceRepo(poolBalanceAccount(1))
	svc := &AccountUsageService{accountRepo: repo}
	calls := 0
	failed := false
	svc.SetSub2APIBalanceFetcher(poolBalanceFetcherFunc(func(context.Context, *Account) (float64, error) {
		calls++
		if failed {
			return 0, errors.New("secret transport credential")
		}
		return 12.34, nil
	}))
	for range 2 {
		u, err := svc.GetUsage(ctx, 1)
		require.NoError(t, err)
		require.Nil(t, u.Balance)
		require.Nil(t, u.UpdatedAt)
	}
	require.Zero(t, calls, "even cold page visits must not query upstream")
	u, err := svc.GetUsage(ctx, 1, true)
	require.NoError(t, err)
	require.Equal(t, 12.34, *u.Balance)
	require.NotNil(t, u.UpdatedAt)
	first := *u.UpdatedAt

	// A new service has no memory cache; it must read the persisted success.
	restarted := &AccountUsageService{accountRepo: repo}
	restarted.SetSub2APIBalanceFetcher(svc.poolBalanceCache.fetcher)
	u, err = restarted.GetUsage(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, 12.34, *u.Balance)
	require.True(t, first.Equal(*u.UpdatedAt))
	require.Equal(t, "cache", u.Source)
	require.Equal(t, 1, calls)

	failed = true
	u, err = svc.GetUsage(ctx, 1, true)
	require.NoError(t, err)
	require.Equal(t, 12.34, *u.Balance)
	require.True(t, first.Equal(*u.UpdatedAt), "failed attempts must not advance the displayed balance age")
	require.NotEmpty(t, u.Error)
	require.NotContains(t, u.Error, "secret")
	u, err = restarted.GetUsage(ctx, 1)
	require.NoError(t, err)
	require.NotEmpty(t, u.Error)
	require.Equal(t, 2, calls)
}

func TestPoolBalanceCacheInvalidatesChangedCredentialsAndRejectsLateResult(t *testing.T) {
	for _, duringFetch := range []bool{false, true} {
		t.Run(map[bool]string{false: "after_snapshot", true: "during_fetch"}[duringFetch], func(t *testing.T) {
			repo := newPoolBalanceRepo(poolBalanceAccount(1))
			svc := &AccountUsageService{accountRepo: repo}
			change := func() {
				repo.mu.Lock()
				repo.accounts[1].Credentials["api_key"] = "replacement-key"
				repo.mu.Unlock()
			}
			svc.SetSub2APIBalanceFetcher(poolBalanceFetcherFunc(func(context.Context, *Account) (float64, error) {
				if duringFetch {
					change()
				}
				return 77, nil
			}))
			_, err := svc.GetUsage(context.Background(), 1, true)
			require.NoError(t, err)
			if !duringFetch {
				change()
			}
			u, err := svc.GetUsage(context.Background(), 1)
			require.NoError(t, err)
			require.Nil(t, u.Balance)
			require.Nil(t, u.UpdatedAt)
		})
	}
}

func TestPoolBalanceCacheRefreshesWithoutPageVisitsAndStops(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		repo := newPoolBalanceRepo(poolBalanceAccount(1), poolBalanceAccount(2), poolBalanceAccount(3))
		repo.accounts[2].Credentials["pool_mode"] = false
		repo.accounts[3].Status = StatusDisabled
		svc := &AccountUsageService{accountRepo: repo}
		var calls atomic.Int64
		svc.SetSub2APIBalanceFetcher(poolBalanceFetcherFunc(func(ctx context.Context, _ *Account) (float64, error) {
			require.Nil(t, adminaccess.FromContext(ctx), "background refresh must not borrow a visiting key's scope")
			return float64(calls.Add(1)), nil
		}))
		svc.StartPoolBalanceRefresh()
		synctest.Wait()
		require.Equal(t, int64(1), calls.Load())
		time.Sleep(sub2apiBalanceRefreshInterval)
		synctest.Wait()
		require.Equal(t, int64(2), calls.Load())
		u, err := svc.GetUsage(context.Background(), 1)
		require.NoError(t, err)
		require.Equal(t, 2.0, *u.Balance)
		svc.StopPoolBalanceRefresh()
		time.Sleep(sub2apiBalanceRefreshInterval)
		require.Equal(t, int64(2), calls.Load())
	})
}

func TestPoolBalanceCacheAdminKeysRecheckScopeForCachedForcedAndBatchReads(t *testing.T) {
	repo := newPoolBalanceRepo(poolBalanceAccount(1), poolBalanceAccount(2))
	repo.accounts[2].GroupIDs = []int64{2}
	svc := &AccountUsageService{accountRepo: repo}
	calls := 0
	svc.SetSub2APIBalanceFetcher(poolBalanceFetcherFunc(func(context.Context, *Account) (float64, error) {
		calls++
		return 8.75, nil
	}))
	_, err := svc.GetUsage(context.Background(), 2, true)
	require.NoError(t, err) // Warm the forbidden account's cache as a full administrator.
	ctx := adminaccess.WithPrincipal(context.Background(), &adminaccess.Principal{Policy: adminaccess.Policy{
		Rules: []adminaccess.Rule{{Permissions: []string{"accounts.usage.read"}, GroupIDs: []int64{1},
			AccountTypes: []string{AccountTypeAPIKey}, Platforms: []string{PlatformOpenAI}}},
	}})
	for _, force := range []bool{false, true} {
		u, err := svc.GetUsage(ctx, 2, force)
		require.Nil(t, u)
		require.Equal(t, 404, infraerrors.Code(err))
	}
	_, _, err = svc.GetUsageBatch(ctx, []int64{1, 2}, true)
	require.Equal(t, 404, infraerrors.Code(err))
	require.Equal(t, 1, calls, "forbidden requests must not use or refresh an existing cache")

	u, err := svc.GetUsage(ctx, 1, true)
	require.NoError(t, err)
	require.Equal(t, 8.75, *u.Balance)
	u, err = svc.GetUsage(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, 8.75, *u.Balance)
	require.Equal(t, 2, calls)

	full := adminaccess.WithPrincipal(context.Background(), &adminaccess.Principal{Policy: adminaccess.Policy{FullAccess: true}})
	u, err = svc.GetUsage(full, 2)
	require.NoError(t, err)
	require.Equal(t, 8.75, *u.Balance)
}

func TestPoolBalanceCacheCoalescesConcurrentRefreshes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		repo := newPoolBalanceRepo(poolBalanceAccount(1))
		svc := &AccountUsageService{accountRepo: repo}
		var calls atomic.Int64
		svc.SetSub2APIBalanceFetcher(poolBalanceFetcherFunc(func(context.Context, *Account) (float64, error) {
			calls.Add(1)
			time.Sleep(time.Second)
			return 9.5, nil
		}))
		var wg sync.WaitGroup
		for range 12 {
			wg.Go(func() {
				u, err := svc.GetUsage(context.Background(), 1, true)
				require.NoError(t, err)
				require.Equal(t, 9.5, *u.Balance)
			})
		}
		wg.Wait()
		require.Equal(t, int64(1), calls.Load())
	})
}
