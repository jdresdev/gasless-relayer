# Relayer

Go service that claims queued forward requests from Postgres, signs and broadcasts them through the forwarder and pays the gas. See [`docs/ARCHITECTURE.md`](../../docs/ARCHITECTURE.md) for its role in the system.

## Layout

| Path | What |
|---|---|
| `cmd/relayer/` | Entrypoint: loads config, builds the logger, runs until SIGINT/SIGTERM |
| `internal/config/` | Environment configuration and validation |

## Configuration

Read from the environment at startup; invalid values abort with every error listed.

| Variable | Required | Default | Description |
|---|---|---|---|
| `DATABASE_URL` | yes | — | Postgres connection string (`postgres://` or `postgresql://`) |
| `LOG_LEVEL` | no | `info` | `debug`, `info`, `warn` or `error` |

Logs are JSON lines on stderr (`log/slog`).

## Commands

From `services/relayer/`:

```sh
go build ./...
go test -race ./...
go test -race -run <TestName> ./...   # single test
go vet ./...
golangci-lint run                     # config in .golangci.yml (v2)
DATABASE_URL=postgres://gasless:gasless@127.0.0.1:5432/gasless go run ./cmd/relayer
```

The first Ctrl+C (or SIGTERM) cancels the root context and the service exits cleanly; a second one kills it immediately.
