// Package signer abstracts transaction signing so the relayer does not depend
// on where the key lives. LocalSigner holds the key in memory; a KMS-backed
// implementation can satisfy the same interface later.
package signer

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"strings"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

// Signer signs transactions on behalf of one relayer account.
type Signer interface {
	// Address returns the account that signs.
	Address() common.Address
	// SignTx returns tx signed by the account. It does not modify tx.
	SignTx(ctx context.Context, tx *types.Transaction) (*types.Transaction, error)
}

// LocalSigner signs with a private key held in memory.
//
// The key is unexported and every formatting path (fmt verbs, JSON, slog) is
// redacted, so the key cannot leak through logs or error messages.
type LocalSigner struct {
	key     *ecdsa.PrivateKey
	address common.Address
	signer  types.Signer
}

var _ Signer = LocalSigner{}

// NewLocalSigner builds a LocalSigner from a hex-encoded secp256k1 key (with
// or without a 0x prefix) that signs for chainID. Errors never include the key.
func NewLocalSigner(hexKey string, chainID *big.Int) (LocalSigner, error) {
	if chainID == nil || chainID.Sign() <= 0 {
		return LocalSigner{}, errors.New("signer: chain id must be positive")
	}
	key, err := crypto.HexToECDSA(strings.TrimPrefix(hexKey, "0x"))
	if err != nil {
		return LocalSigner{}, errors.New("signer: invalid private key")
	}
	return LocalSigner{
		key:     key,
		address: crypto.PubkeyToAddress(key.PublicKey),
		signer:  types.NewLondonSigner(chainID),
	}, nil
}

// Address returns the account derived from the key.
func (s LocalSigner) Address() common.Address { return s.address }

// SignTx signs an EIP-1559 (dynamic fee) transaction. It rejects other
// transaction types and transactions for a different chain.
func (s LocalSigner) SignTx(ctx context.Context, tx *types.Transaction) (*types.Transaction, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.key == nil {
		return nil, errors.New("signer: not initialised")
	}
	if tx.Type() != types.DynamicFeeTxType {
		return nil, fmt.Errorf("signer: unsupported transaction type %d, want EIP-1559", tx.Type())
	}
	if want := s.signer.ChainID(); tx.ChainId().Cmp(want) != 0 {
		return nil, fmt.Errorf("signer: transaction chain id %s does not match signer chain id %s", tx.ChainId(), want)
	}
	signed, err := types.SignTx(tx, s.signer, s.key)
	if err != nil {
		return nil, fmt.Errorf("signer: sign transaction: %w", err)
	}
	return signed, nil
}

const redacted = "LocalSigner{address: %s, key: [REDACTED]}"

// String implements fmt.Stringer.
func (s LocalSigner) String() string { return fmt.Sprintf(redacted, s.address) }

// GoString implements fmt.GoStringer, used by %#v.
func (s LocalSigner) GoString() string { return s.String() }

// MarshalJSON implements json.Marshaler.
func (s LocalSigner) MarshalJSON() ([]byte, error) {
	return []byte(`{"address":"` + s.address.Hex() + `","key":"[REDACTED]"}`), nil
}

// LogValue implements slog.LogValuer.
func (s LocalSigner) LogValue() slog.Value { return slog.StringValue(s.String()) }
