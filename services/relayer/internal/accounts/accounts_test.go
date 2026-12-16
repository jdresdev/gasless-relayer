package accounts_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jdresdev/gasless-relayer/services/relayer/internal/accounts"
	"github.com/jdresdev/gasless-relayer/services/relayer/internal/testdb"
)

var pool *pgxpool.Pool

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	var stop func()
	var err error
	pool, stop, err = testdb.Start(context.Background())
	if err != nil {
		fmt.Fprintln(os.Stderr, "start test database:", err)
		return 1
	}
	defer stop()
	return m.Run()
}

func addr(i int) string { return fmt.Sprintf("0x%040x", i) }

// reset empties the tables and registers n accounts, addr(1) to addr(n).
func reset(t *testing.T, n int) *accounts.Store {
	t.Helper()
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `TRUNCATE tx_attempts, relay_requests, relayer_accounts CASCADE`); err != nil {
		t.Fatal(err)
	}
	store := accounts.New(pool)
	for i := 1; i <= n; i++ {
		if err := store.Register(ctx, addr(i)); err != nil {
			t.Fatal(err)
		}
	}
	return store
}

func exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func nextNonce(t *testing.T, address string) int64 {
	t.Helper()
	var n int64
	if err := pool.QueryRow(context.Background(), `SELECT next_nonce FROM relayer_accounts WHERE address = $1`, address).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// expire moves the lease of address into the past.
func expire(t *testing.T, address string) {
	t.Helper()
	exec(t, `UPDATE relayer_accounts SET lease_until = now() - interval '1 second' WHERE address = $1`, address)
}

func leaseOne(t *testing.T, s *accounts.Store, owner string) string {
	t.Helper()
	account, err := s.Lease(context.Background(), owner, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	return account.Address
}

func TestRegister_IsIdempotentAndStoresLowercase(t *testing.T) {
	s := reset(t, 0)
	ctx := context.Background()

	for range 2 {
		if err := s.Register(ctx, "0xAbCdEf0123456789aBcDeF0123456789AbCdEf01"); err != nil {
			t.Fatal(err)
		}
	}

	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM relayer_accounts WHERE address = '0xabcdef0123456789abcdef0123456789abcdef01'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("found %d rows for the account, want 1", n)
	}
}

func TestLease_OnlyOneWorkerGetsASingleAccount(t *testing.T) {
	const workers = 10
	s := reset(t, 1)

	var (
		mu       sync.Mutex
		wins     int
		rejected int
		wg       sync.WaitGroup
	)
	for w := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.Lease(context.Background(), fmt.Sprintf("worker-%d", w), time.Minute)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				wins++
			case errors.Is(err, accounts.ErrNoAccountAvailable):
				rejected++
			default:
				t.Error(err)
			}
		}()
	}
	wg.Wait()

	if wins != 1 || rejected != workers-1 {
		t.Fatalf("wins = %d, rejected = %d; want 1 and %d", wins, rejected, workers-1)
	}
}

func TestLease_WorkersGetDifferentAccounts(t *testing.T) {
	s := reset(t, 2)

	a := leaseOne(t, s, "worker-a")
	b := leaseOne(t, s, "worker-b")

	if a == b {
		t.Fatalf("both workers leased %s", a)
	}
	if _, err := s.Lease(context.Background(), "worker-c", time.Minute); !errors.Is(err, accounts.ErrNoAccountAvailable) {
		t.Fatalf("third lease error = %v, want ErrNoAccountAvailable", err)
	}
}

func TestLease_ExpiredLeaseCanBeTakenOver(t *testing.T) {
	s := reset(t, 1)
	ctx := context.Background()
	address := leaseOne(t, s, "worker-a")
	expire(t, address)

	if got := leaseOne(t, s, "worker-b"); got != address {
		t.Fatalf("takeover leased %s, want %s", got, address)
	}

	if _, err := s.ReserveNonce(ctx, address, "worker-a"); !errors.Is(err, accounts.ErrNotLeased) {
		t.Fatalf("old owner reserve error = %v, want ErrNotLeased", err)
	}
	if _, err := s.ReserveNonce(ctx, address, "worker-b"); err != nil {
		t.Fatalf("new owner reserve error = %v", err)
	}
}

