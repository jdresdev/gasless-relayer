// Package testdb starts a throwaway Postgres for integration tests and applies the repository migrations.
package testdb

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	"github.com/amacneil/dbmate/v2/pkg/dbmate"
	_ "github.com/amacneil/dbmate/v2/pkg/driver/postgres" // registers the postgres driver
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

const image = "postgres:16-alpine"

// Start launches a Postgres 16 container, applies db/migrations with dbmate and returns a pool connected to
// it. Call stop once the tests are done to close the pool and remove the container.
func Start(ctx context.Context) (pool *pgxpool.Pool, stop func(), err error) {
	dir, err := migrationsDir()
	if err != nil {
		return nil, nil, err
	}

	container, err := tcpostgres.Run(ctx, image,
		tcpostgres.WithDatabase("gasless"),
		tcpostgres.WithUsername("gasless"),
		tcpostgres.WithPassword("gasless"),
		tcpostgres.BasicWaitStrategies(),
		testcontainers.WithWaitStrategy(wait.ForListeningPort("5432/tcp")),
	)
	if err != nil {
		return nil, nil, fmt.Errorf("start postgres container: %w", err)
	}
	terminate := func() { _ = testcontainers.TerminateContainer(container) }

	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		terminate()
		return nil, nil, fmt.Errorf("connection string: %w", err)
	}

	if err := migrate(dsn, dir); err != nil {
		terminate()
		return nil, nil, err
	}

	pool, err = pgxpool.New(ctx, dsn)
	if err != nil {
		terminate()
		return nil, nil, fmt.Errorf("connect: %w", err)
	}
	return pool, func() {
		pool.Close()
		terminate()
	}, nil
}

func migrate(dsn, dir string) error {
	u, err := url.Parse(dsn)
	if err != nil {
		return fmt.Errorf("parse dsn: %w", err)
	}
	m := dbmate.New(u)
	m.MigrationsDir = []string{dir}
	m.AutoDumpSchema = false
	if err := m.Migrate(); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	return nil
}

// migrationsDir finds db/migrations by walking up from the working directory to the repository root.
func migrationsDir() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		candidate := filepath.Join(dir, "db", "migrations")
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("db/migrations not found in any parent directory")
		}
		dir = parent
	}
}
