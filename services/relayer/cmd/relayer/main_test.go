package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jdresdev/gasless-relayer/services/relayer/internal/config"
)

func validEnv() map[string]string {
	return map[string]string{
		"DATABASE_URL": "postgres://gasless:gasless@127.0.0.1:5432/gasless",
		// Throwaway key, not used anywhere.
		"RELAYER_PRIVATE_KEY": "4c0883a69102937d6231471b5dbb6204fe5129617082792ae468d01a3f362318",
		"RPC_URL":             "http://127.0.0.1:8545",
		"CHAIN_ID":            "31337",
		"FORWARDER_ADDRESS":   "0x1111111111111111111111111111111111111111",
		"MAX_FEE_PER_GAS_WEI": "50000000000",
	}
}

func TestRunStopsWhenContextIsCancelled(t *testing.T) {
	env := validEnv()
	var logs bytes.Buffer
	ctx, cancel := context.WithCancel(context.Background())
	waitForCancel := func(ctx context.Context, _ config.Config, _ *slog.Logger) error {
		<-ctx.Done()
		return nil
	}

	done := make(chan error, 1)
	go func() { done <- run(ctx, func(k string) string { return env[k] }, &logs, waitForCancel) }()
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

func TestRunPassesTheLoadedConfigToStart(t *testing.T) {
	env := validEnv()
	var got config.Config
	start := func(_ context.Context, cfg config.Config, _ *slog.Logger) error {
		got = cfg
		return nil
	}

	if err := run(context.Background(), func(k string) string { return env[k] }, &bytes.Buffer{}, start); err != nil {
		t.Fatalf("run() error = %v", err)
	}
	if got.ChainID.String() != "31337" || got.RPCURL != "http://127.0.0.1:8545" {
		t.Errorf("start received chain %v and rpc %q", got.ChainID, got.RPCURL)
	}
}

func TestRunReturnsTheErrorOfStart(t *testing.T) {
	env := validEnv()
	start := func(context.Context, config.Config, *slog.Logger) error { return errors.New("node is on chain 1") }

	err := run(context.Background(), func(k string) string { return env[k] }, &bytes.Buffer{}, start)

	if err == nil || !strings.Contains(err.Error(), "node is on chain 1") {
		t.Fatalf("run() error = %v, want the error of start", err)
	}
}

func TestRunDoesNotLogTheRPCURL(t *testing.T) {
	env := validEnv()
	env["RPC_URL"] = "https://sepolia.example.org/v2/secret-api-key"
	var logs bytes.Buffer
	start := func(context.Context, config.Config, *slog.Logger) error { return nil }

	if err := run(context.Background(), func(k string) string { return env[k] }, &logs, start); err != nil {
		t.Fatalf("run() error = %v", err)
	}
	if strings.Contains(logs.String(), "secret-api-key") {
		t.Errorf("logs leak the RPC URL: %s", logs.String())
	}
}

func TestRunFailsOnInvalidConfig(t *testing.T) {
	called := false
	start := func(context.Context, config.Config, *slog.Logger) error { called = true; return nil }

	err := run(context.Background(), func(string) string { return "" }, &bytes.Buffer{}, start)

	if err == nil || !strings.Contains(err.Error(), "load config") {
		t.Fatalf("run() error = %v, want a config error", err)
	}
	if called {
		t.Error("start was called with an invalid config")
	}
}
