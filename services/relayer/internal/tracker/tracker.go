// Package tracker follows the attempts a relayer account has sent until they are mined, and records how
// each one ended.
//
// A mined attempt becomes SUCCEEDED or REVERTED with its receipt data. A reverted execution marks its request
// FAILED. A successful one leaves the request SUBMITTED: CONFIRMED is derived from the indexer (D1), never
// stored here. An attempt without a receipt is left alone; deciding that it was dropped belongs to the gas
// bumper.
package tracker

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/jdresdev/gasless-relayer/services/relayer/internal/db"
)

// Chain is the part of a node client the tracker needs. *ethclient.Client implements it.
type Chain interface {
	TransactionReceipt(ctx context.Context, txHash common.Hash) (*types.Receipt, error)
	BlockNumber(ctx context.Context) (uint64, error)
}

// Database is the part of a pgx pool the tracker needs.
type Database interface {
	db.DBTX
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Tracker resolves the pending attempts of one relayer account.
type Tracker struct {
	pool          Database
	chain         Chain
	account       string
	confirmations uint64
}

// New returns a Tracker for account (a hex address). An attempt counts as mined once its receipt has at least
// confirmations blocks on top, counting its own block as the first; a value below 1 is treated as 1. A deeper
// requirement protects against a reorg removing a receipt that was already acted on.
func New(pool Database, chain Chain, account string, confirmations uint64) *Tracker {
	return &Tracker{
		pool: pool, chain: chain, account: strings.ToLower(account), confirmations: max(confirmations, 1),
	}
}

// Summary reports what one Poll did.
type Summary struct {
	// Succeeded and Reverted count attempts that were mined during this poll.
	Succeeded, Reverted int
	// Pending counts the attempts still PENDING when the poll ended: waiting for a receipt, for enough
	// confirmations, or whose lookup failed.
	Pending int
}

// Poll asks the node about every PENDING attempt of the account, oldest nonce first, and records the ones that
// were mined. An error on one attempt does not stop the others; the errors are returned together.
func (t *Tracker) Poll(ctx context.Context) (Summary, error) {
	attempts, err := db.New(t.pool).ListPendingAttempts(ctx, t.account)
	if err != nil {
		return Summary{}, fmt.Errorf("list pending attempts: %w", err)
	}
	if len(attempts) == 0 {
		return Summary{}, nil
	}
	head, err := t.chain.BlockNumber(ctx)
	if err != nil {
		return Summary{}, fmt.Errorf("read block number: %w", err)
	}

	var summary Summary
	var errs []error
	for _, attempt := range attempts {
		receipt, err := t.chain.TransactionReceipt(ctx, common.HexToHash(attempt.TxHash))
		switch {
		case errors.Is(err, ethereum.NotFound):
			continue
		case err != nil:
			errs = append(errs, fmt.Errorf("receipt of %s: %w", attempt.TxHash, err))
			continue
		case receipt.BlockNumber == nil || head+1 < receipt.BlockNumber.Uint64()+t.confirmations:
			continue
		}

		if err := t.finish(ctx, attempt, receipt); err != nil {
			errs = append(errs, fmt.Errorf("record %s: %w", attempt.TxHash, err))
			continue
		}
		if receipt.Status == types.ReceiptStatusSuccessful {
			summary.Succeeded++
		} else {
			summary.Reverted++
		}
	}
	remaining, err := db.New(t.pool).ListPendingAttempts(ctx, t.account)
	if err != nil {
		errs = append(errs, fmt.Errorf("count pending attempts: %w", err))
	}
	summary.Pending = len(remaining)
	return summary, errors.Join(errs...)
}

// finish records one mined attempt and its consequences in a single database transaction.
func (t *Tracker) finish(ctx context.Context, attempt db.TxAttempt, receipt *types.Receipt) error {
	status, failed := "SUCCEEDED", false
	if receipt.Status != types.ReceiptStatusSuccessful {
		status, failed = "REVERTED", true
	}

	tx, err := t.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op once committed
	queries := db.New(tx)

	finished, err := queries.FinishAttempt(ctx, db.FinishAttemptParams{
		ID:                attempt.ID,
		Status:            status,
		GasUsed:           pgtype.Int8{Int64: int64(receipt.GasUsed), Valid: true},
		EffectiveGasPrice: pgtype.Numeric{Int: receipt.EffectiveGasPrice, Valid: true},
		BlockNumber:       pgtype.Int8{Int64: receipt.BlockNumber.Int64(), Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // someone else already recorded it
	}
	if err != nil {
		return fmt.Errorf("finish attempt: %w", err)
	}

	if _, err := queries.ReplaceSiblingAttempts(ctx, db.ReplaceSiblingAttemptsParams{
		ID: attempt.ID, RelayerAddress: finished.RelayerAddress, RelayerNonce: finished.RelayerNonce,
	}); err != nil {
		return fmt.Errorf("replace sibling attempts: %w", err)
	}
	if failed {
		reason := fmt.Sprintf("execution reverted in block %s", receipt.BlockNumber)
		if _, err := queries.MarkRequestFailed(ctx, db.MarkRequestFailedParams{
			ID: finished.RequestID, LastError: pgtype.Text{String: reason, Valid: true},
		}); err != nil {
			return fmt.Errorf("mark request failed: %w", err)
		}
	}
	return tx.Commit(ctx)
}
