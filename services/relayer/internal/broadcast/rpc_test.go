package broadcast_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common/hexutil"

	"github.com/jdresdev/gasless-relayer/services/relayer/internal/broadcast"
	"github.com/jdresdev/gasless-relayer/services/relayer/internal/submitter"
)

// node is a JSON-RPC server that records the last call and answers with a fixed result or error.
type node struct {
	method string
	params []string
	errMsg string
}

func (n *node) handler(w http.ResponseWriter, r *http.Request) {
	var call struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params []string        `json:"params"`
	}
	if err := json.NewDecoder(r.Body).Decode(&call); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	n.method, n.params = call.Method, call.Params

	reply := map[string]any{"jsonrpc": "2.0", "id": call.ID}
	if n.errMsg != "" {
		reply["error"] = map[string]any{"code": -32000, "message": n.errMsg}
	} else {
		reply["result"] = "0x" + strings.Repeat("ab", 32)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(reply)
}

func dial(t *testing.T, n *node) *broadcast.RPC {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(n.handler))
	t.Cleanup(server.Close)
	b, err := broadcast.Dial(context.Background(), server.URL)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestBroadcast_SendsTheRawTransactionAsHex(t *testing.T) {
	n := &node{}
	raw := []byte{0x02, 0xf8, 0x70, 0x01}

	if err := dial(t, n).Broadcast(context.Background(), raw); err != nil {
		t.Fatal(err)
	}

	if n.method != "eth_sendRawTransaction" || len(n.params) != 1 || n.params[0] != hexutil.Encode(raw) {
		t.Fatalf("call = %s %v, want eth_sendRawTransaction with %s", n.method, n.params, hexutil.Encode(raw))
	}
}

func TestBroadcast_ATransactionTheNodeAlreadyKnowsIsNotAnError(t *testing.T) {
	for _, msg := range []string{"already known", "Known transaction: 0xabc", "AlreadyKnown"} {
		t.Run(msg, func(t *testing.T) {
			if err := dial(t, &node{errMsg: msg}).Broadcast(context.Background(), []byte{1}); err != nil {
				t.Fatalf("error = %v, want nil", err)
			}
		})
	}
}

func TestBroadcast_ANonceAlreadyUsedIsReportedAsNonceTooLow(t *testing.T) {
	for _, msg := range []string{"nonce too low", "nonce too low: next nonce 5, tx nonce 3", "Nonce is too low"} {
		t.Run(msg, func(t *testing.T) {
			err := dial(t, &node{errMsg: msg}).Broadcast(context.Background(), []byte{1})

			if !errors.Is(err, submitter.ErrNonceTooLow) {
				t.Fatalf("error = %v, want ErrNonceTooLow", err)
			}
		})
	}
}

func TestBroadcast_OtherNodeErrorsAreReturnedWithTheirMessage(t *testing.T) {
	err := dial(t, &node{errMsg: "insufficient funds for gas * price + value"}).Broadcast(context.Background(), []byte{1})

	if err == nil || errors.Is(err, submitter.ErrNonceTooLow) {
		t.Fatalf("error = %v, want a plain error", err)
	}
	if !strings.Contains(err.Error(), "insufficient funds") {
		t.Errorf("the node's message was lost: %v", err)
	}
}

func TestBroadcast_ReportsAnUnreachableNode(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	b, err := broadcast.Dial(context.Background(), server.URL)
	if err != nil {
		t.Fatal(err)
	}
	server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := b.Broadcast(ctx, []byte{1}); err == nil {
		t.Fatal("expected an error")
	}
}

func TestBroadcast_StopsWhenTheContextIsCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := dial(t, &node{}).Broadcast(ctx, []byte{1}); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
}