func TestRenewAndRelease(t *testing.T) {
	s := reset(t, 1)
	ctx := context.Background()
	address := leaseOne(t, s, "worker-a")

	if err := s.Renew(ctx, address, "worker-a", time.Hour); err != nil {
		t.Fatalf("renew: %v", err)
	}
	if err := s.Renew(ctx, address, "worker-b", time.Hour); !errors.Is(err, accounts.ErrNotLeased) {
		t.Fatalf("renew by another owner = %v, want ErrNotLeased", err)
	}

	if err := s.Release(ctx, address, "worker-b"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Lease(ctx, "worker-c", time.Minute); !errors.Is(err, accounts.ErrNoAccountAvailable) {
		t.Fatal("a release by a non-owner must not free the account")
	}

	if err := s.Release(ctx, address, "worker-a"); err != nil {
		t.Fatal(err)
	}
	if got := leaseOne(t, s, "worker-c"); got != address {
		t.Fatalf("leased %s after release, want %s", got, address)
	}

	expire(t, address)
	if err := s.Renew(ctx, address, "worker-c", time.Hour); !errors.Is(err, accounts.ErrNotLeased) {
		t.Fatalf("renew after expiry = %v, want ErrNotLeased", err)
	}
}

func TestReserveNonce_IsSequentialFromZero(t *testing.T) {
	s := reset(t, 1)
	address := leaseOne(t, s, "worker-a")

	for want := range uint64(5) {
		got, err := s.ReserveNonce(context.Background(), address, "worker-a")
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("reserved %d, want %d", got, want)
		}
	}
	if n := nextNonce(t, address); n != 5 {
		t.Fatalf("next_nonce = %d, want 5", n)
	}
}

func TestReserveNonce_ConcurrentReservationsAreUniqueAndGapless(t *testing.T) {
	const total = 50
	s := reset(t, 1)
	address := leaseOne(t, s, "worker-a")

	var (
		mu     sync.Mutex
		nonces []uint64
		wg     sync.WaitGroup
	)
	for range total {
		wg.Add(1)
		go func() {
			defer wg.Done()
			n, err := s.ReserveNonce(context.Background(), address, "worker-a")
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			nonces = append(nonces, n)
			mu.Unlock()
		}()
	}
	wg.Wait()

	slices.Sort(nonces)
	for i, n := range nonces {
		if n != uint64(i) {
			t.Fatalf("nonces are not 0..%d without gaps or repeats: %v", total-1, nonces)
		}
	}
}

func TestReserveNonce_RequiresAValidLease(t *testing.T) {
	s := reset(t, 1)
	ctx := context.Background()
	address := addr(1)

	if _, err := s.ReserveNonce(ctx, address, "worker-a"); !errors.Is(err, accounts.ErrNotLeased) {
		t.Fatalf("without a lease = %v, want ErrNotLeased", err)
	}

	leaseOne(t, s, "worker-a")
	if _, err := s.ReserveNonce(ctx, address, "worker-b"); !errors.Is(err, accounts.ErrNotLeased) {
		t.Fatalf("by another owner = %v, want ErrNotLeased", err)
	}

	expire(t, address)
	if _, err := s.ReserveNonce(ctx, address, "worker-a"); !errors.Is(err, accounts.ErrNotLeased) {
		t.Fatalf("with an expired lease = %v, want ErrNotLeased", err)
	}
	if n := nextNonce(t, address); n != 0 {
		t.Fatalf("failed reservations moved next_nonce to %d", n)
	}
}

