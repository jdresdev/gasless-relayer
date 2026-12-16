package submitter_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math/big"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jdresdev/gasless-relayer/services/relayer/internal/accounts"
	"github.com/jdresdev/gasless-relayer/services/relayer/internal/db"
	"github.com/jdresdev/gasless-relayer/services/relayer/internal/evm"
	"github.com/jdresdev/gasless-relayer/services/relayer/internal/queue"
	"github.com/jdresdev/gasless-relayer/services/relayer/internal/signer"
	"github.com/jdresdev/gasless-relayer/services/relayer/internal/submitter"
	"github.com/jdresdev/gasless-relayer/services/relayer/internal/testdb"
)

const (
	owner = "worker-a"
	// Throwaway key, only used in these tests.
	testKey = "4c0883a69102937d6231471b5dbb6204fe5129617082792ae468d01a3f362318"
)

var (
	pool     *pgxpool.Pool
	chainID  = big.NewInt(11155111)
	gwei     = big.NewInt(1_000_000_000)
	forwader = common.HexToAddress("0x00000000000000000000000000000000000000f0")
)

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

// fakeNode answers the builder's node calls.
type fakeNode struct{ estimateErr error }

func (f fakeNode) EstimateGas(context.Context, ethereum.CallMsg) (uint64, error) {
	return 100_000, f.estimateErr
}
func (fakeNode) SuggestGasTipCap(context.Context) (*big.Int, error) { return gwei, nil }
func (fakeNode) HeaderByNumber(context.Context, *big.Int) (*types.Header, error) {
	return &types.Header{BaseFee: new(big.Int).Mul(big.NewInt(10), gwei)}, nil
}

// recorder is a Broadcaster that keeps what it was sent and can be told to fail.
type recorder struct {
	mu     sync.Mutex
	sent   [][]byte
	err    error
	onSend func(raw []byte)
}

func (r *recorder) Broadcast(_ context.Context, raw []byte) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.onSend != nil {
		r.onSend(raw)
	}
	if r.err != nil {
		return r.err
	}
	r.sent = append(r.sent, raw)
	return nil
}

// brokenSigner fails to sign.
type brokenSigner struct{ signer.Signer }

func (brokenSigner) SignTx(context.Context, *types.Transaction) (*types.Transaction, error) {
	return nil, errors.New("signer unavailable")
}

type env struct {
	signer signer.Signer
	prep   *evm.Builder
	rec    *recorder
	sub    *submitter.Submitter
}

// setup empties the database, registers and leases the account of testKey for owner and builds a submitter.
func setup(t *testing.T) env {
	t.Helper()
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `TRUNCATE tx_attempts, relay_requests, relayer_accounts CASCADE`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO sponsorship_policies (id, target, max_gas, signer_budget_wei, target_budget_wei)
		OVERRIDING SYSTEM VALUE VALUES (1, '0x1111111111111111111111111111111111111111', 500000, 1, 1)
		ON CONFLICT DO NOTHING`); err != nil {
		t.Fatal(err)
	}

	s, err := signer.NewLocalSigner(testKey, chainID)
	if err != nil {
		t.Fatal(err)
	}
	store := accounts.New(pool)
	if err := store.Register(ctx, s.Address().Hex()); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Lease(ctx, owner, time.Minute); err != nil {
		t.Fatal(err)
	}

	builder, err := evm.NewBuilder(fakeNode{}, evm.Config{
		ChainID: chainID, Forwarder: forwader, Relayer: s.Address(), GasBufferPercent: 10,
		MinTip: gwei, MaxFeePerGas: new(big.Int).Mul(big.NewInt(100), gwei),
	})
	if err != nil {
		t.Fatal(err)
	}
	rec := &recorder{}
	return env{signer: s, prep: builder, rec: rec, sub: submitter.New(pool, builder, s, rec, owner)}
}

// claim enqueues n requests and claims them for who.
func claim(t *testing.T, n int, who string) []db.RelayRequest {
	t.Helper()
	for i := range n {
		if _, err := pool.Exec(context.Background(), `
			INSERT INTO relay_requests
				(signer, forwarder_nonce, target, gas, deadline, data, signature, policy_id, reserved_wei, created_at)
			VALUES ($1, 0, '0x1111111111111111111111111111111111111111', 100000, 4102444800, '\x',
				decode(repeat('00', 65), 'hex'), 1, 1, now() - make_interval(secs => $2::double precision))`,
			fmt.Sprintf("0x%040x", i+1), float64(n-i)); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := queue.New(pool).Claim(context.Background(), who, int32(n), time.Minute)
	if err != nil || len(rows) != n {
		t.Fatalf("claimed %d rows, err = %v", len(rows), err)
	}
	return rows
}

type attempt struct {
	nonce  int64
	hash   string
	raw    []byte
	status string
	sent   bool
}

func attempts(t *testing.T) []attempt {
	t.Helper()
	rows, err := pool.Query(context.Background(),
		`SELECT relayer_nonce, tx_hash, raw_tx, status, sent_at IS NOT NULL FROM tx_attempts ORDER BY relayer_nonce, id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []attempt
	for rows.Next() {
		var a attempt
		if err := rows.Scan(&a.nonce, &a.hash, &a.raw, &a.status, &a.sent); err != nil {
			t.Fatal(err)
		}
		out = append(out, a)
	}
	return out
}

