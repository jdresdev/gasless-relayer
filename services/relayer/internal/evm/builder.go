// Package evm builds the transactions the relayer sends to the forwarder. It does not sign or broadcast them.
package evm

import (
	"context"
	"errors"
	"fmt"
	"math/big"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/jdresdev/gasless-relayer/services/relayer/internal/db"
	"github.com/jdresdev/gasless-relayer/services/relayer/internal/evm/forwarder"
)

// ErrFeeTooHigh means the fee needed to get the transaction included exceeds the configured ceiling.
var ErrFeeTooHigh = errors.New("fee per gas above the configured ceiling")

// Client is the part of a node client the builder needs. *ethclient.Client implements it.
type Client interface {
	EstimateGas(ctx context.Context, msg ethereum.CallMsg) (uint64, error)
	SuggestGasTipCap(ctx context.Context) (*big.Int, error)
	HeaderByNumber(ctx context.Context, number *big.Int) (*types.Header, error)
}

// Config holds the settings of a Builder.
type Config struct {
	ChainID   *big.Int
	Forwarder common.Address
	// Relayer is the account that will send the transaction; it is the sender of the gas estimation.
	Relayer common.Address
	// GasBufferPercent is added on top of the estimated gas, to absorb small differences between the
	// estimation and the execution.
	GasBufferPercent uint64
	// MinTip is the lowest max priority fee per gas the relayer offers.
	MinTip *big.Int
	// MaxFeePerGas is the ceiling for the max fee per gas; a transaction that would need more is not built.
	MaxFeePerGas *big.Int
}

// Builder turns stored requests into unsigned EIP-1559 transactions that call Forwarder.execute.
type Builder struct {
	client    Client
	cfg       Config
	forwarder *forwarder.GaslessForwarder
}

// NewBuilder validates cfg and returns a Builder.
func NewBuilder(client Client, cfg Config) (*Builder, error) {
	switch {
	case client == nil:
		return nil, errors.New("evm builder: nil client")
	case cfg.ChainID == nil || cfg.ChainID.Sign() <= 0:
		return nil, errors.New("evm builder: chain id must be positive")
	case cfg.Forwarder == (common.Address{}):
		return nil, errors.New("evm builder: forwarder address is required")
	case cfg.Relayer == (common.Address{}):
		return nil, errors.New("evm builder: relayer address is required")
	case cfg.MinTip == nil || cfg.MinTip.Sign() < 0:
		return nil, errors.New("evm builder: min tip must not be negative")
	case cfg.MaxFeePerGas == nil || cfg.MaxFeePerGas.Sign() <= 0:
		return nil, errors.New("evm builder: max fee per gas ceiling must be positive")
	}
	return &Builder{client: client, cfg: cfg, forwarder: forwarder.NewGaslessForwarder()}, nil
}

// Prepared is an execute transaction that only lacks its nonce. Preparing needs the node (gas estimate, fees)
// while the nonce comes from the database, so the two steps are separate: the caller can talk to the node
// first and then keep its database transaction short.
type Prepared struct {
	tx types.DynamicFeeTx
}

// WithNonce returns the unsigned transaction with the given relayer nonce. It can be called many times.
func (p *Prepared) WithNonce(nonce uint64) *types.Transaction {
	tx := p.tx
	tx.Nonce = nonce
	return types.NewTx(&tx)
}

