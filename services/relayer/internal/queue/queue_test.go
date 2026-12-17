package queue_test

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jdresdev/gasless-relayer/services/relayer/internal/queue"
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

// reset empties the queue and makes sure the policy every request points to exists.
func reset(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `TRUNCATE relay_requests CASCADE`); err != nil {
		t.Fatal(err)
	}
	_, err := pool.Exec(ctx, `
		INSERT INTO sponsorship_policies (id, target, max_gas, signer_budget_wei, target_budget_wei, enabled)
		OVERRIDING SYSTEM VALUE
		VALUES (1, '0x`+"1111111111111111111111111111111111111111"+`', 500000, 1, 1, true)
		ON CONFLICT DO NOTHING`)
	if err != nil {
		t.Fatal(err)
	}
}

// enqueue inserts n QUEUED requests, each from its own signer, with strictly increasing created_at.
func enqueue(t *testing.T, n int) {
	t.Helper()
	for i := range n {
		_, err := pool.Exec(context.Background(), `
			INSERT INTO relay_requests
				(signer, forwarder_nonce, target, gas, deadline, data, signature, policy_id, reserved_wei, created_at)
			VALUES
				($1, 0, '0x1111111111111111111111111111111111111111', 100000, 4102444800, '\x', decode(repeat('00', 65), 'hex'),
				 1, 1, now() - make_interval(secs => $2::double precision))`,
			fmt.Sprintf("0x%040x", i+1), float64(n-i))
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestClaim_MarksRowsClaimedWithLease(t *testing.T) {
	reset(t)
	enqueue(t, 3)
	q := queue.New(pool)

	before := time.Now()
	rows, err := q.Claim(context.Background(), "worker-a", 2, time.Minute)
	if err != nil {
		t.Fatal(err)
	}

	if len(rows) != 2 {
		t.Fatalf("claimed %d rows, want 2", len(rows))
	}
	for _, r := range rows {
		if r.Status != "CLAIMED" {
			t.Errorf("status = %q, want CLAIMED", r.Status)
		}
		if !r.ClaimedBy.Valid || r.ClaimedBy.String != "worker-a" {
			t.Errorf("claimed_by = %v, want worker-a", r.ClaimedBy.String)
		}
		if !r.LeaseUntil.Valid || r.LeaseUntil.Time.Before(before.Add(55*time.Second)) {
			t.Errorf("lease_until = %v, want about a minute from now", r.LeaseUntil.Time)
		}
	}
	if !rows[0].CreatedAt.Time.Before(rows[1].CreatedAt.Time) {
		t.Error("rows are not ordered oldest first")
	}

	var queued int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM relay_requests WHERE status = 'QUEUED'`).Scan(&queued); err != nil {
		t.Fatal(err)
	}
	if queued != 1 {
		t.Errorf("%d rows still queued, want 1", queued)
	}
}

func TestClaim_EmptyQueue(t *testing.T) {
	reset(t)

	rows, err := queue.New(pool).Claim(context.Background(), "worker-a", 5, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 {
		t.Fatalf("claimed %d rows from an empty queue", len(rows))
	}
}

func TestClaim_RejectsInvalidArguments(t *testing.T) {
	q := queue.New(pool)
	for name, call := range map[string]func() error{
		"empty worker": func() error { _, err := q.Claim(context.Background(), "", 1, time.Minute); return err },
		"zero limit":   func() error { _, err := q.Claim(context.Background(), "w", 0, time.Minute); return err },
		"zero lease":   func() error { _, err := q.Claim(context.Background(), "w", 1, 0); return err },
	} {
		if call() == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

// Concurrent claimers must never receive the same row, and together they must drain the queue.
func TestClaim_ConcurrentClaimersGetDisjointRows(t *testing.T) {
	const (
		rowsTotal = 60
		workers   = 8
		batch     = 3
	)
	reset(t)
	enqueue(t, rowsTotal)
	q := queue.New(pool)

	var (
		mu   sync.Mutex
		seen = make(map[[16]byte]string)
		wg   sync.WaitGroup
	)
	for w := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			id := fmt.Sprintf("worker-%d", w)
			for {
				rows, err := q.Claim(context.Background(), id, batch, time.Minute)
				if err != nil {
					t.Error(err)
					return
				}
				if len(rows) == 0 {
					return
				}
				mu.Lock()
				for _, r := range rows {
					if prev, dup := seen[r.ID.Bytes]; dup {
						t.Errorf("row %x claimed by %s and %s", r.ID.Bytes, prev, id)
					}
					seen[r.ID.Bytes] = id
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()

	if len(seen) != rowsTotal {
		t.Errorf("claimed %d distinct rows, want %d", len(seen), rowsTotal)
	}
}

func TestReleaseExpired_ReturnsOnlyExpiredLeases(t *testing.T) {
	reset(t)
	enqueue(t, 2)
	q := queue.New(pool)
	rows, err := q.Claim(context.Background(), "worker-a", 2, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	expired, active := rows[0], rows[1]
	if _, err := pool.Exec(context.Background(), `UPDATE relay_requests SET lease_until = now() - interval '1 second' WHERE id = $1`, expired.ID); err != nil {
		t.Fatal(err)
	}

	n, err := q.ReleaseExpired(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("released %d rows, want 1", n)
	}

	var status string
	var claimedBy *string
	if err := pool.QueryRow(context.Background(), `SELECT status, claimed_by FROM relay_requests WHERE id = $1`, expired.ID).Scan(&status, &claimedBy); err != nil {
		t.Fatal(err)
	}
	if status != "QUEUED" || claimedBy != nil {
		t.Errorf("expired row: status = %q, claimed_by = %v; want QUEUED and no owner", status, claimedBy)
	}
	if err := pool.QueryRow(context.Background(), `SELECT status, claimed_by FROM relay_requests WHERE id = $1`, active.ID).Scan(&status, &claimedBy); err != nil {
		t.Fatal(err)
	}
	if status != "CLAIMED" || claimedBy == nil {
		t.Errorf("active row: status = %q, claimed_by = %v; want it left CLAIMED", status, claimedBy)
	}

	again, err := q.Claim(context.Background(), "worker-b", 5, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if len(again) != 1 || again[0].ID != expired.ID {
		t.Errorf("released row was not claimable again: got %d rows", len(again))
	}
}

// enqueueFor inserts one request of signer with the given forwarder nonce and status.
func enqueueFor(t *testing.T, signer string, nonce int, status string, age time.Duration) {
	t.Helper()
	claim := "NULL, NULL"
	if status == "CLAIMED" {
		claim = "'other-worker', now() + interval '1 minute'"
	}
	_, err := pool.Exec(context.Background(), `
		INSERT INTO relay_requests
			(signer, forwarder_nonce, target, gas, deadline, data, signature, policy_id, reserved_wei, status,
			 claimed_by, lease_until, created_at)
		VALUES
			($1, $2, '0x1111111111111111111111111111111111111111', 100000, 4102444800, '\x',
			 decode(repeat('00', 65), 'hex'), 1, 1, $3, `+claim+`, now() - make_interval(secs => $4::double precision))`,
		signer, nonce, status, age.Seconds())
	if err != nil {
		t.Fatal(err)
	}
}

func claimedNonces(t *testing.T, signer string) []int {
	t.Helper()
	rows, err := queue.New(pool).Claim(context.Background(), "worker-a", 10, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	var nonces []int
	for _, r := range rows {
		if r.Signer == signer {
			n, _ := r.ForwarderNonce.Int64Value()
			nonces = append(nonces, int(n.Int64))
		}
	}
	return nonces
}

const signerA = "0x00000000000000000000000000000000000000a1"

func TestClaim_OneRequestPerSignerInNonceOrder(t *testing.T) {
	reset(t)
	// The higher nonce is older, yet the lower one must go first.
	enqueueFor(t, signerA, 6, "QUEUED", 20*time.Second)
	enqueueFor(t, signerA, 5, "QUEUED", 10*time.Second)

	got := claimedNonces(t, signerA)

	if len(got) != 1 || got[0] != 5 {
		t.Fatalf("claimed nonces = %v, want [5]", got)
	}
}

func TestClaim_WaitsForAnEarlierClaimedRequestOfTheSameSigner(t *testing.T) {
	reset(t)
	enqueueFor(t, signerA, 5, "CLAIMED", 20*time.Second)
	enqueueFor(t, signerA, 6, "QUEUED", 10*time.Second)

	if got := claimedNonces(t, signerA); len(got) != 0 {
		t.Fatalf("claimed nonces = %v, want none", got)
	}
}

func TestClaim_DoesNotWaitForASubmittedRequest(t *testing.T) {
	reset(t)
	enqueueFor(t, signerA, 5, "SUBMITTED", 20*time.Second)
	enqueueFor(t, signerA, 6, "QUEUED", 10*time.Second)

	if got := claimedNonces(t, signerA); len(got) != 1 || got[0] != 6 {
		t.Fatalf("claimed nonces = %v, want [6]", got)
	}
}
