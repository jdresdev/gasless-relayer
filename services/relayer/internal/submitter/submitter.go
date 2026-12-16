// Package submitter signs a claimed request and sends it to the network without ever losing track of it.
//
// The signed transaction, its hash and its nonce are committed to Postgres before the transaction is
// broadcast (invariant 1). If the process dies after the commit, Recover sends the stored bytes again; the
// bytes and the hash are the same, so sending twice is harmless.
package submitter

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/ethereum/go-ethereum/common"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/jdresdev/gasless-relayer/services/relayer/internal/accounts"
	"github.com/jdresdev/gasless-relayer/services/relayer/internal/db"
	"github.com/jdresdev/gasless-relayer/services/relayer/internal/evm"
	"github.com/jdresdev/gasless-relayer/services/relayer/internal/signer"
)

var (
	// ErrNotClaimed means the request is no longer claimed by this worker, so nothing was stored.
	ErrNotClaimed = errors.New("request is not claimed by this worker")
	// ErrBroadcast means the transaction is stored but the broadcast failed. The request is safe: Recover
	// sends it again.
	ErrBroadcast = errors.New("broadcast failed after the transaction was stored")
	// ErrNonceTooLow is what a Broadcaster returns when the node already consumed that nonce. The attempt may
	// be mined already; the receipt tracker resolves it.
	ErrNonceTooLow = errors.New("nonce too low")
)

// Broadcaster sends a signed, RLP-encoded transaction to the network. Sending a transaction the node already
// knows must not be an error.
type Broadcaster interface {
	Broadcast(ctx context.Context, raw []byte) error
}

// Preparer builds an execute transaction without its nonce. *evm.Builder implements it.
type Preparer interface {
	Prepare(ctx context.Context, req db.RelayRequest) (*evm.Prepared, error)
}

// Database is the part of a pgx pool the submitter needs.
type Database interface {
	db.DBTX
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Submitter turns claimed requests into stored, then broadcast, transactions for one relayer account.
type Submitter struct {
	pool        Database
	preparer    Preparer
	signer      signer.Signer
	broadcaster Broadcaster
	owner       string
}

// New returns a Submitter. owner is the worker id that holds both the request claims and the account lease.
func New(pool Database, preparer Preparer, s signer.Signer, broadcaster Broadcaster, owner string) *Submitter {
	return &Submitter{pool: pool, preparer: preparer, signer: s, broadcaster: broadcaster, owner: owner}
}

// Result describes a stored attempt.
type Result struct {
	TxHash common.Hash
	Nonce  uint64
}

func (s *Submitter) account() string { return strings.ToLower(s.signer.Address().Hex()) }

// Submit stores a signed transaction for req and broadcasts it. req must be claimed by this worker.
//
// Nothing is stored when it fails before the commit: the nonce is given back and the request stays claimed.
// When the error wraps ErrBroadcast the transaction is stored (the Result is valid) and will be re-sent by
// Recover, so the caller must not treat the request as failed.
func (s *Submitter) Submit(ctx context.Context, req db.RelayRequest) (Result, error) {
	// The node is asked first so the database transaction below stays short.
	prepared, err := s.preparer.Prepare(ctx, req)
	if err != nil {
		return Result{}, fmt.Errorf("prepare transaction: %w", err)
	}

	attemptID, raw, result, err := s.persist(ctx, req, prepared)
	if err != nil {
		return Result{}, err
	}

	if err := s.broadcastAndMark(ctx, attemptID, raw); err != nil {
		return result, fmt.Errorf("%w: %w", ErrBroadcast, err)
	}
	return result, nil
}

// persist reserves the nonce, signs, stores the attempt and marks the request SUBMITTED, all in one database
// transaction. Any failure rolls back everything, nonce included.
func (s *Submitter) persist(ctx context.Context, req db.RelayRequest, prepared *evm.Prepared) (int64, []byte, Result, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, nil, Result{}, fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op once committed

	nonce, err := accounts.New(tx).ReserveNonce(ctx, s.account(), s.owner)
	if err != nil {
		return 0, nil, Result{}, fmt.Errorf("reserve nonce: %w", err)
	}
	signed, err := s.signer.SignTx(ctx, prepared.WithNonce(nonce))
	if err != nil {
		return 0, nil, Result{}, fmt.Errorf("sign transaction: %w", err)
	}
	raw, err := signed.MarshalBinary()
	if err != nil {
		return 0, nil, Result{}, fmt.Errorf("encode transaction: %w", err)
	}

	queries := db.New(tx)
	attemptID, err := queries.InsertTxAttempt(ctx, db.InsertTxAttemptParams{
		RequestID:            req.ID,
		RelayerAddress:       s.account(),
		RelayerNonce:         int64(nonce),
		TxHash:               strings.ToLower(signed.Hash().Hex()),
		RawTx:                raw,
		MaxFeePerGas:         pgtype.Numeric{Int: signed.GasFeeCap(), Valid: true},
		MaxPriorityFeePerGas: pgtype.Numeric{Int: signed.GasTipCap(), Valid: true},
	})
	if err != nil {
		return 0, nil, Result{}, fmt.Errorf("store attempt: %w", err)
	}
	claimed, err := queries.MarkRequestSubmitted(ctx, db.MarkRequestSubmittedParams{ID: req.ID, Owner: s.owner})
	if err != nil {
		return 0, nil, Result{}, fmt.Errorf("mark request submitted: %w", err)
	}
	if claimed == 0 {
		return 0, nil, Result{}, ErrNotClaimed
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, nil, Result{}, fmt.Errorf("commit: %w", err)
	}
	return attemptID, raw, Result{TxHash: signed.Hash(), Nonce: nonce}, nil
}

// Recover sends again every attempt of this account that is still waiting for a receipt, lowest nonce first,
// and returns how many the network accepted. Run it on startup: it covers a crash between the commit in Submit
// and the broadcast, and transactions a node forgot. An attempt whose nonce the node already used is skipped.
func (s *Submitter) Recover(ctx context.Context) (int, error) {
	attempts, err := db.New(s.pool).ListPendingAttempts(ctx, s.account())
	if err != nil {
		return 0, fmt.Errorf("list pending attempts: %w", err)
	}

	var sent int
	var errs []error
	for _, attempt := range attempts {
		err := s.broadcastAndMark(ctx, attempt.ID, attempt.RawTx)
		switch {
		case err == nil:
			sent++
		case errors.Is(err, ErrNonceTooLow):
			// Mined or replaced already: the receipt tracker settles it.
		default:
			errs = append(errs, fmt.Errorf("attempt %s: %w", attempt.TxHash, err))
		}
	}
	return sent, errors.Join(errs...)
}

func (s *Submitter) broadcastAndMark(ctx context.Context, attemptID int64, raw []byte) error {
	if err := s.broadcaster.Broadcast(ctx, raw); err != nil {
		return err
	}
	if err := db.New(s.pool).MarkAttemptSent(ctx, attemptID); err != nil {
		return fmt.Errorf("mark attempt sent: %w", err)
	}
	return nil
}
