# Architecture

Source of truth for what this repository builds. The original hand-drawn sketch is [`arch.png`](./arch.png); this document refines it and records the design decisions taken on top of it.

## 1. Overview

A **business-agnostic gasless relayer** (meta-transaction infrastructure) on **Sepolia**:

- Users sign an **ERC-2771 `ForwardRequest`** (EIP-712) for a call to **any target contract** that inherits `ERC2771Context` and trusts our forwarder. They never need ETH.
- The backend validates the request against **sponsorship policies** (which targets and functions we pay for, gas limits, budgets) and queues it.
- A **relayer pays the gas** and submits the request through the forwarder; the target sees the real user via `_msgSender()`.

The core (forwarder, API, relayer, indexer) knows nothing about any business domain. Domain logic lives only in target contracts; the repo ships **example targets** to demo and test the system end to end.

## 2. Components & stack

| Component | Stack | Responsibility |
|---|---|---|
| Contracts (core) | Solidity + Foundry | OpenZeppelin `ERC2771Forwarder`: verifies EIP-712 signatures, sequential per-signer nonces, deadline; appends the signer to calldata |
| Contracts (examples) | Solidity + Foundry | Sample `ERC2771Context` targets used by tests and the demo app (see D5) |
| Data API | Node.js + TypeScript + Fastify + viem | Quotes (forwarder nonce, deadline, gas estimate), off-chain validation, policy checks, enqueueing, request status endpoint |
| Postgres | — | Task queue (`SKIP LOCKED`, no Redis), sponsorship policies and budget usage, relayer accounts and nonces, tx attempts. Ponder uses the same instance in its own schema |
| Relayer Core | Go | Claims tasks, manages relayer nonces, signs and broadcasts through a `Broadcaster` (public RPC on Sepolia, D4), tracks receipts, bumps gas |
| Indexer | Ponder | Indexes the forwarder's `ExecutedForwardRequest` events with reorg handling; exposes GraphQL (request history per signer) |
| Frontend | Next.js + Wagmi + RainbowKit | Demo dApp: signs and sends gasless calls to the example targets and tracks each request's lifecycle and the user's history |

Planned layout:

```
contracts/            Foundry project: forwarder + src/examples/
db/migrations/        SQL migrations shared by the API and relayer (D6)
services/api/         Data API
services/relayer/     Go relayer
services/indexer/     Ponder indexer
frontend/             Demo dApp + request tracker
docs/                 Architecture and decisions
```

## 3. Request flow

```mermaid
sequenceDiagram
    autonumber
    actor U as User (wallet)
    participant FE as Frontend
    participant API as Data API
    participant DB as Postgres
    participant RL as Relayer
    participant CH as Chain (forwarder + target)
    participant IX as Indexer

    FE->>API: Quote (from, to, data)
    API-->>FE: Nonce, deadline, gas estimate
    FE->>U: Sign the request (EIP-712)
    U-->>FE: Signature
    FE->>API: Send request and signature
    API->>API: Validate: signature, policy, simulation, limits
    API->>DB: Reserve budget, store as QUEUED
    API-->>FE: Request id (QUEUED)
    RL->>DB: Claim the request (CLAIMED)
    RL->>DB: Store signed tx and nonce (SUBMITTED)
    RL->>CH: Broadcast the tx (execute)
    CH-->>RL: Receipt
    RL->>DB: Record the attempt as SUCCEEDED or REVERTED (request FAILED on revert)
    CH-->>IX: Event ExecutedForwardRequest
    IX->>DB: Store the event
    FE->>API: Poll the status
    API->>DB: Read the status and join the event
    API-->>FE: SUBMITTED or CONFIRMED
    FE->>IX: History per signer (GraphQL)
```

Key differences from the original sketch:

- The API checks **sponsorship policies** and **simulates** the call before enqueueing, so the relayer only pays for allowed calls that will not revert.
- The relayer **persists the signed tx and its hash before broadcasting** (the sketch broadcast first, then updated the row).
- The indexer **does not update the API's rows**; confirmation is derived (D1).
- Pending status (`QUEUED`, `SUBMITTED`, ...) comes from the Data API, since the indexer only knows on-chain facts.

## 4. Request state machine

