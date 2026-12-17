# Data API

Fastify service that quotes, validates and enqueues gasless requests and reports their status. See [`docs/ARCHITECTURE.md`](../../docs/ARCHITECTURE.md) for its role in the system.

## Requirements

- Node.js 22.13+ and pnpm (version pinned in the root `package.json`)
- Install dependencies from the repository root: `pnpm install`

## Commands

Run from `services/api/`:

| Command          | Description                       |
| ---------------- | --------------------------------- |
| `pnpm dev`       | Start with reload on change (tsx) |
| `pnpm build`     | Compile to `dist/`                |
| `pnpm start`     | Run the compiled server           |
| `pnpm test`      | Run the tests (Vitest)            |
| `pnpm lint`      | ESLint and Prettier check         |
| `pnpm format`    | Format with Prettier              |
| `pnpm typecheck` | Type-check without emitting       |

Tests that use the database start their own Postgres with testcontainers and apply `db/migrations` with dbmate (see `test/support/database.ts`), so they need Docker. If the Docker socket does not allow the testcontainers reaper, as with Rancher Desktop, set `TESTCONTAINERS_RYUK_DISABLED=true`.

After a migration, regenerate the table types against a migrated database with `DATABASE_URL=<url> pnpm db:types`.

## Configuration

Environment variables, validated at startup; the process exits listing every invalid value.

| Variable    | Default       | Description                                                    |
| ----------- | ------------- | -------------------------------------------------------------- |
| `NODE_ENV`  | `development` | `development`, `test` or `production`                          |
| `HOST`      | `0.0.0.0`     | Interface to bind                                              |
| `PORT`      | `3000`        | Port to listen on                                              |
| `LOG_LEVEL` | `info`        | `fatal`, `error`, `warn`, `info`, `debug`, `trace` or `silent` |

Logs are JSON lines (pino). For readable output locally: `pnpm dev | pnpm dlx pino-pretty`.

## HTTP behavior

- Security headers (helmet), CORS allowlist, a global per-IP rate limit (`/health` is exempt) and a body size limit.
- Every response carries `x-request-id`. A client-supplied id is kept only if it is 1 to 64 characters of `[A-Za-z0-9_.-]`.
- Errors share one shape: `{ "error": { "code", "message", "requestId", "details"? } }`. Server errors are logged in full and answered with a generic message.
- `Authorization` and `Cookie` headers are redacted from logs.

## Endpoints

- `GET /health`: liveness probe, returns `200 {"status":"ok"}`.

On `SIGINT` / `SIGTERM` the server stops accepting connections and drains in-flight requests, exiting after 10 seconds at most.
