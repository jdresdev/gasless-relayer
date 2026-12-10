# gasless-relayer

A business-agnostic gasless relayer. Users sign EIP-712 [ERC-2771](https://eips.ethereum.org/EIPS/eip-2771) forward requests for any target contract that trusts our forwarder; a Go relayer submits them on-chain and pays the gas, within configurable sponsorship policies (allowed targets and functions, gas limits, budgets). Runs on Sepolia.

- **Architecture and design decisions:** [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md)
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
corepack enable
pnpm install
```

Per-package commands are documented as each package is added.
