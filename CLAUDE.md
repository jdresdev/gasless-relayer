# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project

Business-agnostic gasless relayer: users sign EIP-712 ERC-2771 `ForwardRequest`s for any target contract that trusts our forwarder, and a Go relayer submits them and pays the gas, subject to sponsorship policies (allowed targets/selectors, gas limits, budgets). The core holds no domain logic; example target contracts exist only for tests and the demo dApp. Monorepo with Solidity contracts (Foundry), a Node/TS Data API, a Go relayer, a Ponder indexer, Postgres as the task queue and a Next.js + Wagmi frontend, targeting Sepolia.

**`docs/ARCHITECTURE.md` is the source of truth** for components, flow, state machine, design decisions and invariants. Read it before planning any task; if a task requires deviating from it, raise it first and update the doc in the same change.

## Conventions

- Code, code comments, READMEs, docs, commit messages and GitHub artifacts (issues, project, milestones, labels, PRs) in **English**; all conversation and discussion with the user in **Spanish**.
- Branching, commits, PR size and issue linking: follow [`CONTRIBUTING.md`](CONTRIBUTING.md).
- Pull requests: the description is at most two sentences saying what the PR does, plus Closes #<n>. No test logs, checklists or long summaries. Do not post PR comments unless the user asks.

## Commands

Contracts (run from `contracts/`; dependencies are git submodules: `git submodule update --init --recursive`):

- Build: `forge build`
- Test: `forge test` (verbose traces: `-vvvv`)
- Single test: `forge test --mt <testName>` (by contract: `--mc <ContractName>`)
- Format: `forge fmt` (CI check: `forge fmt --check`)

Data API (run from `services/api/`; install dependencies from the repo root with `pnpm install`):

- Dev server: `pnpm dev` (build: `pnpm build`, run compiled: `pnpm start`)
- Test: `pnpm test` (single test: `pnpm test -t "<test name>"`, single file: `pnpm test test/health.test.ts`)
- Lint and format check: `pnpm lint` (fix formatting: `pnpm format`)
- Typecheck: `pnpm typecheck`

Relayer (run from `services/relayer/`; Go module, no pnpm):

- Build: `go build ./...`
- Test: `go test -race ./...`
- Single test: `go test -race -run <TestName> ./<pkg>/...`
- Lint: `go vet ./...` and `golangci-lint run` (v2, config in `.golangci.yml`)
- Run: `go run ./cmd/relayer` (needs `DATABASE_URL`; Ctrl+C shuts down cleanly)
