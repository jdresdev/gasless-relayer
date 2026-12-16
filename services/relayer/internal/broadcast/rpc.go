// Package broadcast sends signed transactions to the network.
package broadcast

import (
	"context"
	"fmt"
	"strings"

	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/rpc"

	"github.com/jdresdev/gasless-relayer/services/relayer/internal/submitter"
)

// caller is the part of *rpc.Client the broadcaster uses.
type caller interface {
	CallContext(ctx context.Context, result any, method string, args ...any) error
}

// RPC broadcasts through the eth_sendRawTransaction method of a public JSON-RPC endpoint (D4). Flashbots
// Protect would be another implementation of submitter.Broadcaster.
type RPC struct {
	client caller
}

var _ submitter.Broadcaster = (*RPC)(nil)

// Dial connects to the JSON-RPC endpoint at url.
func Dial(ctx context.Context, url string) (*RPC, error) {
	client, err := rpc.DialContext(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("dial rpc: %w", err)
	}
	return &RPC{client: client}, nil
}

// Broadcast sends raw, an RLP-encoded signed transaction. A node that already knows the transaction answers
// with an error, which is treated as success because sending the same bytes twice is harmless. A node that
// already used the nonce yields submitter.ErrNonceTooLow.
func (r *RPC) Broadcast(ctx context.Context, raw []byte) error {
	err := r.client.CallContext(ctx, nil, "eth_sendRawTransaction", hexutil.Encode(raw))
	if err == nil {
		return nil
	}

	message := strings.ToLower(err.Error())
	switch {
	case strings.Contains(message, "already known"),
		strings.Contains(message, "known transaction"),
		strings.Contains(message, "alreadyknown"):
		return nil
	case strings.Contains(message, "nonce too low"), strings.Contains(message, "nonce is too low"):
		return fmt.Errorf("%w: %w", submitter.ErrNonceTooLow, err)
	default:
		return fmt.Errorf("send raw transaction: %w", err)
	}
}