func requestStatus(t *testing.T, id [16]byte) string {
	t.Helper()
	var status string
	if err := pool.QueryRow(context.Background(), `SELECT status FROM relay_requests WHERE id = $1`, id).Scan(&status); err != nil {
		t.Fatal(err)
	}
	return status
}

func nextNonce(t *testing.T) int64 {
	t.Helper()
	var n int64
	if err := pool.QueryRow(context.Background(), `SELECT next_nonce FROM relayer_accounts`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestSubmit_StoresThenBroadcastsTheSameBytes(t *testing.T) {
	e := setup(t)
	req := claim(t, 1, owner)[0]
	// The attempt must already be committed, and visible to other connections, when the broadcast happens.
	var storedBeforeSend bool
	e.rec.onSend = func(raw []byte) {
		var n int
		_ = pool.QueryRow(context.Background(), `SELECT count(*) FROM tx_attempts WHERE raw_tx = $1`, raw).Scan(&n)
		storedBeforeSend = n == 1
	}

	res, err := e.sub.Submit(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}

	if !storedBeforeSend {
		t.Error("the transaction was broadcast before it was committed")
	}
	got := attempts(t)
	if len(got) != 1 || got[0].nonce != 0 || got[0].status != "PENDING" || !got[0].sent {
		t.Fatalf("attempts = %+v, want one PENDING, sent attempt with nonce 0", got)
	}
	if got[0].hash != strings.ToLower(res.TxHash.Hex()) || len(e.rec.sent) != 1 || !bytes.Equal(e.rec.sent[0], got[0].raw) {
		t.Error("the broadcast bytes or the hash differ from what was stored")
	}
	if s := requestStatus(t, req.ID.Bytes); s != "SUBMITTED" {
		t.Errorf("request status = %s, want SUBMITTED", s)
	}
}

func TestSubmit_AssignsConsecutiveNonces(t *testing.T) {
	e := setup(t)
	for _, req := range claim(t, 3, owner) {
		if _, err := e.sub.Submit(context.Background(), req); err != nil {
			t.Fatal(err)
		}
	}

	got := attempts(t)
	if len(got) != 3 || got[0].nonce != 0 || got[1].nonce != 1 || got[2].nonce != 2 {
		t.Fatalf("nonces = %+v, want 0, 1, 2", got)
	}
}

// A crash between the commit and the broadcast must not lose the transaction: after a restart Recover sends the
// stored bytes.
func TestRecover_SendsAStoredTransactionAfterACrash(t *testing.T) {
	e := setup(t)
	req := claim(t, 1, owner)[0]
	e.rec.err = errors.New("process died")

	_, err := e.sub.Submit(context.Background(), req)
	if !errors.Is(err, submitter.ErrBroadcast) {
		t.Fatalf("submit error = %v, want ErrBroadcast", err)
	}
	stored := attempts(t)
	if len(stored) != 1 || stored[0].sent || requestStatus(t, req.ID.Bytes) != "SUBMITTED" {
		t.Fatalf("after the crash: attempts = %+v, the transaction must be stored and unsent", stored)
	}

	restarted := &recorder{}
	sent, err := submitter.New(pool, e.prep, e.signer, restarted, owner).Recover(context.Background())
	if err != nil || sent != 1 {
		t.Fatalf("recover sent %d, err = %v; want 1", sent, err)
	}

	if len(restarted.sent) != 1 || !bytes.Equal(restarted.sent[0], stored[0].raw) {
		t.Fatal("recover did not send the exact stored bytes")
	}
	if after := attempts(t); !after[0].sent {
		t.Error("the attempt was not marked as sent")
	}
}

func TestRecover_SendsPendingAttemptsInNonceOrderAndSkipsTheRest(t *testing.T) {
	e := setup(t)
	for _, req := range claim(t, 3, owner) {
		if _, err := e.sub.Submit(context.Background(), req); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(context.Background(),
		`UPDATE tx_attempts SET status = 'SUCCEEDED', gas_used = 1, effective_gas_price = 1, block_number = 1 WHERE relayer_nonce = 0`); err != nil {
		t.Fatal(err)
	}
	stored := attempts(t)
	restarted := &recorder{}

	sent, err := submitter.New(pool, e.prep, e.signer, restarted, owner).Recover(context.Background())

	if err != nil || sent != 2 {
		t.Fatalf("sent %d, err = %v; want 2", sent, err)
	}
	if !bytes.Equal(restarted.sent[0], stored[1].raw) || !bytes.Equal(restarted.sent[1], stored[2].raw) {
		t.Error("attempts were not sent in nonce order, or a mined attempt was sent")
	}
}

func TestRecover_SkipsAttemptsWhoseNonceIsAlreadyUsed(t *testing.T) {
	e := setup(t)
	req := claim(t, 1, owner)[0]
	if _, err := e.sub.Submit(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	failing := &recorder{err: submitter.ErrNonceTooLow}

	sent, err := submitter.New(pool, e.prep, e.signer, failing, owner).Recover(context.Background())

	if err != nil || sent != 0 {
		t.Fatalf("sent %d, err = %v; want no error and nothing sent", sent, err)
	}
}

func TestSubmit_RollsBackTheNonceWhenSigningFails(t *testing.T) {
	e := setup(t)
	req := claim(t, 1, owner)[0]
	sub := submitter.New(pool, e.prep, brokenSigner{e.signer}, e.rec, owner)

	if _, err := sub.Submit(context.Background(), req); err == nil {
		t.Fatal("expected an error")
	}

	if n := nextNonce(t); n != 0 {
		t.Errorf("next_nonce = %d, the failed submit burned a nonce", n)
	}
	if len(attempts(t)) != 0 || len(e.rec.sent) != 0 || requestStatus(t, req.ID.Bytes) != "CLAIMED" {
		t.Error("a failed submit left state behind")
	}
}

func TestSubmit_RejectsARequestClaimedByAnotherWorker(t *testing.T) {
	e := setup(t)
	req := claim(t, 1, "worker-b")[0]

	_, err := e.sub.Submit(context.Background(), req)

	if !errors.Is(err, submitter.ErrNotClaimed) {
		t.Fatalf("error = %v, want ErrNotClaimed", err)
	}
	if n := nextNonce(t); n != 0 || len(attempts(t)) != 0 || len(e.rec.sent) != 0 {
		t.Errorf("next_nonce = %d, attempts = %d, sent = %d; want nothing stored or sent", n, len(attempts(t)), len(e.rec.sent))
	}
}

func TestSubmit_StoresNothingWhenTheGasEstimateFails(t *testing.T) {
	e := setup(t)
	req := claim(t, 1, owner)[0]
	builder, err := evm.NewBuilder(fakeNode{estimateErr: errors.New("execution reverted")}, evm.Config{
		ChainID: chainID, Forwarder: forwader, Relayer: e.signer.Address(), MinTip: gwei,
		MaxFeePerGas: new(big.Int).Mul(big.NewInt(100), gwei),
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = submitter.New(pool, builder, e.signer, e.rec, owner).Submit(context.Background(), req)

	if err == nil || nextNonce(t) != 0 || len(attempts(t)) != 0 || len(e.rec.sent) != 0 {
		t.Fatalf("err = %v; want an error with no nonce used, nothing stored and nothing sent", err)
	}
}
