package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"
)

func TestRunStopsWhenContextIsCancelled(t *testing.T) {
	env := map[string]string{
		"DATABASE_URL": "postgres://gasless:gasless@127.0.0.1:5432/gasless",
		// Throwaway key, not used anywhere.
		"RELAYER_PRIVATE_KEY": "4c0883a69102937d6231471b5dbb6204fe5129617082792ae468d01a3f362318",
		"RPC_URL":             "http://127.0.0.1:8545",
		"CHAIN_ID":            "31337",
		"FORWARDER_ADDRESS":   "0x1111111111111111111111111111111111111111",
		"MAX_FEE_PER_GAS_WEI": "50000000000",
	}
	var logs bytes.Buffer
	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan error, 1)
	go func() { done <- run(ctx, func(k string) string { return env[k] }, &logs) }()
	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("run() error = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("run() did not return after the context was cancelled")
	}
	if !strings.Contains(logs.String(), "relayer stopped") {
		t.Errorf("logs = %q, want a %q record", logs.String(), "relayer stopped")
	}
}

func TestRunFailsOnInvalidConfig(t *testing.T) {
	err := run(context.Background(), func(string) string { return "" }, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "load config") {
		t.Fatalf("run() error = %v, want a config error", err)
	}
}
