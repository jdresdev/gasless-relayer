// Command relayer claims queued forward requests and submits them on-chain,
// paying the gas.
package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/jdresdev/gasless-relayer/services/relayer/internal/config"
)

func main() {
	// The root context is cancelled on the first SIGINT/SIGTERM. stop restores
	// the default signal behaviour, so a second Ctrl+C kills the process.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Getenv, os.Stderr, startWorker)
	stop()
	if err != nil {
		fmt.Fprintf(os.Stderr, "relayer: %v\n", err)
		os.Exit(1)
	}
}

// startFunc connects to the database and the node and runs the worker until ctx is cancelled.
type startFunc func(ctx context.Context, cfg config.Config, logger *slog.Logger) error

// run loads the configuration and blocks in start until ctx is cancelled. Its
// dependencies are parameters so tests can drive it without a database, a node,
// the process environment or signals.
func run(ctx context.Context, getenv func(string) string, logOut io.Writer, start startFunc) error {
	cfg, err := config.Load(getenv)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	logger := slog.New(slog.NewJSONHandler(logOut, &slog.HandlerOptions{Level: cfg.LogLevel}))
	logger.Info("relayer started",
		slog.String("log_level", cfg.LogLevel.String()),
		slog.String("chain_id", cfg.ChainID.String()),
		slog.String("forwarder", cfg.ForwarderAddress.Hex()),
	)

	if err := start(ctx, cfg, logger); err != nil {
		return fmt.Errorf("run worker: %w", err)
	}

	logger.Info("relayer stopped")
	return nil
}
