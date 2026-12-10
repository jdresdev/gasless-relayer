# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project

Business-agnostic gasless relayer: users sign EIP-712 ERC-2771 `ForwardRequest`s for any target contract that trusts our forwarder, and a Go relayer submits them and pays the gas, subject to sponsorship policies (allowed targets/selectors, gas limits, budgets). The core holds no domain logic; example target contracts exist only for tests and the demo dApp. Monorepo with Solidity contracts (Foundry), a Node/TS Data API, a Go relayer, a Ponder indexer, Postgres as the task queue and a Next.js + Wagmi frontend, targeting Sepolia.

**`docs/ARCHITECTURE.md` is the source of truth** for components, flow, state machine, design decisions and invariants. Read it before planning any task; if a task requires deviating from it, raise it first and update the doc in the same change.

## Conventions

- Code, code comments, READMEs, docs, commit messages and GitHub artifacts (issues, project, milestones, labels, PRs) in **English**; all conversation and discussion with the user in **Spanish**.
- Branching, commits, PR size and issue linking: follow [`CONTRIBUTING.md`](CONTRIBUTING.md).

## Commands

_To be filled in when the first package is scaffolded (build, lint, test, single-test invocation per package)._
