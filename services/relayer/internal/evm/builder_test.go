package evm_test

import (
	"context"
	"errors"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/jdresdev/gasless-relayer/services/relayer/internal/db"
	"github.com/jdresdev/gasless-relayer/services/relayer/internal/evm"
	"github.com/jdresdev/gasless-relayer/services/relayer/internal/evm/forwarder"
)

var (
	chainID      = big.NewInt(11155111)
	forwarderAdr = common.HexToAddress("0x00000000000000000000000000000000000000f0")
	relayerAdr   = common.HexToAddress("0x00000000000000000000000000000000000000a1")
	gwei         = big.NewInt(1_000_000_000)
)

// fakeClient answers the three node calls with fixed values and records the estimation request.
type fakeClient struct {
	estimate    uint64
	estimateErr error
	tip         *big.Int
	baseFee     *big.Int
	gotCall     ethereum.CallMsg
}

func (f *fakeClient) EstimateGas(_ context.Context, msg ethereum.CallMsg) (uint64, error) {
	f.gotCall = msg
	return f.estimate, f.estimateErr
}

func (f *fakeClient) SuggestGasTipCap(context.Context) (*big.Int, error) { return f.tip, nil }

func (f *fakeClient) HeaderByNumber(context.Context, *big.Int) (*types.Header, error) {
	return &types.Header{BaseFee: f.baseFee}, nil
}

func newClient() *fakeClient {
	return &fakeClient{estimate: 100_000, tip: gwei, baseFee: new(big.Int).Mul(big.NewInt(10), gwei)}
}

func newConfig() evm.Config {
	return evm.Config{
		ChainID:          chainID,
		Forwarder:        forwarderAdr,
		Relayer:          relayerAdr,
		GasBufferPercent: 10,
		MinTip:           gwei,
		MaxFeePerGas:     new(big.Int).Mul(big.NewInt(100), gwei),
	}
}

func newRequest() db.RelayRequest {
	return db.RelayRequest{
		Signer:    "0x1111111111111111111111111111111111111111",
		Target:    "0x2222222222222222222222222222222222222222",
		Value:     pgtype.Numeric{Int: big.NewInt(0), Valid: true},
		Gas:       150_000,
		Deadline:  4_102_444_800,
		Data:      []byte{0xde, 0xad, 0xbe, 0xef},
		Signature: make([]byte, 65),
	}
}

func build(t *testing.T, client *fakeClient, cfg evm.Config, req db.RelayRequest) (*types.Transaction, error) {
	t.Helper()
	b, err := evm.NewBuilder(client, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return b.BuildExecute(context.Background(), req, 7)
}

func TestBuildExecute_EncodesTheRequestAsExecuteCalldata(t *testing.T) {
	req := newRequest()
	tx, err := build(t, newClient(), newConfig(), req)
	if err != nil {
		t.Fatal(err)
	}

	abi := forwarder.NewGaslessForwarder().GetABI()
	method := abi.Methods["execute"]
	if got := tx.Data()[:4]; string(got) != string(method.ID) {
		t.Fatalf("selector = %x, want %x", got, method.ID)
	}
	args, err := method.Inputs.Unpack(tx.Data()[4:])
	if err != nil {
		t.Fatal(err)
	}
	got := args[0].(struct {
		From      common.Address `json:"from"`
		To        common.Address `json:"to"`
		Value     *big.Int       `json:"value"`
		Gas       *big.Int       `json:"gas"`
		Deadline  *big.Int       `json:"deadline"`
		Data      []byte         `json:"data"`
		Signature []byte         `json:"signature"`
	})
	if got.From != common.HexToAddress(req.Signer) || got.To != common.HexToAddress(req.Target) {
		t.Errorf("from/to = %s/%s", got.From, got.To)
	}
	if got.Value.Sign() != 0 || got.Gas.Int64() != req.Gas || got.Deadline.Int64() != req.Deadline {
		t.Errorf("value/gas/deadline = %s/%s/%s", got.Value, got.Gas, got.Deadline)
	}
	if string(got.Data) != string(req.Data) || len(got.Signature) != 65 {
		t.Errorf("data/signature were not carried over")
	}
}

func TestBuildExecute_SetsTheTransactionFields(t *testing.T) {
	client := newClient()
	tx, err := build(t, client, newConfig(), newRequest())
	if err != nil {
		t.Fatal(err)
	}

	if tx.Type() != types.DynamicFeeTxType || tx.ChainId().Cmp(chainID) != 0 {
		t.Errorf("type = %d, chain id = %s", tx.Type(), tx.ChainId())
	}
	if tx.Nonce() != 7 || *tx.To() != forwarderAdr || tx.Value().Sign() != 0 {
		t.Errorf("nonce/to/value = %d/%s/%s", tx.Nonce(), tx.To(), tx.Value())
	}
	if client.gotCall.From != relayerAdr || client.gotCall.To == nil || *client.gotCall.To != forwarderAdr {
		t.Errorf("gas was estimated for %+v, want the relayer calling the forwarder", client.gotCall)
	}
	if string(client.gotCall.Data) != string(tx.Data()) {
		t.Error("gas was estimated for different calldata than the transaction carries")
	}
}

func TestBuildExecute_AddsTheGasBuffer(t *testing.T) {
	for _, tt := range []struct {
		percent uint64
		want    uint64
	}{{0, 100_000}, {10, 110_000}, {25, 125_000}} {
		cfg := newConfig()
		cfg.GasBufferPercent = tt.percent

		tx, err := build(t, newClient(), cfg, newRequest())
		if err != nil {
			t.Fatal(err)
		}
		if tx.Gas() != tt.want {
			t.Errorf("buffer %d%%: gas = %d, want %d", tt.percent, tx.Gas(), tt.want)
		}
	}
}

func TestBuildExecute_Fees(t *testing.T) {
	tests := []struct {
		name        string
		baseFee     int64 // gwei
		suggestedMW int64 // suggested tip, in milli-gwei
		wantTipMW   int64
		wantMaxMW   int64
	}{
		{name: "suggested tip above the minimum", baseFee: 10, suggestedMW: 3_000, wantTipMW: 3_000, wantMaxMW: 23_000},
		{name: "minimum tip wins over a lower suggestion", baseFee: 10, suggestedMW: 100, wantTipMW: 1_000, wantMaxMW: 21_000},
		{name: "max fee leaves room for the base fee to double", baseFee: 50, suggestedMW: 1_000, wantTipMW: 1_000, wantMaxMW: 101_000},
	}
	milli := big.NewInt(1_000_000)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := newClient()
			client.baseFee = new(big.Int).Mul(big.NewInt(tt.baseFee), gwei)
			client.tip = new(big.Int).Mul(big.NewInt(tt.suggestedMW), milli)
			cfg := newConfig()
			cfg.MaxFeePerGas = new(big.Int).Mul(big.NewInt(1_000), gwei)

			tx, err := build(t, client, cfg, newRequest())
			if err != nil {
				t.Fatal(err)
			}

			if want := new(big.Int).Mul(big.NewInt(tt.wantTipMW), milli); tx.GasTipCap().Cmp(want) != 0 {
				t.Errorf("tip = %s, want %s", tx.GasTipCap(), want)
			}
			if want := new(big.Int).Mul(big.NewInt(tt.wantMaxMW), milli); tx.GasFeeCap().Cmp(want) != 0 {
				t.Errorf("max fee = %s, want %s", tx.GasFeeCap(), want)
			}
		})
	}
}

