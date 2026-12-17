package tracker_test

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"os"
	"testing"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jdresdev/gasless-relayer/services/relayer/internal/testdb"
	"github.com/jdresdev/gasless-relayer/services/relayer/internal/tracker"
)

const (
	account = "0x00000000000000000000000000000000000000a1"
	other   = "0x00000000000000000000000000000000000000b2"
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

// fakeChain answers receipt and head queries from maps.
type fakeChain struct {
	head     uint64
	receipts map[common.Hash]*types.Receipt
	failFor  map[common.Hash]error
}

func newChain(head uint64) *fakeChain {
	return &fakeChain{head: head, receipts: map[common.Hash]*types.Receipt{}, failFor: map[common.Hash]error{}}
}

func (c *fakeChain) BlockNumber(context.Context) (uint64, error) { return c.head, nil }

func (c *fakeChain) TransactionReceipt(_ context.Context, hash common.Hash) (*types.Receipt, error) {
	if err := c.failFor[hash]; err != nil {
		return nil, err
	}
	if r, ok := c.receipts[hash]; ok {
		return r, nil
	}
	return nil, ethereum.NotFound
}

func (c *fakeChain) mine(hash common.Hash, status uint64, block int64) {
	c.receipts[hash] = &types.Receipt{
		Status: status, GasUsed: 90_000, EffectiveGasPrice: big.NewInt(2_000_000_000), BlockNumber: big.NewInt(block),
	}
}

func hashOf(n int) common.Hash { return common.BigToHash(big.NewInt(int64(n))) }

// seed empties the tables and stores one SUBMITTED request with the given attempts: nonce[i] for hash hashOf(i+1).
func seed(t *testing.T, owner string, nonces ...int) {
	t.Helper()
	ctx := context.Background()
	for _, sql := range []string{
		`TRUNCATE tx_attempts, relay_requests, relayer_accounts CASCADE`,
		`INSERT INTO sponsorship_policies (id, target, max_gas, signer_budget_wei, target_budget_wei)
			OVERRIDING SYSTEM VALUE VALUES (1, '0x1111111111111111111111111111111111111111', 500000, 1, 1)
			ON CONFLICT DO NOTHING`,
		fmt.Sprintf(`INSERT INTO relayer_accounts (address) VALUES ('%s'), ('%s')`, account, other),
		`INSERT INTO relay_requests (id, status, signer, forwarder_nonce, target, gas, deadline, data, signature, policy_id, reserved_wei)
			VALUES ('00000000-0000-0000-0000-000000000001', 'SUBMITTED', '0x00000000000000000000000000000000000000c3', 0,
				'0x1111111111111111111111111111111111111111', 100000, 4102444800, '\x', decode(repeat('00', 65), 'hex'), 1, 1)`,
	} {
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	for i, nonce := range nonces {
		if _, err := pool.Exec(ctx, `
			INSERT INTO tx_attempts (request_id, relayer_address, relayer_nonce, tx_hash, raw_tx, max_fee_per_gas, max_priority_fee_per_gas)
			VALUES ('00000000-0000-0000-0000-000000000001', $1, $2, $3, '\x01', 100, 10)`,
			owner, nonce, fmt.Sprintf("0x%064x", i+1)); err != nil {
			t.Fatal(err)
		}
	}
}

type attemptRow struct {
	status string
	gas    *int64
	price  *string
	block  *int64
}

func attemptOf(t *testing.T, n int) attemptRow {
	t.Helper()
	var a attemptRow
	err := pool.QueryRow(context.Background(),
		`SELECT status, gas_used, effective_gas_price::text, block_number FROM tx_attempts WHERE tx_hash = $1`,
		fmt.Sprintf("0x%064x", n)).Scan(&a.status, &a.gas, &a.price, &a.block)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func request(t *testing.T) (status string, lastError *string) {
	t.Helper()
	err := pool.QueryRow(context.Background(),
		`SELECT status, last_error FROM relay_requests WHERE id = '00000000-0000-0000-0000-000000000001'`).Scan(&status, &lastError)
	if err != nil {
		t.Fatal(err)
	}
	return status, lastError
}

func poll(t *testing.T, chain *fakeChain, confirmations uint64) tracker.Summary {
	t.Helper()
	summary, err := tracker.New(pool, chain, account, confirmations).Poll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return summary
}

func TestPoll_RecordsASuccessfulExecutionAndLeavesTheRequestSubmitted(t *testing.T) {
	seed(t, account, 0)
	chain := newChain(100)
	chain.mine(hashOf(1), types.ReceiptStatusSuccessful, 98)

	summary := poll(t, chain, 1)

	if summary != (tracker.Summary{Succeeded: 1}) {
		t.Fatalf("summary = %+v, want one succeeded", summary)
	}
	a := attemptOf(t, 1)
	if a.status != "SUCCEEDED" || *a.gas != 90_000 || *a.price != "2000000000" || *a.block != 98 {
		t.Errorf("attempt = %+v, want SUCCEEDED with its receipt data", a)
	}
	if status, _ := request(t); status != "SUBMITTED" {
		t.Errorf("request status = %s, want SUBMITTED: CONFIRMED comes from the indexer", status)
	}
}

func TestPoll_AFailedExecutionMarksTheRequestFailed(t *testing.T) {
	seed(t, account, 0)
	chain := newChain(100)
	chain.mine(hashOf(1), types.ReceiptStatusFailed, 98)

	summary := poll(t, chain, 1)

	if summary != (tracker.Summary{Reverted: 1}) {
		t.Fatalf("summary = %+v, want one reverted", summary)
	}
	if a := attemptOf(t, 1); a.status != "REVERTED" || *a.gas != 90_000 {
		t.Errorf("attempt = %+v, want REVERTED with its gas", a)
	}
	status, lastError := request(t)
	if status != "FAILED" || lastError == nil {
		t.Errorf("request = %s, %v; want FAILED with a reason", status, lastError)
	}
}

func TestPoll_LeavesAnAttemptWithoutReceiptPending(t *testing.T) {
	seed(t, account, 0)

	summary := poll(t, newChain(100), 1)

	if summary != (tracker.Summary{Pending: 1}) {
		t.Fatalf("summary = %+v, want one pending", summary)
	}
	if a := attemptOf(t, 1); a.status != "PENDING" || a.gas != nil {
		t.Errorf("attempt = %+v, want it untouched", a)
	}
}

func TestPoll_WaitsForTheRequiredConfirmations(t *testing.T) {
	seed(t, account, 0)
	chain := newChain(99)
	chain.mine(hashOf(1), types.ReceiptStatusSuccessful, 98) // two blocks so far: 98 and 99

	if summary := poll(t, chain, 3); summary != (tracker.Summary{Pending: 1}) {
		t.Fatalf("with 2 of 3 confirmations: summary = %+v, want pending", summary)
	}
	chain.head = 100 // three blocks now

	if summary := poll(t, chain, 3); summary != (tracker.Summary{Succeeded: 1}) {
		t.Fatalf("with 3 of 3 confirmations: summary = %+v, want succeeded", summary)
	}
}

func TestPoll_ReplacesTheOtherAttemptsOfTheSameNonce(t *testing.T) {
	seed(t, account, 5, 5, 6)
	chain := newChain(100)
	chain.mine(hashOf(2), types.ReceiptStatusSuccessful, 98) // the second attempt of nonce 5 got mined

	summary := poll(t, chain, 1)

	if summary != (tracker.Summary{Succeeded: 1, Pending: 1}) {
		t.Fatalf("summary = %+v, want one succeeded and the nonce 6 attempt pending", summary)
	}
	if a := attemptOf(t, 1); a.status != "REPLACED" {
		t.Errorf("the superseded attempt is %s, want REPLACED", a.status)
	}
	if a := attemptOf(t, 3); a.status != "PENDING" {
		t.Errorf("an attempt of another nonce is %s, want PENDING", a.status)
	}
}

func TestPoll_RecordsAnAttemptOnlyOnce(t *testing.T) {
	seed(t, account, 0)
	chain := newChain(100)
	chain.mine(hashOf(1), types.ReceiptStatusFailed, 98)

	first := poll(t, chain, 1)
	second := poll(t, chain, 1)

	if first.Reverted != 1 || second != (tracker.Summary{}) {
		t.Fatalf("first = %+v, second = %+v; want the second poll to find nothing pending", first, second)
	}
}

func TestPoll_AFailureOnOneAttemptDoesNotStopTheOthers(t *testing.T) {
	seed(t, account, 0, 1)
	chain := newChain(100)
	chain.failFor[hashOf(1)] = errors.New("node unavailable")
	chain.mine(hashOf(2), types.ReceiptStatusSuccessful, 98)

	summary, err := tracker.New(pool, chain, account, 1).Poll(context.Background())

	if err == nil {
		t.Fatal("expected the node error to be reported")
	}
	if summary.Succeeded != 1 || attemptOf(t, 2).status != "SUCCEEDED" {
		t.Errorf("summary = %+v; the healthy attempt should still be recorded", summary)
	}
	if attemptOf(t, 1).status != "PENDING" {
		t.Error("the attempt whose lookup failed must stay pending")
	}
}

func TestPoll_IgnoresAttemptsOfOtherAccounts(t *testing.T) {
	seed(t, other, 0)
	chain := newChain(100)
	chain.mine(hashOf(1), types.ReceiptStatusSuccessful, 98)

	summary := poll(t, chain, 1)

	if summary != (tracker.Summary{}) || attemptOf(t, 1).status != "PENDING" {
		t.Fatalf("summary = %+v, status = %s; want another account's attempt untouched", summary, attemptOf(t, 1).status)
	}
}