```mermaid
stateDiagram-v2
    [*] --> QUEUED: API validated, policy ok, simulated
    QUEUED --> CLAIMED: relayer claims (SKIP LOCKED + lease)
    CLAIMED --> QUEUED: lease expired before submit
    CLAIMED --> SUBMITTED: signed tx persisted, then broadcast
    SUBMITTED --> SUBMITTED: gas bump (new attempt, same relayer nonce)
    SUBMITTED --> FAILED: receipt reverted / request expired
    SUBMITTED --> DROPPED: not mined within timeout
    SUBMITTED --> CONFIRMED: indexer has the execution (derived)
    CLAIMED --> FAILED: re-simulation fails / deadline passed
```

- `CONFIRMED` is **not stored** by the relayer or the API: it is derived from the indexer's tables (D1).
- Every broadcast is a row in a **tx attempts** table. A gas bump reuses the relayer nonce but produces a **new tx hash**, so a request can have several hashes.

## 5. Design decisions

### D1 — Confirmation ownership

- **Decision:** Ponder writes only to its own schema. A request is `CONFIRMED` when the indexer has the forwarder's `ExecutedForwardRequest(signer, nonce, success=true)` event; the API derives it by joining the indexer's table in its status query (D6). Requests are correlated by **`(signer, forwarderNonce)`**, with `UNIQUE(signer, forwarder_nonce)` in the requests table.
- **Why:** Ponder only rolls back its own tables on reorgs, so writing into API tables from indexer handlers is not reorg-safe. `tx_hash` is not a stable key because gas bumps change it. `ExecutedForwardRequest` is emitted by the forwarder for every target, so correlation stays domain-agnostic.
- **Rejected:** indexer updating the request row to `CONFIRMED` (two writers on one row, not reorg-safe).

### D2 — Policy-based gas sponsorship

- **Decision:** the relayer pays all gas, but only for requests that match a **sponsorship policy**, stored in Postgres (single operator, seeded by migration/config; no API keys or tenants in the MVP):
  - allowlist of **target contracts** and, per target, of **function selectors**;
  - **max gas** per request;
  - **budgets** in wei per signer and per target over a time window, plus a global cap. The estimated cost is reserved at enqueue and settled with the real cost (`gasUsed × effectiveGasPrice`) from the receipt. Settlement is deferred in the MVP (section 8).
  - `value` must be `0`: the relayer never funds ETH transfers.
- **Why:** an agnostic relayer that pays for any call is an open faucet. Policies replace the protection a fixed business domain would have given.
- **Rejected:** multi-tenant with API keys (auth, onboarding and per-tenant admin are out of MVP scope); user-paid fees in tokens (needs gas/token pricing and couples the core to a payment model).

### D3 — Relayer keys and nonces

- **Decision:** a `relayer_accounts` table (address, next nonce, lease owner, lease expiry) leased with `SKIP LOCKED`, designed for a pool but running **one account (N=1)** in the MVP. **Postgres owns the relayer nonce**; on startup it is reconciled against `eth_getTransactionCount(address, "latest")`. Signing goes through a Go `Signer` interface: `LocalSigner` (key from env) now, KMS-backed later.
- **Why:** the node's `"pending"` nonce does not survive restarts, multiple replicas or dropped txs, and private RPCs such as Flashbots Protect only report private pending txs for signed requests (D4); designing for a pool up front avoids rewriting the nonce manager later.
- **Rejected:** single global EOA with an in-memory mutex (breaks with multiple replicas or restarts).
- **Scaling note:** with N>1, requests from the same signer must stay on the same account (or wait for earlier nonces), because forwarder nonces are sequential per signer.

### D4 — Network