// Prepare builds the execute transaction for req without a nonce. It fails, without building anything, when
// the gas estimation fails (for example because the request would revert) or when the fee ceiling is
// exceeded.
func (b *Builder) Prepare(ctx context.Context, req db.RelayRequest) (*Prepared, error) {
	data, err := forwardRequest(req)
	if err != nil {
		return nil, err
	}
	calldata, err := b.forwarder.TryPackExecute(data)
	if err != nil {
		return nil, fmt.Errorf("pack execute: %w", err)
	}

	gas, err := b.client.EstimateGas(ctx, ethereum.CallMsg{
		From: b.cfg.Relayer, To: &b.cfg.Forwarder, Value: data.Value, Data: calldata,
	})
	if err != nil {
		return nil, fmt.Errorf("estimate gas for execute: %w", err)
	}
	gas += gas * b.cfg.GasBufferPercent / 100

	tip, maxFee, err := b.fees(ctx)
	if err != nil {
		return nil, err
	}

	return &Prepared{tx: types.DynamicFeeTx{
		ChainID:   b.cfg.ChainID,
		GasTipCap: tip,
		GasFeeCap: maxFee,
		Gas:       gas,
		To:        &b.cfg.Forwarder,
		Value:     data.Value,
		Data:      calldata,
	}}, nil
}

// BuildExecute returns the unsigned transaction that submits req through the forwarder with the given relayer
// nonce. It is Prepare followed by WithNonce.
func (b *Builder) BuildExecute(ctx context.Context, req db.RelayRequest, nonce uint64) (*types.Transaction, error) {
	prepared, err := b.Prepare(ctx, req)
	if err != nil {
		return nil, err
	}
	return prepared.WithNonce(nonce), nil
}

// fees returns the max priority fee and max fee per gas: the tip is the node's suggestion but never below
// MinTip, and the max fee is twice the current base fee plus the tip, so the transaction stays valid if the
// base fee rises while it waits.
func (b *Builder) fees(ctx context.Context) (tip, maxFee *big.Int, err error) {
	header, err := b.client.HeaderByNumber(ctx, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("read latest header: %w", err)
	}
	if header.BaseFee == nil {
		return nil, nil, errors.New("latest header has no base fee: the chain does not support EIP-1559")
	}
	suggested, err := b.client.SuggestGasTipCap(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("suggest gas tip: %w", err)
	}

	tip = new(big.Int).Set(suggested)
	if tip.Cmp(b.cfg.MinTip) < 0 {
		tip.Set(b.cfg.MinTip)
	}
	maxFee = new(big.Int).Mul(header.BaseFee, big.NewInt(2))
	maxFee.Add(maxFee, tip)

	if maxFee.Cmp(b.cfg.MaxFeePerGas) > 0 {
		return nil, nil, fmt.Errorf("%w: need %s wei, ceiling is %s wei", ErrFeeTooHigh, maxFee, b.cfg.MaxFeePerGas)
	}
	return tip, maxFee, nil
}

// forwardRequest converts a stored request into the forwarder's ForwardRequestData.
func forwardRequest(req db.RelayRequest) (forwarder.ERC2771ForwarderForwardRequestData, error) {
	if !common.IsHexAddress(req.Signer) || !common.IsHexAddress(req.Target) {
		return forwarder.ERC2771ForwarderForwardRequestData{}, errors.New("request has a malformed signer or target address")
	}
	value, err := numericToBigInt(req.Value)
	if err != nil {
		return forwarder.ERC2771ForwarderForwardRequestData{}, fmt.Errorf("request value: %w", err)
	}
	return forwarder.ERC2771ForwarderForwardRequestData{
		From:      common.HexToAddress(req.Signer),
		To:        common.HexToAddress(req.Target),
		Value:     value,
		Gas:       big.NewInt(req.Gas),
		Deadline:  big.NewInt(req.Deadline),
		Data:      req.Data,
		Signature: req.Signature,
	}, nil
}

// numericToBigInt reads a non-negative integer numeric. Postgres may return trailing zeros as an exponent.
func numericToBigInt(n pgtype.Numeric) (*big.Int, error) {
	if !n.Valid || n.NaN || n.InfinityModifier != pgtype.Finite || n.Int == nil {
		return nil, errors.New("not a finite number")
	}
	if n.Exp < 0 {
		return nil, errors.New("has a fractional part")
	}
	value := new(big.Int).Set(n.Int)
	value.Mul(value, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n.Exp)), nil))
	if value.Sign() < 0 {
		return nil, errors.New("is negative")
	}
	return value, nil
}
