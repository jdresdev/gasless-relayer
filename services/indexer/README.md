# Indexer

[Ponder](https://ponder.sh) indexer for the forwarder's on-chain events. It writes only to its own Postgres schema in the shared instance, never to the API's tables (D1). See [`docs/ARCHITECTURE.md`](../../docs/ARCHITECTURE.md) for its role in the system.

This is the scaffold: the forwarder is configured as a contract, but no tables or handlers exist yet.

## Requirements

- Node.js 22.13+ and pnpm (version pinned in the root `package.json`)
- Install dependencies from the repository root: `pnpm install`
- A reachable Postgres (`docker compose up -d postgres` from the root) and a Sepolia RPC endpoint

## Commands

Run from `services/indexer/`:

| Command          | Description                                   |
| ---------------- | --------------------------------------------- |
| `pnpm dev`       | Start with hot reload (`ponder dev`)          |
| `pnpm start`     | Start the production indexer (`ponder start`) |
| `pnpm codegen`   | Generate `ponder-env.d.ts` (git-ignored)      |
| `pnpm test`      | Run the tests (Vitest)                        |
| `pnpm lint`      | ESLint and Prettier check                     |
| `pnpm format`    | Format with Prettier                          |
| `pnpm typecheck` | Run codegen, then type-check without emitting |

## Configuration

Environment variables, validated at startup; the process exits listing every invalid value.

| Variable                | Default    | Description                                                         |
| ----------------------- | ---------- | ------------------------------------------------------------------- |
| `DATABASE_URL`          | required   | Postgres connection string                                          |
| `DATABASE_SCHEMA`       | required   | Schema owned by Ponder (for example `ponder`); `public` is rejected |
| `RPC_URL`               | required   | JSON-RPC endpoint of the indexed chain                              |
| `CHAIN_ID`              | `11155111` | Chain to index (Sepolia)                                            |
| `FORWARDER_ADDRESS`     | required   | Deployed `GaslessForwarder` address                                 |
| `FORWARDER_START_BLOCK` | required   | Block at which the forwarder was deployed                           |

Ponder reads `DATABASE_SCHEMA` itself. Keeping it separate from `public` keeps the indexer's tables apart from the ones managed by the dbmate migrations.
