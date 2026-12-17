// Package worker runs the relayer: it holds the relayer account, claims queued requests, submits them and
// follows the transactions it sent until they are mined.
//
// One pass (a tick) does, in order: renew the account lease, re-send stored transactions if an earlier
// broadcast failed, return expired claims to the queue, record mined attempts, and claim and submit new
// requests. Everything runs in a single goroutine: with one relayer account the nonces are sequential, so
// there is nothing to parallelise and ticks never overlap.
package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"

	"github.com/jdresdev/gasless-relayer/services/relayer/internal/accounts"
	"github.com/jdresdev/gasless-relayer/services/relayer/internal/db"
	"github.com/jdresdev/gasless-relayer/services/relayer/internal/submitter"
	"github.com/jdresdev/gasless-relayer/services/relayer/internal/tracker"
)

const (
	defaultAccountLease  = 30 * time.Second
	defaultRequestLease  = time.Minute
	defaultBatchSize     = 10
	defaultSubmitTimeout = 30 * time.Second
	releaseTimeout       = 5 * time.Second
)

// Accounts is the part of *accounts.Store the worker needs.
type Accounts interface {
	Register(ctx context.Context, address string) error
	Lease(ctx context.Context, owner string, lease time.Duration) (db.RelayerAccount, error)
	Renew(ctx context.Context, address, owner string, lease time.Duration) error
	Release(ctx context.Context, address, owner string) error
	Reconcile(ctx context.Context, address, owner string, chainNonce uint64) (accounts.Reconciliation, error)
}

// Queue is the part of *queue.Queue the worker needs.
type Queue interface {
	Claim(ctx context.Context, workerID string, limit int32, lease time.Duration) ([]db.RelayRequest, error)
	ReleaseExpired(ctx context.Context) (int64, error)
}

// Submitter is the part of *submitter.Submitter the worker needs.
type Submitter interface {
	Submit(ctx context.Context, req db.RelayRequest) (submitter.Result, error)
	Recover(ctx context.Context) (int, error)
}

// Tracker is the part of *tracker.Tracker the worker needs.
type Tracker interface {
	Poll(ctx context.Context) (tracker.Summary, error)
}

// Chain is the part of a node client the worker needs. *ethclient.Client implements it.
type Chain interface {
	NonceAt(ctx context.Context, account common.Address, blockNumber *big.Int) (uint64, error)
}

// Config holds the settings of a Worker.
type Config struct {
	// Owner identifies this process in claims and in the account lease.
	Owner string
	// Account is the relayer account the worker must hold.
	Account common.Address
	// PollInterval is the time between two ticks.
	PollInterval time.Duration
	// AccountLease is how long the account lease lasts; it is renewed on every tick, so it must be longer
	// than PollInterval plus the longest tick. Default 30s.
	AccountLease time.Duration
	// RequestLease is how long a claimed request is held before it returns to the queue. It must outlast a
	// submission. Default 1m.
	RequestLease time.Duration
	// BatchSize is the most requests claimed per tick. Default 10.
	BatchSize int32
	// SubmitTimeout bounds one submission, which keeps running when the context is cancelled so a request
	// is never left half done. Default 30s.
	SubmitTimeout time.Duration
}

// Worker is the relayer main loop.
type Worker struct {
	cfg       Config
	accounts  Accounts
	queue     Queue
	submitter Submitter
	tracker   Tracker
	chain     Chain
	log       *slog.Logger

	// needsRecover is set when a broadcast failed after its transaction was stored. The stored bytes are
	// sent again on the next tick; until then the later nonces cannot be mined.
	needsRecover bool
}

// New validates cfg, fills the defaults and returns a Worker.
func New(cfg Config, a Accounts, q Queue, s Submitter, t Tracker, c Chain, log *slog.Logger) (*Worker, error) {
	switch {
	case cfg.Owner == "":
		return nil, errors.New("worker: owner is required")
	case cfg.Account == (common.Address{}):
		return nil, errors.New("worker: account is required")
	case cfg.PollInterval <= 0:
		return nil, errors.New("worker: poll interval must be positive")
	case a == nil || q == nil || s == nil || t == nil || c == nil || log == nil:
		return nil, errors.New("worker: every dependency is required")
	}
	if cfg.AccountLease <= 0 {
		cfg.AccountLease = defaultAccountLease
	}
	if cfg.RequestLease <= 0 {
		cfg.RequestLease = defaultRequestLease
	}
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = defaultBatchSize
	}
	if cfg.SubmitTimeout <= 0 {
		cfg.SubmitTimeout = defaultSubmitTimeout
	}
	return &Worker{cfg: cfg, accounts: a, queue: q, submitter: s, tracker: t, chain: c, log: log}, nil
}

func (w *Worker) address() string { return strings.ToLower(w.cfg.Account.Hex()) }