- **Decision:** Sepolia, broadcasting through a **public RPC** (e.g. Alchemy, Infura) behind a Go `Broadcaster` interface. Flashbots Protect is a future `Broadcaster` implementation for mainnet.
- **Why:** Flashbots Protect only supports Ethereum mainnet: its docs list no testnet and `rpc-sepolia.flashbots.net` no longer resolves (verified 2026-12-10). On a testnet there is no real MEV to protect against, so a public RPC loses nothing that matters, and the interface keeps the submitter independent of the transport.
- **Sepolia behaviour the relayer relies on:**
  - **Gas bump:** a replacement with the same nonce must raise both `maxFeePerGas` and `maxPriorityFeePerGas` by at least 10% (geth's default replacement rule).
  - **Drop detection:** an attempt is `DROPPED` when, after a timeout, `eth_getTransactionByHash` returns `null` and the account's `"latest"` nonce has not passed the attempt's nonce. No proprietary status API is needed.
- **Flashbots Protect notes for the mainnet `Broadcaster`** ([docs](https://docs.flashbots.net/flashbots-protect/overview)):
  - Retries a tx for 25 blocks, then reports `FAILED`; the status API (`protect.flashbots.net/tx/<hash>`) keeps each tx for 45 minutes, then returns `UNKNOWN`.
  - Reverting txs are not included (no gas paid) unless `canRevert=true`.
  - `eth_getTransactionCount("pending")` only counts private txs if the request is signed (`X-Flashbots-Signature`).
  - Cancellation is a same-nonce self-transfer with empty data; same-nonce speed-ups are not documented and must be tested before relying on gas bumping.
- **Rejected:** mainnet with Flashbots Protect (real ETH cost for a demo); another private testnet RPC (none found that supports Sepolia).

### D5 — Example targets

- **Decision:** the core ships no business logic; example targets live in `contracts/src/examples/`:
  - **MVP — minimal example:** a small `ERC2771Context` contract that stores data per `_msgSender()` (e.g. a message registry or counter). Used by integration tests and the demo dApp.
  - **Milestone 2 — permit example:** an ERC-20 with EIP-2612 `permit` plus a target that pulls tokens via `permit` + `transferFrom(_msgSender(), ...)`, showing "pay with tokens without holding ETH". Adding it touches no core component, only a new contract, a policy row and a demo screen — it doubles as proof that the core is agnostic.
- **Why:** the hard part of the system is the relayer; a minimal target keeps the MVP focused while still exercising the full flow.
- **Rejected:** a single domain-specific contract (e.g. a ticket store) as part of the core.

### D6 — Data access

- **Decision:** SQL is the source of truth for the schema; no service owns it.
  - **Migrations:** [dbmate](https://github.com/amacneil/dbmate), plain SQL files with `-- migrate:up` / `-- migrate:down` in `db/migrations/`, run against `DATABASE_URL`. `db/schema.sql` is dumped by dbmate and committed as a generated artifact. Ponder manages its own schema and is never touched by these migrations.
  - **Go (relayer):** `pgx` v5 (`pgxpool`) as driver; [sqlc](https://sqlc.dev) generates typed Go functions from hand-written SQL queries, reading the schema from `db/migrations/`.
  - **TypeScript (API):** [Kysely](https://kysely.dev) over `pg`; table types generated with `kysely-codegen` from a migrated database.
  - **Integration tests:** each test suite starts its own Postgres with testcontainers (`testcontainers-go`, `@testcontainers/postgresql`) and applies the migrations with dbmate (Go library / npm binary). The compose Postgres is only for running the stack locally.
  - **Indexer join:** `CONFIRMED` is derived by joining Ponder's table inside the API's query, not through a view in our migrations: Ponder creates its tables at startup, so a view would depend on objects our migrations cannot guarantee.
- **Why:** two services in two languages write the same tables, so the schema must not live in either language. sqlc and kysely-codegen both derive types from SQL, so a column change is a migration plus a regeneration, and a type mismatch fails at compile time. The queue relies on explicit SQL (`FOR UPDATE SKIP LOCKED`, leases, transactions) that must stay visible and reviewable.
- **Rejected:**
  - goose / golang-migrate: equally SQL-based, but goose ties migrations to the Go service and golang-migrate needs separate up/down files; dbmate is language-neutral and ships for both ecosystems.
  - Drizzle (TS schema + drizzle-kit): makes TypeScript a second source of truth for a schema that Go also writes.
  - GORM / ent in Go: hide the SQL exactly where locking and transaction semantics matter.
  - Reusing the compose Postgres for tests: shared state between suites and a manual setup step before `go test` / `pnpm test`.

### D6 - Meta-transaction standard

- **Decision:** ERC-2771 with OpenZeppelin's `ERC2771Forwarder`.
- **Status of the standard, stated plainly:** ERC-2771 is the older approach to gasless transactions. Sponsored-gas products today are mostly built on ERC-4337 (smart accounts, bundlers and paymasters; for example the paymasters of [Coinbase](https://docs.cdp.coinbase.com/paymaster/introduction/welcome) and [Biconomy](https://docs.biconomy.io/faq/gasless-transactions-evm)), and since the Pectra fork (7 May 2025) [EIP-7702](https://eips.ethereum.org/EIPS/eip-7702) lets an EOA delegate to contract code, compatible with 4337 infrastructure. ERC-2771 is not formally deprecated and OpenZeppelin still documents it ([guide](https://docs.openzeppelin.com/contracts/5.x/learn/sending-gasless-transactions)), but it is not what a new general-purpose product would pick today. This project uses it knowingly: it is a portfolio project whose value is the relayer infrastructure, not the standard.
- **Why:** it has the fewest moving parts that still exercise the whole relayer path (signature, queue, nonces, policies, budgets, receipts). One audited contract, no EntryPoint, bundler or paymaster to run, and it works with any EOA without migrating the user's wallet.
- **Limits:**
  - **Targets must opt in.** A target has to inherit `ERC2771Context`, read `_msgSender()` and trust our forwarder. The relayer cannot sponsor contracts that were not written for it, such as USDC or Uniswap, except through patterns like `permit` (see D5).
  - **Known vulnerability class.** Combining `ERC2771Context` with a `multicall` that delegatecalls itself lets anyone spoof the sender ([OpenZeppelin disclosure, December 2023](https://www.openzeppelin.com/news/arbitrary-address-spoofing-vulnerability-erc2771context-multicall-public-disclosure)). Our example targets do not expose a multicall, and any new target must not.
  - **High-impact trust.** A forwarder can speak as any signer to the targets that trust it, so a bug there affects every user. The forwarder is OpenZeppelin's audited implementation with no custom logic (invariant 7 covers the targets).
  - **Sequential nonces.** Forwarder nonces are sequential per signer, so one signer's requests are processed in order (invariant 6) and one failed request holds back the next.
  - **Permissionless `execute`.** Anyone can submit a signed request first; see the open question on front-running.
- **What migrating to ERC-4337 or EIP-7702 would change.**
  - Kept: the queue with `SKIP LOCKED`, relayer accounts and nonces, persist-before-send, tx attempts and the receipt tracker, sponsorship policies and budgets, the requests repository, the indexer approach, compose and CI.
  - Replaced: the forwarder contract (an EntryPoint and an account implementation), the request format and what the user signs (a `UserOperation`, or a 7702 authorization), `GET /quote` and the EIP-712 verification in the API, the simulation before enqueue, and the submitter's target (`EntryPoint.handleOps`, which turns the relayer into a bundler).
- **Rejected:**
  - **ERC-4337 now:** it needs an EntryPoint, a bundler and a paymaster, which is more than the MVP needs, and a production bundler is a product on its own.
  - **EIP-7702 now:** wallet support and guidance are still moving, and an authorization hands the whole account to the delegate, so safe use needs its own design work. It is the most interesting follow-up.

### Data model (draft)

Column conventions:

- **Addresses and hashes:** `text`, lowercase `0x` hex with a `CHECK` on the format. Ponder stores them the same way, so the D1 join on `(signer, forwarder_nonce)` needs no conversion and can use indexes.
- **`uint256` values** (forwarder nonce, wei amounts, fees): `numeric(78,0)`, as Ponder does. Gas amounts and relayer nonces fit in `bigint`.
- **Calldata, signatures, raw txs:** `bytea`.
- **Status columns:** `text` + `CHECK`, easier to evolve than a Postgres `ENUM`.
- **Ids:** `uuid` for requests (exposed by the API, not enumerable), `bigint` identity for internal tables. Times are `timestamptz`; `deadline` keeps the signed `uint48` as `bigint` so the request can be re-encoded byte for byte.

| Table | Columns | Constraints |
|---|---|---|
| `relay_requests` | `id`, `signer`, `forwarder_nonce`, `target`, `value`, `gas`, `deadline`, `data`, `signature`, `policy_id`, `reserved_wei`, `status`, `claimed_by`, `lease_until`, `last_error`, `created_at`, `updated_at` | `UNIQUE(signer, forwarder_nonce)`; `CHECK(value = 0)` (D2); partial index on `QUEUED` rows for the claim query |
| `tx_attempts` | `id`, `request_id`, `relayer_address`, `relayer_nonce`, `tx_hash`, `raw_tx`, `max_fee_per_gas`, `max_priority_fee_per_gas`, `status`, `sent_at`, `gas_used`, `effective_gas_price`, `block_number` | `UNIQUE(tx_hash)`; several rows per request may share `(relayer_address, relayer_nonce)` (gas bumps) |
| `relayer_accounts` | `address`, `next_nonce`, `leased_by`, `lease_until` | PK `address` |
| `sponsorship_policies` | `id`, `target`, `max_gas`, `signer_budget_wei`, `target_budget_wei`, `enabled` | `UNIQUE(target)` |
| `policy_selectors` | `policy_id`, `selector` | PK `(policy_id, selector)` |
| `budget_usage` | `scope` (`GLOBAL`/`TARGET`/`SIGNER`), `scope_key`, `window_start`, `reserved_wei`, `spent_wei` | PK `(scope, scope_key, window_start)` |
| `sponsorship_settings` | `singleton`, `global_budget_wei`, `budget_window_seconds` | Single row (`CHECK(singleton)`): the global cap and the window length shared by all budgets |

Each table's migration PR finalizes its columns against this draft.

## 6. Invariants

1. **Persist before broadcast:** the signed raw tx, its hash and the relayer nonce are committed to Postgres before the tx is sent. After a crash, `SUBMITTED` attempts without a receipt are re-broadcast (same bytes, same hash).
2. **Never correlate by `tx_hash`:** use `(signer, forwarderNonce)`.
3. **One writer per state:** API writes `QUEUED`; relayer writes `CLAIMED`, `SUBMITTED`, `FAILED`, `DROPPED`; only the indexer's data yields `CONFIRMED`.
4. **Policy before queue:** a request whose target, selector, gas or `value` is outside policy, or whose budget is exhausted, is rejected before enqueueing.
5. **Simulate before enqueue,** and re-check deadline before submitting.
6. **Per-signer order:** a request is not submitted while an earlier forwarder nonce of the same signer is still pending.
7. **Target contracts** use `_msgSender()`, never `msg.sender` or `tx.origin`, and follow CEI + custom errors. Example-specific rules (e.g. wrapping `permit` in `try/catch` + allowance check against front-running) are documented with each example.

## 7. Failure modes

| Scenario | Handling |
|---|---|
| Relayer crashes after persisting, before/while broadcasting | On restart, re-broadcast persisted raw tx (idempotent: same hash) |
| Relayer crashes while holding a claim | Lease expires, request returns to `QUEUED` |
| Tx dropped from the mempool | After timeout, if the tx is unknown to the node and its nonce is unused, mark the attempt dropped; the relayer nonce must be reused (re-send or replace) or later txs stall |
| Tx stuck with low gas | Gas bump: new attempt with same nonce and higher fees |
| Reorg removes a mined execution | Ponder rolls back its tables; derived status goes back to `SUBMITTED` until re-mined |
| Execution reverts on-chain | Forwarder `execute` reverts; relayer sees failed receipt → `FAILED`; real cost still charged to budget |
| Target does not trust our forwarder | Forwarder reverts (`ERC2771UntrustfulTarget`); caught by simulation before enqueue |
| Relayer account out of ETH | Stop claiming, alert; budgets limit exposure |
| Spam of cheap valid requests | Rate limit + per-signer budget |

## 8. MVP scope

The MVP is the minimum that runs on Sepolia. The following is deferred; the data model leaves room for each item.

- **Budget settlement:** the API reserves the estimated cost at enqueue and the reservation is never converted to `spent_wei`. Reservations over-count, which is the conservative direction, and they reset with the budget window. Settling with `gasUsed × effectiveGasPrice` comes later.
- **Gas bumping and drop detection:** the relayer sends with a fee margin under a configurable fee ceiling. A stuck transaction is resolved by hand. The rules in D4 describe the later implementation.
- **Multiple relayer accounts:** the pool design stays, but only one account runs.

## 9. Open questions

- Data model: where the global budget cap lives, and receipt fields on `tx_attempts` vs a separate table (draft in §5).
- Policy format and loading (SQL migration vs seed file), and default values. The budget window is fixed and aligned to the epoch: `window_start = floor(created_at / budget_window_seconds) * budget_window_seconds`. A signer can spend up to twice its budget around a window boundary.
- Required confirmation depth before showing `CONFIRMED` in the UI.
- Shape of the API status endpoint (polling vs SSE).
- Front-running of `execute`: it is permissionless, so anyone who sees a signed request can submit it first and consume the nonce, and the relayer's own transaction then reverts and still pays gas. To decide before mainnet: accept the risk on testnet and cap it with budgets, restrict `execute` to an allowlist of relayers (a custom forwarder, new audit and deployment), or broadcast through a private mempool (D4). Common practice is not to restrict `execute` on-chain: the signature already protects the user, a permissionless forwarder keeps liveness (anyone can relay if our relayer is down), and control sits off-chain in the API (auth, policies, budgets). Fronting costs the attacker more gas than it costs us, so it is griefing, not theft. A private mempool or an L2 sequencer is the usual mitigation; an on-chain relayer allowlist is the exception.
