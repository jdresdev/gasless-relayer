package worker_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"sync"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/jdresdev/gasless-relayer/services/relayer/internal/accounts"
	"github.com/jdresdev/gasless-relayer/services/relayer/internal/db"
	"github.com/jdresdev/gasless-relayer/services/relayer/internal/submitter"
	"github.com/jdresdev/gasless-relayer/services/relayer/internal/tracker"
	"github.com/jdresdev/gasless-relayer/services/relayer/internal/worker"
)

var relayerAccount = common.HexToAddress("0x00000000000000000000000000000000000000a1")

// fakes records what the worker did, in order, and answers with the configured results.
type fakes struct {
	mu    sync.Mutex
	calls []string

	leaseAccount string
	leaseErr     error
	renewErr     error
	chainNonce   uint64
	submitFn     func(ctx context.Context, req db.RelayRequest) (submitter.Result, error)
	recoverErrs  []error // consumed one per Recover call; nil afterwards
	pollErr      error
	batches      [][]db.RelayRequest // consumed one per Claim call
	recovers     int
}

func newFakes() *fakes {
	return &fakes{leaseAccount: "0x00000000000000000000000000000000000000a1"}
}

func (f *fakes) record(call string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call)
}

func (f *fakes) count(call string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.calls {
		if c == call {
			n++
		}
	}
	return n
}

func (f *fakes) snapshot() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

// accounts
func (f *fakes) Register(context.Context, string) error { f.record("register"); return nil }
func (f *fakes) Lease(context.Context, string, time.Duration) (db.RelayerAccount, error) {
	f.record("lease")
	return db.RelayerAccount{Address: f.leaseAccount}, f.leaseErr
}
func (f *fakes) Renew(context.Context, string, string, time.Duration) error {
	f.record("renew")
	return f.renewErr
}
func (f *fakes) Release(context.Context, string, string) error { f.record("release"); return nil }
func (f *fakes) Reconcile(_ context.Context, _, _ string, chainNonce uint64) (accounts.Reconciliation, error) {
	f.record(fmt.Sprintf("reconcile %d", chainNonce))
	return accounts.Reconciliation{Current: chainNonce}, nil
}

// chain
func (f *fakes) NonceAt(context.Context, common.Address, *big.Int) (uint64, error) {
	return f.chainNonce, nil
}

// queue
func (f *fakes) Claim(context.Context, string, int32, time.Duration) ([]db.RelayRequest, error) {
	f.record("claim")
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.batches) == 0 {
		return nil, nil
	}
	batch := f.batches[0]
	f.batches = f.batches[1:]
	return batch, nil
}
func (f *fakes) ReleaseExpired(context.Context) (int64, error) {
	f.record("release-expired")
	return 0, nil
}

// submitter
func (f *fakes) Submit(ctx context.Context, req db.RelayRequest) (submitter.Result, error) {
	f.record(fmt.Sprintf("submit %d", req.ID.Bytes[0]))
	if f.submitFn != nil {
		return f.submitFn(ctx, req)
	}
	return submitter.Result{}, nil
}
func (f *fakes) Recover(context.Context) (int, error) {
	f.record("recover")
	f.mu.Lock()
	defer f.mu.Unlock()
	f.recovers++
	if len(f.recoverErrs) == 0 {
		return 0, nil
	}
	err := f.recoverErrs[0]
	f.recoverErrs = f.recoverErrs[1:]
	return 0, err
}

// tracker
func (f *fakes) Poll(context.Context) (tracker.Summary, error) {
	f.record("poll")
	return tracker.Summary{}, f.pollErr
}

func request(id byte) db.RelayRequest {
	return db.RelayRequest{ID: pgtype.UUID{Bytes: [16]byte{id}, Valid: true}}
}

func (f *fakes) newWorker(t *testing.T) *worker.Worker {
	t.Helper()
	w, err := worker.New(worker.Config{
		Owner: "worker-a", Account: relayerAccount, PollInterval: 5 * time.Millisecond, SubmitTimeout: time.Second,
	}, f, f, f, f, f, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return w
}

// runUntil runs the worker until cond holds, then cancels it and returns what Run returned.
func runUntil(t *testing.T, w *worker.Worker, cond func() bool) error {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- w.Run(ctx) }()

	deadline := time.After(5 * time.Second)
	for !cond() {
		select {
		case err := <-done: // stopped on its own
			return err
		case <-deadline:
			cancel()
			t.Fatal("condition not reached before the deadline")
		case <-time.After(2 * time.Millisecond):
		}
	}
	cancel()
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after the context was cancelled")
		return nil
	}
}

func TestRun_TakesTheAccountAndAlignsTheNonceBeforeAnythingElse(t *testing.T) {
	f := newFakes()
	f.chainNonce = 7

	if err := runUntil(t, f.newWorker(t), func() bool { return f.count("claim") > 0 }); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	got := f.snapshot()
	want := []string{"register", "lease", "reconcile 7", "recover"}
	for i, call := range want {
		if i >= len(got) || got[i] != call {
			t.Fatalf("calls = %v, want it to start with %v", got, want)
		}
	}
	if f.count("release") != 1 {
		t.Errorf("account released %d times, want once on shutdown", f.count("release"))
	}
}

