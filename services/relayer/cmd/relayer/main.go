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
	err := run(ctx, os.Getenv, os.Stderr)
	stop()
	if err != nil {
		fmt.Fprintf(os.Stderr, "relayer: %v\n", err)
		os.Exit(1)
	}
}

// run wires the service and blocks until ctx is cancelled. Its dependencies
// are parameters so tests can drive it without touching the process
// environment or signals.
func run(ctx context.Context, getenv func(string) string, logOut io.Writer) error {
	cfg, err := config.Load(getenv)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	logger := slog.New(slog.NewJSONHandler(logOut, &slog.HandlerOptions{Level: cfg.LogLevel}))
	logger.Info("relayer started", slog.String("log_level", cfg.LogLevel.String()))

	// Components (claimer, submitter, receipt tracker) will run here and
	// return once ctx is cancelled.
	<-ctx.Done()

	logger.Info("shutdown requested")
	logger.Info("relayer stopped")
	return nil
}
