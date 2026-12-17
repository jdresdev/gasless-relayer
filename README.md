# gasless-relayer

A business-agnostic gasless relayer. Users sign EIP-712 [ERC-2771](https://eips.ethereum.org/EIPS/eip-2771) forward requests for any target contract that trusts our forwarder; a Go relayer submits them on-chain and pays the gas, within configurable sponsorship policies (allowed targets and functions, gas limits, budgets). Runs on Sepolia.

- **Architecture and design decisions:** [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md). ERC-2771 is the older approach to gasless transactions, chosen knowingly; [D6](docs/ARCHITECTURE.md) explains its limits and what moving to ERC-4337 or EIP-7702 would change.
- **Roadmap and tasks:** [GitHub Project](https://github.com/users/jdresdev/projects/1)

## Repository layout

| Path | What | Toolchain |
|---|---|---|
| `contracts/` | ERC-2771 forwarder and example target contracts | Foundry (`forge`) |
| `services/api/` | Data API: quotes, validation, policies, enqueueing | Node.js + TypeScript, pnpm workspace |
| `services/relayer/` | Relayer: claims requests, manages nonces, submits txs | Go |
| `services/indexer/` | Indexes forwarder executions, GraphQL API | Ponder, pnpm workspace |
| `frontend/` | Demo dApp and request tracker | Next.js + Wagmi, pnpm workspace |
| `docs/` | Architecture and decision records | — |

Only the Node packages belong to the pnpm workspace. The Go relayer and the Foundry project are built and tested with their own tools.

Directories are created by their scaffolding tasks, so some may not exist yet.

## Prerequisites

- Node.js 22+ and pnpm, pinned through the `packageManager` field (`corepack enable` installs the right version)
- Go
- [Foundry](https://book.getfoundry.sh/getting-started/installation)
- Docker (local Postgres)

## Getting started

```sh
git clone --recurse-submodules <repo-url>   # or, in an existing clone:
git submodule update --init --recursive     # contract dependencies
corepack enable
pnpm install
```

Per-package commands are documented as each package is added.

### Check only what changed

From the repository root:

```sh
pnpm test:changed             # projects changed against origin/main, plus uncommitted work
pnpm test:changed --all       # every project
pnpm test:changed --base dev  # changed against another ref
```

It maps changed files to their project (`api`, `indexer`, `relayer`, `contracts`) and runs its checks: typecheck and tests for the Node packages, `go vet` and `go test -race` for the relayer (a change under `db/` also runs the relayer tests, which apply the migrations), and `forge test` for the contracts. It needs Docker for the relayer and Foundry for the contracts.

### Contracts

From `contracts/`:

```sh
forge build
forge test                    # add -vvvv for traces
forge test --mt <testName>    # single test
forge fmt                     # --check in CI
bash script/export-abi.sh     # regenerate contracts/abi/ after changing a contract
```

Deploy `GaslessForwarder` and `ExampleRegistry` to Sepolia (the deployer key is never read from the repo or the script):

```sh
cast wallet import sepolia-deployer --interactive   # once: stores an encrypted keystore
export SEPOLIA_RPC_URL=<public sepolia rpc url>
export ETHERSCAN_API_KEY=<etherscan api key>
forge script script/Deploy.s.sol:Deploy --rpc-url sepolia --account sepolia-deployer --broadcast --verify
```

Record the addresses, block numbers and commit hash in `docs/deployments.md` after each deployment.

### Relayer

From `services/relayer/` (configuration and details in its [README](services/relayer/README.md)):

```sh
go build ./...
go test -race ./...
go vet ./... && golangci-lint run
```

## Local stack

[`compose.yaml`](compose.yaml) runs everything on one machine: Postgres, a local chain (anvil, chain id 31337), the relayer and the API. Two one-shot containers run first: `migrate` applies `db/migrations`, and `deploy` puts the forwarder and the example target on anvil, then both exit.

```sh
docker compose up -d --build
docker compose ps             # anvil, api and postgres show "(healthy)"; migrate and deploy show "Exited (0)"
docker compose logs -f relayer
curl http://127.0.0.1:3000/health
```

The chain is not persisted, so run `docker compose down` before the next `up` to start from a fresh chain; otherwise `deploy` finds the contracts already there and skips.

Everything uses the well-known anvil test accounts, which are public: the first deploys, the second is the relayer. The forwarder lands on `0x5FbDB2315678afecb367f032d93F642f64180aa3` and the example registry on `0xe7f1725E7734CE288F8367e1Bb143E90bb3F0512`, because a fresh anvil always gives the same addresses. `deploy` fails if they ever differ. Never reuse these keys on a real network.

If the default ports are taken (a native Postgres on 5432 is common on Windows), set `POSTGRES_PORT`, `ANVIL_PORT` or `API_PORT` in `.env`. The containers talk to each other by service name, so those only change what the host sees.

The indexer is behind a profile (`docker compose --profile indexer up`) because Ponder refuses to start until the event handlers exist. Remove the profile in `compose.yaml` when they land.

## Local Postgres

Only the database, for running tests or a service by hand. Settings are read from `.env`; the defaults match [`.env.example`](.env.example).

```sh
cp .env.example .env
docker compose up -d --wait postgres   # returns once the healthcheck passes
docker compose ps                      # STATUS shows "(healthy)"
```

Connect with the documented URL (`DATABASE_URL` in `.env`):

```sh
psql postgres://gasless:gasless@127.0.0.1:5432/gasless
# without a local psql client:
docker compose exec postgres psql -U gasless -d gasless
```

The port is bound to `127.0.0.1` only. Data lives in the `pgdata` named volume.

```sh
docker compose stop      # stop, keep data
docker compose down      # remove the container, keep data
docker compose down -v   # remove the container and wipe the data
```

## Database migrations

The schema lives in plain SQL files in [`db/migrations/`](db/migrations), run with [dbmate](https://github.com/amacneil/dbmate) against `DATABASE_URL`. After each migration dbmate dumps `db/schema.sql`; commit it as a generated artifact.

```sh
dbmate up          # apply pending migrations
dbmate rollback    # revert the latest migration
dbmate status      # list applied and pending migrations
dbmate new <name>  # create db/migrations/<timestamp>_<name>.sql
```

The compose Postgres needs `?sslmode=disable` in the URL. Without a local dbmate install, run its Docker image from the repository root:

```sh
docker run --rm --network host -u "$(id -u):$(id -g)" -v "$PWD/db:/db" \
  -e DATABASE_URL="postgres://gasless:gasless@127.0.0.1:5432/gasless?sslmode=disable" \
  ghcr.io/amacneil/dbmate:2 up
```
