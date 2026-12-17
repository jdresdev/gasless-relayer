package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jdresdev/gasless-relayer/services/relayer/internal/accounts"
	"github.com/jdresdev/gasless-relayer/services/relayer/internal/broadcast"
	"github.com/jdresdev/gasless-relayer/services/relayer/internal/config"
	"github.com/jdresdev/gasless-relayer/services/relayer/internal/evm"
	"github.com/jdresdev/gasless-relayer/services/relayer/internal/queue"
	"github.com/jdresdev/gasless-relayer/services/relayer/internal/signer"
	"github.com/jdresdev/gasless-relayer/services/relayer/internal/submitter"
	"github.com/jdresdev/gasless-relayer/services/relayer/internal/tracker"
	"github.com/jdresdev/gasless-relayer/services/relayer/internal/worker"
)

// startWorker connects to Postgres and the node, builds the components and runs the worker until ctx is
// cancelled. It refuses to start when the node is on a different chain than CHAIN_ID, because a transaction
// signed for one chain is worthless, and possibly harmful, on another.
func startWorker(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("ping database: %w", err)
	}

	node, err := ethclient.DialContext(ctx, cfg.RPCURL)
	if err != nil {
		return fmt.Errorf("connect to node: %w", err)
	}
	defer node.Close()
	chainID, err := node.ChainID(ctx)
	if err != nil {
		return fmt.Errorf("read chain id: %w", err)
	}
	if chainID.Cmp(cfg.ChainID) != 0 {
		return fmt.Errorf("node is on chain %s, CHAIN_ID is %s", chainID, cfg.ChainID)
	}

	relayerSigner, err := signer.NewLocalSigner(cfg.RelayerPrivateKey.Reveal(), cfg.ChainID)
	if err != nil {
		return err
	}
	builder, err := evm.NewBuilder(node, evm.Config{
		ChainID:          cfg.ChainID,
		Forwarder:        cfg.ForwarderAddress,
		Relayer:          relayerSigner.Address(),
		GasBufferPercent: cfg.GasBufferPercent,
		MinTip:           cfg.MinTip,
		MaxFeePerGas:     cfg.MaxFeePerGas,
	})
	if err != nil {
		return err
	}
	broadcaster, err := broadcast.Dial(ctx, cfg.RPCURL)
	if err != nil {
		return err
	}

	owner, err := workerID()
	if err != nil {
		return err
	}
	w, err := worker.New(
		worker.Config{Owner: owner, Account: relayerSigner.Address(), PollInterval: cfg.PollInterval},
		accounts.New(pool),
		queue.New(pool),
		submitter.New(pool, builder, relayerSigner, broadcaster, owner),
		tracker.New(pool, node, relayerSigner.Address().Hex(), cfg.Confirmations),
		node,
		logger,
	)
	if err != nil {
		return err
	}

	logger.Info("worker starting", slog.String("account", relayerSigner.Address().Hex()), slog.String("owner", owner))
	return w.Run(ctx)
}

// workerID identifies this process in claims and in the account lease: host and process id.
func workerID() (string, error) {
	host, err := os.Hostname()
	if err != nil {
		return "", errors.New("read hostname")
	}
	return fmt.Sprintf("%s-%d", host, os.Getpid()), nil
}
