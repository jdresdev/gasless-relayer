# Contributing

## Tasks and pull requests

- Work is tracked in the [GitHub Project](https://github.com/users/jdresdev/projects/1). Every PR is linked to one issue: `Closes #<n>` in the PR body, and the issue moves to **In Review** when the PR is opened.
- Break features into small, vertical tasks (ideally 1–4 files, under 200 lines of diff). Every commit leaves the repository compiling with passing tests.
- Keep PRs under **300–400 lines of changed code**, excluding lockfiles and generated artifacts. Larger features are split into sequential PRs, e.g. for the relayer:
  1. Database schema and repository layer (`SKIP LOCKED` query + tests)
  2. EVM client and transaction signer/submitter interface
  3. Worker loop, gas bumper and graceful shutdown

## Branches

Name branches `<type>/<short-kebab-description>`, e.g. `feat/eip712-verifier`, `fix/relayer-nonce-lock`.

## Commits

[Conventional Commits](https://www.conventionalcommits.org/): `<type>(<scope>): <imperative description>`

- **Types:** `feat`, `fix`, `refactor`, `test`, `chore`, `docs`, `ci`, `infra`
- **Scopes:** `contracts`, `api`, `relayer`, `indexer`, `frontend`, `db`, `infra`. Scopes map to paths: `contracts` → `contracts/`, `api` / `relayer` / `indexer` → `services/<scope>/`, `frontend` → `frontend/`.
- Subject under 65 characters, lowercase, no trailing period.
- Explain *why* in the body when it is not obvious; a short bulleted list for complex commits.
- Commit each logical step on its own. Keep refactors and formatting out of commits that change behavior.
- Group tests with the code they verify, or commit the failing test first when doing TDD.

### Generated artifacts and dependencies

Never mix them with handwritten code in the same commit:

- **Contracts:** regenerated ABIs and Foundry artifacts go in their own commit (`chore(contracts): regenerate abi artifacts`).
- **Indexer:** Ponder generated types and schemas go in their own commit (`chore(indexer): update generated types`).
- **Dependencies:** `package.json` + `pnpm-lock.yaml` and `go.mod` + `go.sum` updates go in their own commit (`chore(<scope>): add <package> dependency`), before the code that uses them.

## Before committing

1. Run the linter and tests of the affected package (`forge test`, `go test -race ./...`, `pnpm test`).
2. Review `git status` and `git diff` for stray debug logs, temporary files or unrelated edits.
3. Stage specific files; never `git add .` or `git add -A`.
