package signer

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/big"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

// Throwaway key, not used anywhere.
const testKey = "4c0883a69102937d6231471b5dbb6204fe5129617082792ae468d01a3f362318"

var sepolia = big.NewInt(11155111)

func wantAddress(t *testing.T) common.Address {
	t.Helper()
	key, err := crypto.HexToECDSA(testKey)
	if err != nil {
		t.Fatal(err)
	}
	return crypto.PubkeyToAddress(key.PublicKey)
}

func dynamicFeeTx(chainID *big.Int) *types.Transaction {
	to := common.HexToAddress("0x000000000000000000000000000000000000dEaD")
	return types.NewTx(&types.DynamicFeeTx{
		ChainID:   chainID,
		Nonce:     7,
		GasTipCap: big.NewInt(1_000_000_000),
		GasFeeCap: big.NewInt(30_000_000_000),
		Gas:       100_000,
		To:        &to,
		Data:      []byte{0xde, 0xad, 0xbe, 0xef},
	})
}

func TestSignTxRecoversToSignerAddress(t *testing.T) {
	for _, hexKey := range []string{testKey, "0x" + testKey} {
		s, err := NewLocalSigner(hexKey, sepolia)
		if err != nil {
			t.Fatalf("NewLocalSigner() error = %v", err)
		}
		if s.Address() != wantAddress(t) {
			t.Fatalf("Address() = %s, want %s", s.Address(), wantAddress(t))
		}

		tx := dynamicFeeTx(sepolia)
		signed, err := s.SignTx(context.Background(), tx)
		if err != nil {
			t.Fatalf("SignTx() error = %v", err)
		}
		got, err := types.Sender(types.NewLondonSigner(sepolia), signed)
		if err != nil {
			t.Fatalf("Sender() error = %v", err)
		}
		if got != s.Address() {
			t.Errorf("recovered sender = %s, want %s", got, s.Address())
		}
		if signed.ChainId().Cmp(sepolia) != 0 {
			t.Errorf("signed chain id = %s, want %s", signed.ChainId(), sepolia)
		}
		if signed.Nonce() != tx.Nonce() || signed.Gas() != tx.Gas() || *signed.To() != *tx.To() {
			t.Error("signed transaction fields differ from the input")
		}
		if v, _, _ := tx.RawSignatureValues(); v.Sign() != 0 {
			t.Error("SignTx() modified the input transaction")
		}
	}
}

func TestSignTxSenderDependsOnChainID(t *testing.T) {
	s, err := NewLocalSigner(testKey, sepolia)
	if err != nil {
		t.Fatal(err)
	}
	signed, err := s.SignTx(context.Background(), dynamicFeeTx(sepolia))
	if err != nil {
		t.Fatal(err)
	}
	// Recovering with another chain id must not yield the signer address.
	if got, err := types.Sender(types.NewLondonSigner(big.NewInt(1)), signed); err == nil && got == s.Address() {
		t.Error("signature is valid for a different chain id")
	}
}

func TestSignTxRejects(t *testing.T) {
	s, err := NewLocalSigner(testKey, sepolia)
	if err != nil {
		t.Fatal(err)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()

	tests := []struct {
		name string
		ctx  context.Context
		tx   *types.Transaction
	}{
		{"legacy transaction", context.Background(), types.NewTx(&types.LegacyTx{Nonce: 1, Gas: 21000, GasPrice: big.NewInt(1)})},
		{"other chain id", context.Background(), dynamicFeeTx(big.NewInt(1))},
		{"cancelled context", cancelled, dynamicFeeTx(sepolia)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := s.SignTx(tt.ctx, tt.tx); err == nil {
				t.Fatal("SignTx() error = nil, want error")
			}
		})
	}
}

func TestSignTxZeroValue(t *testing.T) {
	var s LocalSigner
	if _, err := s.SignTx(context.Background(), dynamicFeeTx(sepolia)); err == nil {
		t.Fatal("SignTx() on zero value: error = nil, want error")
	}
}

func TestNewLocalSignerInvalid(t *testing.T) {
	zero := strings.Repeat("00", 32)
	tests := []struct {
		name    string
		key     string
		chainID *big.Int
	}{
		{"empty key", "", sepolia},
		{"not hex", strings.Repeat("zz", 32), sepolia},
		{"wrong length", "abcd", sepolia},
		{"zero key", zero, sepolia},
		{"nil chain id", testKey, nil},
		{"zero chain id", testKey, big.NewInt(0)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewLocalSigner(tt.key, tt.chainID)
			if err == nil {
				t.Fatal("NewLocalSigner() error = nil, want error")
			}
			if tt.key != "" && strings.Contains(err.Error(), tt.key) {
				t.Errorf("error %q leaks the key", err)
			}
		})
	}
}

func TestPrivateKeyIsNotExposed(t *testing.T) {
	s, err := NewLocalSigner(testKey, sepolia)
	if err != nil {
		t.Fatal(err)
	}
	js, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var logs strings.Builder
	slog.New(slog.NewJSONHandler(&logs, nil)).Info("signer", slog.Any("signer", s), slog.Any("ptr", &s))

	outputs := map[string]string{
		"%v":       fmt.Sprintf("%v", s),
		"%+v":      fmt.Sprintf("%+v", s),
		"%#v":      fmt.Sprintf("%#v", s),
		"%s":       fmt.Sprintf("[%s]", s),
		"%v ptr":   fmt.Sprintf("%v", &s),
		"%+v ptr":  fmt.Sprintf("%+v", &s),
		"%#v ptr":  fmt.Sprintf("%#v", &s),
		"%v iface": fmt.Sprintf("%v", Signer(s)),
		"json":     string(js),
		"slog":     logs.String(),
	}

	d := new(big.Int).SetBytes(common.FromHex(testKey))
	secrets := []string{testKey, d.String(), fmt.Sprintf("%x", d.Bytes())}
	for name, out := range outputs {
		for _, secret := range secrets {
			if strings.Contains(strings.ToLower(out), secret) {
				t.Errorf("%s output leaks the private key: %s", name, out)
			}
		}
		if !strings.Contains(out, s.Address().Hex()) && name != "slog" {
			t.Errorf("%s output = %q, want it to contain the address", name, out)
		}
	}
}
