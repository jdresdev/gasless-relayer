// Package accounts owns the relayer accounts and their nonces in Postgres (D3).
//
// A worker leases an account, reserves nonces from it and releases it. Reserving moves a counter in the
// database, so the node's pending nonce is never trusted. To keep a crash from burning a nonce, reserve it
// inside the same transaction that persists the signed transaction: build the store with New(tx).
package accounts

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/jdresdev/gasless-relayer/services/relayer/internal/db"
)

var (
	// ErrNoAccountAvailable means every account is leased by someone whose lease is still valid.
	ErrNoAccountAvailable = errors.New("no relayer account available")
	// ErrNotLeased means the caller does not hold a valid lease on the account: it never had one, it
	// expired, or another worker took the account over.
	ErrNotLeased = errors.New("relayer account is not leased by this owner")
)

// Store reads and writes relayer accounts.
type Store struct {
	queries *db.Queries
}

// New returns a Store running its statements on dbtx: a *pgxpool.Pool, or a pgx.Tx to make a reservation part
// of a larger transaction.
func New(dbtx db.DBTX) *Store {
	return &Store{queries: db.New(dbtx)}
}

// Register adds the account if it is not known yet. The address is stored lowercase, as the schema requires.
func (s *Store) Register(ctx context.Context, address string) error {
	if err := s.queries.RegisterAccount(ctx, strings.ToLower(address)); err != nil {
		return fmt.Errorf("register account: %w", err)
	}
	return nil
}

// Lease takes one free account (or one whose lease expired) for owner for the given duration.
// It returns ErrNoAccountAvailable when none is free.
func (s *Store) Lease(ctx context.Context, owner string, lease time.Duration) (db.RelayerAccount, error) {
	if err := validateLease(owner, lease); err != nil {
		return db.RelayerAccount{}, err
	}
	account, err := s.queries.LeaseAccount(ctx, db.LeaseAccountParams{Owner: owner, LeaseSeconds: lease.Seconds()})
	if errors.Is(err, pgx.ErrNoRows) {
		return db.RelayerAccount{}, ErrNoAccountAvailable
	}
	if err != nil {
		return db.RelayerAccount{}, fmt.Errorf("lease account: %w", err)
	}
	return account, nil
}

// Renew extends a lease that is still valid. It returns ErrNotLeased once the lease has expired.
func (s *Store) Renew(ctx context.Context, address, owner string, lease time.Duration) error {
	if err := validateLease(owner, lease); err != nil {
		return err
	}
	_, err := s.queries.RenewAccountLease(ctx, db.RenewAccountLeaseParams{
		Address: address, Owner: owner, LeaseSeconds: lease.Seconds(),
	})
	return notLeasedOr(err, "renew lease")
}

// Release gives the account back. It is a no-op if owner no longer holds it.
func (s *Store) Release(ctx context.Context, address, owner string) error {
	if _, err := s.queries.ReleaseAccount(ctx, db.ReleaseAccountParams{Address: address, Owner: owner}); err != nil {
		return fmt.Errorf("release account: %w", err)
	}
	return nil
}

// ReserveNonce returns the account's next nonce and advances the counter, atomically. Only the holder of a
// valid lease can reserve; anyone else gets ErrNotLeased. Call it on a Store built from the transaction that
// stores the signed transaction, so a rollback gives the nonce back.
func (s *Store) ReserveNonce(ctx context.Context, address, owner string) (uint64, error) {
	nonce, err := s.queries.ReserveNonce(ctx, db.ReserveNonceParams{Address: address, Owner: owner})
	if err != nil {
		return 0, notLeasedOr(err, "reserve nonce")
	}
	return uint64(nonce), nil
}

// Reconciliation reports how the counter moved.
type Reconciliation struct {
	Previous uint64
	Current  uint64
}

// Reconcile aligns the counter with the chain. chainNonce is eth_getTransactionCount(address, "latest").
// The counter becomes the larger of chainNonce and the nonce after the highest PENDING attempt in the
// database, so:
//   - chain ahead of the database (state lost, or transactions sent from elsewhere): the counter jumps to
//     the chain, avoiding "nonce too low";
//   - database ahead because transactions are still waiting to be mined: the counter is kept;
//   - database ahead with nothing pending to explain it (nonces reserved but never persisted): the counter
//     goes back to the chain, so those nonces are reused and later transactions do not stall.
func (s *Store) Reconcile(ctx context.Context, address, owner string, chainNonce uint64) (Reconciliation, error) {
	row, err := s.queries.ReconcileNextNonce(ctx, db.ReconcileNextNonceParams{
		Address: address, Owner: owner, ChainNonce: int64(chainNonce),
	})
	if err != nil {
		return Reconciliation{}, notLeasedOr(err, "reconcile nonce")
	}
	return Reconciliation{Previous: uint64(row.Previous), Current: uint64(row.Current)}, nil
}

func validateLease(owner string, lease time.Duration) error {
	if owner == "" {
		return errors.New("empty owner")
	}
	if lease <= 0 {
		return fmt.Errorf("lease must be positive, got %s", lease)
	}
	return nil
}

func notLeasedOr(err error, action string) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotLeased
	}
	if err != nil {
		return fmt.Errorf("%s: %w", action, err)
	}
	return nil
}