func TestBuildExecute_RefusesFeesAboveTheCeiling(t *testing.T) {
	client := newClient()
	client.baseFee = new(big.Int).Mul(big.NewInt(60), gwei) // max fee 121 gwei, ceiling is 100

	tx, err := build(t, client, newConfig(), newRequest())

	if !errors.Is(err, evm.ErrFeeTooHigh) || tx != nil {
		t.Fatalf("tx = %v, err = %v; want ErrFeeTooHigh and no transaction", tx, err)
	}
}

func TestBuildExecute_FailsWhenTheEstimationFails(t *testing.T) {
	client := newClient()
	client.estimateErr = errors.New("execution reverted")

	tx, err := build(t, client, newConfig(), newRequest())

	if err == nil || tx != nil {
		t.Fatalf("tx = %v, err = %v; want an error and no transaction", tx, err)
	}
	if !errors.Is(err, client.estimateErr) {
		t.Errorf("the estimation error was not wrapped: %v", err)
	}
}

func TestBuildExecute_FailsOnAChainWithoutBaseFee(t *testing.T) {
	client := newClient()
	client.baseFee = nil

	if _, err := build(t, client, newConfig(), newRequest()); err == nil {
		t.Fatal("expected an error for a header without base fee")
	}
}

func TestBuildExecute_RejectsMalformedRequests(t *testing.T) {
	for name, mutate := range map[string]func(*db.RelayRequest){
		"bad signer":       func(r *db.RelayRequest) { r.Signer = "not-an-address" },
		"bad target":       func(r *db.RelayRequest) { r.Target = "0x12" },
		"null value":       func(r *db.RelayRequest) { r.Value = pgtype.Numeric{} },
		"fractional value": func(r *db.RelayRequest) { r.Value = pgtype.Numeric{Int: big.NewInt(5), Exp: -1, Valid: true} },
		"negative value":   func(r *db.RelayRequest) { r.Value = pgtype.Numeric{Int: big.NewInt(-1), Valid: true} },
		"not-a-number":     func(r *db.RelayRequest) { r.Value = pgtype.Numeric{NaN: true, Valid: true} },
	} {
		t.Run(name, func(t *testing.T) {
			req := newRequest()
			mutate(&req)

			if _, err := build(t, newClient(), newConfig(), req); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestBuildExecute_ReadsValuesStoredWithAnExponent(t *testing.T) {
	req := newRequest()
	req.Value = pgtype.Numeric{Int: big.NewInt(5), Exp: 3, Valid: true} // 5000

	tx, err := build(t, newClient(), newConfig(), req)
	if err != nil {
		t.Fatal(err)
	}
	if tx.Value().Int64() != 5_000 {
		t.Fatalf("value = %s, want 5000", tx.Value())
	}
}

func TestNewBuilder_ValidatesTheConfig(t *testing.T) {
	for name, mutate := range map[string]func(*evm.Config){
		"no chain id":    func(c *evm.Config) { c.ChainID = nil },
		"no forwarder":   func(c *evm.Config) { c.Forwarder = common.Address{} },
		"no relayer":     func(c *evm.Config) { c.Relayer = common.Address{} },
		"negative tip":   func(c *evm.Config) { c.MinTip = big.NewInt(-1) },
		"no fee ceiling": func(c *evm.Config) { c.MaxFeePerGas = nil },
	} {
		t.Run(name, func(t *testing.T) {
			cfg := newConfig()
			mutate(&cfg)

			if _, err := evm.NewBuilder(newClient(), cfg); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
	if _, err := evm.NewBuilder(nil, newConfig()); err == nil {
		t.Fatal("expected an error for a nil client")
	}
}