func TestRun_SubmitsClaimedRequestsInOrder(t *testing.T) {
	f := newFakes()
	f.batches = [][]db.RelayRequest{{request(1), request(2), request(3)}}

	if err := runUntil(t, f.newWorker(t), func() bool { return f.count("submit 3") > 0 }); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	var submits []string
	for _, c := range f.snapshot() {
		if len(c) > 6 && c[:6] == "submit" {
			submits = append(submits, c)
		}
	}
	if fmt.Sprint(submits) != "[submit 1 submit 2 submit 3]" {
		t.Errorf("submitted %v, want requests 1, 2, 3 in order", submits)
	}
}

func TestRun_ResendsStoredTransactionsAfterABroadcastFailure(t *testing.T) {
	f := newFakes()
	f.batches = [][]db.RelayRequest{{request(1)}}
	f.submitFn = func(context.Context, db.RelayRequest) (submitter.Result, error) {
		return submitter.Result{}, fmt.Errorf("%w: node unreachable", submitter.ErrBroadcast)
	}

	// One Recover happens on start; a second one must follow the failed broadcast.
	if err := runUntil(t, f.newWorker(t), func() bool { return f.count("recover") >= 2 }); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
}

func TestRun_KeepsSubmittingWhenOneRequestFails(t *testing.T) {
	f := newFakes()
	f.batches = [][]db.RelayRequest{{request(1), request(2)}}
	f.submitFn = func(_ context.Context, req db.RelayRequest) (submitter.Result, error) {
		if req.ID.Bytes[0] == 1 {
			return submitter.Result{}, errors.New("estimate gas: execution reverted")
		}
		return submitter.Result{}, nil
	}

	if err := runUntil(t, f.newWorker(t), func() bool { return f.count("submit 2") > 0 }); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
}

func TestRun_KeepsGoingWhenPollingFails(t *testing.T) {
	f := newFakes()
	f.pollErr = errors.New("rpc down")

	if err := runUntil(t, f.newWorker(t), func() bool { return f.count("claim") >= 2 }); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
}

func TestRun_StopsAndReleasesWhenTheAccountLeaseIsLost(t *testing.T) {
	f := newFakes()
	f.renewErr = accounts.ErrNotLeased

	err := runUntil(t, f.newWorker(t), func() bool { return false })

	if !errors.Is(err, accounts.ErrNotLeased) {
		t.Fatalf("Run() error = %v, want it to wrap ErrNotLeased", err)
	}
	if f.count("claim") != 0 {
		t.Error("the worker claimed requests without holding the account")
	}
	if f.count("release") != 1 {
		t.Errorf("account released %d times, want once", f.count("release"))
	}
}

func TestRun_FailsWhenNoAccountIsAvailable(t *testing.T) {
	f := newFakes()
	f.leaseErr = accounts.ErrNoAccountAvailable

	err := runUntil(t, f.newWorker(t), func() bool { return false })

	if !errors.Is(err, accounts.ErrNoAccountAvailable) {
		t.Fatalf("Run() error = %v, want ErrNoAccountAvailable", err)
	}
}

func TestRun_RefusesAnAccountThatIsNotTheConfiguredOne(t *testing.T) {
	f := newFakes()
	f.leaseAccount = "0x00000000000000000000000000000000000000b2"

	err := runUntil(t, f.newWorker(t), func() bool { return false })

	if err == nil {
		t.Fatal("Run() succeeded with a different account")
	}
	if f.count("release") != 1 {
		t.Errorf("account released %d times, want once", f.count("release"))
	}
}

func TestRun_FinishesTheSubmissionInProgressWhenCancelled(t *testing.T) {
	f := newFakes()
	f.batches = [][]db.RelayRequest{{request(1), request(2)}}
	started := make(chan struct{})
	proceed := make(chan struct{})
	var submitCtxErr error
	f.submitFn = func(ctx context.Context, req db.RelayRequest) (submitter.Result, error) {
		if req.ID.Bytes[0] == 1 {
			close(started)
			<-proceed
			submitCtxErr = ctx.Err()
		}
		return submitter.Result{}, nil
	}
	w := f.newWorker(t)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- w.Run(ctx) }()
	<-started
	cancel()
	time.Sleep(20 * time.Millisecond) // let the cancellation reach the loop while the submission is running
	close(proceed)

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run() error = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return")
	}
	if submitCtxErr != nil {
		t.Errorf("the submission context was cancelled: %v", submitCtxErr)
	}
	if f.count("submit 2") != 0 {
		t.Error("the worker started a new submission after being cancelled")
	}
	if f.count("release") != 1 {
		t.Errorf("account released %d times, want once", f.count("release"))
	}
}

func TestNew_ValidatesItsArguments(t *testing.T) {
	f := newFakes()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	valid := worker.Config{Owner: "w", Account: relayerAccount, PollInterval: time.Second}

	tests := []struct {
		name string
		cfg  worker.Config
	}{
		{"no owner", worker.Config{Account: relayerAccount, PollInterval: time.Second}},
		{"no account", worker.Config{Owner: "w", PollInterval: time.Second}},
		{"no poll interval", worker.Config{Owner: "w", Account: relayerAccount}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := worker.New(tt.cfg, f, f, f, f, f, log); err == nil {
				t.Fatal("New() succeeded")
			}
		})
	}
	if _, err := worker.New(valid, nil, f, f, f, f, log); err == nil {
		t.Error("New() succeeded without accounts")
	}
	if _, err := worker.New(valid, f, f, f, f, f, log); err != nil {
		t.Errorf("New() error = %v", err)
	}
}