// Run starts the worker and blocks until ctx is cancelled (it then returns nil) or something makes it unsafe
// to continue, such as losing the account lease. It always gives the account back before returning.
func (w *Worker) Run(ctx context.Context) error {
	if err := w.start(ctx); err != nil {
		return err
	}
	defer w.release()

	ticker := time.NewTicker(w.cfg.PollInterval)
	defer ticker.Stop()
	for {
		if err := w.tick(ctx); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

// start takes the account, aligns its nonce with the chain and re-sends what a previous run left stored.
func (w *Worker) start(ctx context.Context) error {
	if err := w.accounts.Register(ctx, w.address()); err != nil {
		return err
	}
	leased, err := w.accounts.Lease(ctx, w.cfg.Owner, w.cfg.AccountLease)
	if err != nil {
		return fmt.Errorf("lease relayer account: %w", err)
	}
	if leased.Address != w.address() {
		w.release()
		return fmt.Errorf("leased account %s is not the configured relayer account %s", leased.Address, w.address())
	}

	chainNonce, err := w.chain.NonceAt(ctx, w.cfg.Account, nil)
	if err != nil {
		w.release()
		return fmt.Errorf("read chain nonce: %w", err)
	}
	rec, err := w.accounts.Reconcile(ctx, w.address(), w.cfg.Owner, chainNonce)
	if err != nil {
		w.release()
		return fmt.Errorf("reconcile nonce: %w", err)
	}
	w.log.Info("relayer account ready", slog.String("account", w.address()),
		slog.Uint64("chain_nonce", chainNonce), slog.Uint64("next_nonce", rec.Current))

	sent, err := w.submitter.Recover(ctx)
	if err != nil {
		// The attempts stay stored; the next ticks try again.
		w.needsRecover = true
		w.log.Warn("recover stored transactions", slog.Any("error", err))
	}
	if sent > 0 {
		w.log.Info("re-sent stored transactions", slog.Int("count", sent))
	}
	return nil
}

// release gives the account back, even when ctx is already cancelled.
func (w *Worker) release() {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(context.Background()), releaseTimeout)
	defer cancel()
	if err := w.accounts.Release(ctx, w.address(), w.cfg.Owner); err != nil {
		w.log.Error("release relayer account", slog.Any("error", err))
	}
}

// tick is one pass of the loop. It returns an error only when the worker must stop; a failure of one step is
// logged and the next tick tries again.
func (w *Worker) tick(ctx context.Context) error {
	if err := w.accounts.Renew(ctx, w.address(), w.cfg.Owner, w.cfg.AccountLease); err != nil {
		if errors.Is(err, accounts.ErrNotLeased) {
			return fmt.Errorf("relayer account lease lost: %w", err)
		}
		w.log.Error("renew account lease", slog.Any("error", err))
		return nil
	}

	if w.needsRecover {
		sent, err := w.submitter.Recover(ctx)
		if err != nil {
			w.log.Warn("recover stored transactions", slog.Any("error", err))
		} else {
			w.needsRecover = false
			w.log.Info("re-sent stored transactions", slog.Int("count", sent))
		}
	}

	if n, err := w.queue.ReleaseExpired(ctx); err != nil {
		w.log.Error("release expired claims", slog.Any("error", err))
	} else if n > 0 {
		w.log.Info("returned expired claims to the queue", slog.Int64("count", n))
	}

	summary, err := w.tracker.Poll(ctx)
	if err != nil {
		w.log.Error("poll attempts", slog.Any("error", err))
	}
	if summary.Succeeded+summary.Reverted > 0 {
		w.log.Info("attempts mined", slog.Int("succeeded", summary.Succeeded),
			slog.Int("reverted", summary.Reverted), slog.Int("pending", summary.Pending))
	}

	if ctx.Err() != nil {
		return nil
	}
	requests, err := w.queue.Claim(ctx, w.cfg.Owner, w.cfg.BatchSize, w.cfg.RequestLease)
	if err != nil {
		w.log.Error("claim requests", slog.Any("error", err))
		return nil
	}
	for _, req := range requests {
		if ctx.Err() != nil {
			// The rest stay claimed and return to the queue when their lease expires.
			return nil
		}
		if err := w.submit(ctx, req); err != nil {
			return err
		}
	}
	return nil
}

// submit sends one request. The submission is not cancelled with ctx: persist-before-send makes it safe to
// stop between requests, but not in the middle of one. It returns an error only when the worker must stop.
func (w *Worker) submit(ctx context.Context, req db.RelayRequest) error {
	sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), w.cfg.SubmitTimeout)
	defer cancel()

	result, err := w.submitter.Submit(sctx, req)
	id := slog.String("request_id", req.ID.String())
	switch {
	case err == nil:
		w.log.Info("request submitted", id, slog.String("tx_hash", result.TxHash.Hex()), slog.Uint64("nonce", result.Nonce))
	case errors.Is(err, accounts.ErrNotLeased):
		return fmt.Errorf("relayer account lease lost: %w", err)
	case errors.Is(err, submitter.ErrBroadcast):
		w.needsRecover = true
		w.log.Warn("transaction stored but not broadcast; it will be sent again", id,
			slog.String("tx_hash", result.TxHash.Hex()), slog.Any("error", err))
	case errors.Is(err, submitter.ErrNotClaimed):
		w.log.Warn("claim lost before submission", id)
	default:
		// Nothing was stored. The request stays claimed and returns to the queue when its lease expires.
		w.log.Error("submit request", id, slog.Any("error", err))
	}
	return nil
}