// A rolled back transaction must give its nonce back, otherwise a crash between reserving and persisting the
// signed transaction would leave a gap that stalls every later transaction.
func TestReserveNonce_RollbackGivesTheNonceBack(t *testing.T) {
	s := reset(t, 1)
	ctx := context.Background()
	address := leaseOne(t, s, "worker-a")

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	reserved, err := accounts.New(tx).ReserveNonce(ctx, address, "worker-a")
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}

	again, err := s.ReserveNonce(ctx, address, "worker-a")
	if err != nil {
		t.Fatal(err)
	}
	if reserved != 0 || again != 0 {
		t.Fatalf("reserved %d then %d, want 0 and 0", reserved, again)
	}
}

func TestReconcile(t *testing.T) {
	tests := []struct {
		name    string
		db      int64   // next_nonce before reconciling
		pending []int64 // relayer nonces of PENDING attempts
		chain   uint64  // eth_getTransactionCount(latest)
		want    uint64
	}{
		{name: "chain ahead of the database", db: 2, chain: 7, want: 7},
		{name: "chain ahead of pending attempts", db: 5, pending: []int64{3, 4}, chain: 8, want: 8},
		{name: "database ahead because attempts are pending", db: 5, pending: []int64{3, 4}, chain: 3, want: 5},
		{name: "database ahead with nothing pending", db: 5, chain: 3, want: 3},
		{name: "pending attempt already mined", db: 5, pending: []int64{2}, chain: 5, want: 5},
		{name: "in sync", db: 4, chain: 4, want: 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := reset(t, 1)
			ctx := context.Background()
			address := leaseOne(t, s, "worker-a")
			exec(t, `UPDATE relayer_accounts SET next_nonce = $1 WHERE address = $2`, tt.db, address)
			seedPending(t, address, tt.pending)

			got, err := s.Reconcile(ctx, address, "worker-a", tt.chain)
			if err != nil {
				t.Fatal(err)
			}

			if got.Previous != uint64(tt.db) || got.Current != tt.want {
				t.Fatalf("reconciled %d -> %d, want %d -> %d", got.Previous, got.Current, tt.db, tt.want)
			}
			if n := nextNonce(t, address); n != int64(tt.want) {
				t.Fatalf("stored next_nonce = %d, want %d", n, tt.want)
			}
		})
	}
}

func TestReconcile_RequiresAValidLease(t *testing.T) {
	s := reset(t, 1)

	if _, err := s.Reconcile(context.Background(), addr(1), "worker-a", 9); !errors.Is(err, accounts.ErrNotLeased) {
		t.Fatalf("without a lease = %v, want ErrNotLeased", err)
	}
	if n := nextNonce(t, addr(1)); n != 0 {
		t.Fatalf("next_nonce = %d, want it untouched", n)
	}
}

// seedPending stores one PENDING attempt per nonce for address, all for the same request.
func seedPending(t *testing.T, address string, nonces []int64) {
	t.Helper()
	if len(nonces) == 0 {
		return
	}
	exec(t, `INSERT INTO sponsorship_policies (id, target, max_gas, signer_budget_wei, target_budget_wei)
		OVERRIDING SYSTEM VALUE VALUES (1, '0x`+"1111111111111111111111111111111111111111"+`', 500000, 1, 1)
		ON CONFLICT DO NOTHING`)
	exec(t, `INSERT INTO relay_requests
			(id, signer, forwarder_nonce, target, gas, deadline, data, signature, policy_id, reserved_wei)
		VALUES ('00000000-0000-0000-0000-000000000001', $1, 0, $1, 100000, 4102444800, '\x',
			decode(repeat('00', 65), 'hex'), 1, 1)`, addr(99))
	for _, nonce := range nonces {
		exec(t, `INSERT INTO tx_attempts
				(request_id, relayer_address, relayer_nonce, tx_hash, raw_tx, max_fee_per_gas, max_priority_fee_per_gas)
			VALUES ('00000000-0000-0000-0000-000000000001', $1, $2, $3, '\x01', 100, 10)`,
			address, nonce, fmt.Sprintf("0x%064x", nonce+1))
	}
}
