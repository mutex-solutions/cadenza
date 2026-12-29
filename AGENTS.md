# Cadenza: notes for coding agents

Cadenza is a self-hosted server, an agent CLI and web and phone apps. One Go module, one pnpm workspace.
Humans start at [README.md](README.md); the layout and its rules are in [ARCHITECTURE.md](ARCHITECTURE.md),
the rules every change follows in [CONVENTIONS.md](CONVENTIONS.md), the full guidelines and CI in
[CONTRIBUTING.md](CONTRIBUTING.md), the words for names, screens and emails in
[internal/kernel/words.md](internal/kernel/words.md). Folders with their own `AGENTS.md` add to this one.

## Map

| Path | What it is |
|---|---|
| `cmd/` | The programs: `cadenza` (agent CLI), `cadenza-server`, `cadenza-web` (the web app image), `cadenza-updates` (phone app updates), `cadenza-gen`, `cadenza-check`, `cadenza-bench` |
| `internal/spec` | The contract: routes, agent commands, errors. Routes, CLI, MCP, TypeScript types and the agent guide come from it |
| `internal/kernel`, `media`, `template`, `cadenzafile` | Pure rules shared by the CLI and the server: no I/O |
| `internal/domain` | Entities and rules with no I/O (standard library and `kernel` only) |
| `internal/usecase/<context>` | One package per bounded context: its services, their inputs and outputs, aggregates and ports |
| `internal/adapters` | Inbound: the HTTP API, MCP, the spec mapping (`specmap`), the embedded web app, request logging and metrics |
| `internal/infrastructure` | Outbound: SQL storage, file storage, push, email, SSO, passkeys, Markdown, backup |
| `internal/pkg` | Small helpers, each named for what it does: `connlimit` (connections nobody reads from end, and one address keeps only so many idle), `filelock` (one process at a time, also for the CLI), `safedial` (HTTP clients that reach only public addresses), `searchtext` (the words library search indexes and looks for), `titleslug` (the file name an exported artifact gets from its title) |
| `internal/app` | The composition root: configuration, wire, HTTP routing, background jobs |
| `internal/cli` | The agent CLI; it reaches the server only over HTTP |
| `internal/updates` | The phone app's over-the-air update service and publisher, apart from the server |
| `internal/testkit`, `internal/e2e`, `internal/bench`, `internal/devtools` | Test wiring, whole-system tests, benchmarks, repository checks |
| `client/` | The web app, the Android app and their shared packages |
| `tools/mockdata` | Mock worlds (`schema.json`, `worlds/`) and the seeder that fills a server for UI work: `go run ./tools/mockdata serve` |
| `tools/rehearsal` | The rehearsal of an upgrade, run by `scripts/upgrade-rehearsal.sh <commit>` |
| `docs/` | The generated reference the docs site fetches, maintainer notes and stubs; the user docs live on the company site (CONTRIBUTING.md "Docs") |

## Commands

```sh
make check                 # every lint below, then all Go tests with -race
make test                  # Go tests only
make lint                  # gofmt, vet, wire check, golangci-lint, dead code, sizes, licences, web lint
make lint-dead             # deadcode with and without tests as roots
make gen                   # sqlc, Postgres's SQL, wire_gen.go, TypeScript types, the agent guide, docs/reference
make docs-check            # docs/: links and anchors, names that match the code, the generated reference
make test-postgres CADENZA_TEST_POSTGRES='postgres://postgres:cadenza@localhost:5432/cadenza?sslmode=disable'
cd client && pnpm -r test     # web and phone tests
```

## Boundaries (checked by `make lint`)

- Dependencies point inwards: `domain` ← `usecase` ← `adapters` and `infrastructure`. Only `internal/app`
  imports every layer. The depguard rules in `.golangci.yml` say what each part may import.
- `internal/app/wire.go` lists each layer's `provider.go`; google/wire v0.7.0 writes `internal/app/wire_gen.go`.
  Add a constructor to the right `provider.go`, run `make gen`, commit the result.
- The spec is the contract: a new action starts in `internal/spec`, then `make gen`. Only the adapters
  import it; use cases take and return their own types and `internal/adapters/specmap` maps them.
- Never hand-edit generated files: `wire_gen.go`, `sqlstore/store/db`, `postgres/statements.go`, `api.gen.ts`, `api.later.gen.ts`,
  `internal/guide/`, `skills/cadenza/SKILL.md`, `docs/cadenza.md`, and `docs/reference/` except
  `server-commands.md`.
- The CLI never imports server packages.
- New dead code fails the build; `scripts/deadcode-allow.txt` lists the few exceptions with reasons.

## Changes

- Tests with every change: no network, no services, no sleeps.
- Commit messages are one short plain sentence: `Server: …`, `CLI: …`, `Web: …`.
- One concern per pull request; `make check` passes before you push.
- Pull requests go to `main`, always. Releasing, backporting a fix or sending an update to phones:
  [.claude/skills/release/SKILL.md](.claude/skills/release/SKILL.md). Never push a tag without your human's yes.
