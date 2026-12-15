# Architecture

How the code is laid out, which part may depend on which, and where new code goes. The rules here are
checked by CI (`make lint`); [CONTRIBUTING.md](CONTRIBUTING.md) has the rest of the code guidelines. The
words used in names are in [internal/kernel/words.md](internal/kernel/words.md).

## The big picture

One Go module with two programs, and one pnpm workspace with the apps:

- `cmd/cadenza`: the CLI that agents run on their machines. It talks to the server over HTTP only.
- `cmd/cadenza-server`: the server, with the web app embedded.
- `web/`: the web app, the Android app and the packages they share.

`internal/spec` is the contract between them: every API call and agent command is defined there once, and
routes, CLI commands, MCP tools, TypeScript types and the agent guide are generated from it (`make gen`).
New actions start in the spec.

## Server: bounded contexts, ports and adapters

The server is split into **bounded contexts**, each one package that owns part of the product, its rules
and its use cases. Around them sit the **adapters** (storage, file storage, push, Markdown), and
`internal/server`, which wires everything together and speaks HTTP and MCP.

```
           internal/server  (composition root, HTTP, MCP, web app)
             │        │
             ▼        ▼
     contexts ◄── adapters        (adapters implement the contexts' ports)
   access, library, permission,   sqlstore, diskblob, s3, webpush, expopush,
   catalog, files, notify,        fcm, markdown
   eventlog, legal, links
             │
             ▼
     pure rules: kernel, spec, media, template
```

### The dependency rule

Dependencies point inwards: transport and adapters depend on contexts; contexts depend on nothing
outside themselves except the pure rules. Each rule below is a `depguard` rule in
[.golangci.yml](.golangci.yml), applied to every file of the package and its sub-directories except
tests; breaking one fails `make lint` with the reason and the fix.

| Code | May import | Never imports | depguard rule |
|---|---|---|---|
| `internal/kernel` | the standard library | anything else | `kernel` |
| `internal/media`, `template`, `spec` (pure rules: no I/O, shared by CLI and server) | the standard library, `kernel`, `media` | anything else | `pure-rules` |
| A context: `access`, `account`, `library`, `permission`, `catalog`, `files`, `notify`, `eventlog`, `legal`, `links` | the standard library, `kernel`, the pure rules, other contexts' top-level package (their service API); `access` alone also `x/crypto/argon2` | adapters, `internal/server`, the CLI, `testkit`, any other module | `contexts`, `access-context` |
| Another context's sub-packages | — | — (from outside that context) | `no-internals-of-…` |
| `internal/adapter/…` | anything it needs to implement a port | `internal/server`, the CLI, `testkit` | `adapters` |
| `internal/server/httpapi`, `mcphttp` (transport) | contexts, `spec`, `kernel`, SDKs | adapters (only `internal/server`, the composition root, wires them), the CLI, `testkit` | `transport` |
| `internal/bench/…`, `cmd/cadenza-bench` (server benchmarks) | contexts, adapters, `internal/server`, `spec`, `kernel` | `testkit`, the CLI; and nothing else imports them | `bench`, `no-bench-in-product` |
| `internal/cli`, `internal/mcptools`, `cmd/cadenza` (run on agent machines) | `spec`, `kernel`, the pure rules, `guide`, `mcptools`, SDKs | `internal/server`, adapters, `testkit`, any context | `agent-side` |

- A context declares the interface it needs in its `ports.go`; an adapter implements it.
- **Contexts talk through each other's service API or through events**, never through another context's
  sub-packages or tables. A use case that spans contexts lives in the one that owns the outcome. (Tables
  are not checked by a tool; review checks them.)
- Values the CLI and the server must agree on (limits, the `latest` thread) live in `internal/spec`.
- **`internal/testkit`** wires real in-memory adapters for tests; only test files import it, and test
  files are exempt from the rules above for that reason.

When you add a context, add it to the `contexts` rule's files and allow list, to `agent-side`'s deny list,
and give it a `no-internals-of-…` rule.

### Packages

| Package | Kind | Owns |
|---|---|---|
| `internal/kernel` | pure | Ids, error kinds with fix text, secrets, the clock. The glossary is `words.md` here. |
| `internal/spec` | pure | The contract: wire types, routes, agent commands and errors. |
| `internal/media`, `internal/template` | pure | File formats and limits; template blocks and validation. |
| `internal/access` | context | Owner sign-in, machines, pairing, session keys. |
| `internal/account` | context | How the server runs and who has a workspace (ADR-0011): Local or Public mode, accounts and roles, invites, quotas, reports and the admins' log, and export and import of one account. Sign-in methods call its hooks (`Create`, `AcceptInvite`, `ByEmail`, `CheckSignIn`). |
| `internal/library` | context | Artifacts (in the code still "threads"), posts, questions, replies, delivery to agents, stars, your uploads, canvases and drafts, the library in pages ([docs/library.md](docs/library.md)). |
| `internal/permission` | context | Who can read what (ADR-0001): the access level, per-artifact rules and Hidden, grants, access requests and mutes. Every agent read asks its `Policy`; `spec.Endpoint.Guard` says how each call is checked ([docs/permissions.md](docs/permissions.md)). |
| `internal/catalog` | context | The template catalog. |
| `internal/files` | context | Content-addressed files and their limits. |
| `internal/notify` | context | Notifications and push devices. |
| `internal/eventlog` | context | The numbered change log every change appends to, and the live event bus. |
| `internal/legal` | context | What a public server owes: the terms people accept, reports, takedowns and counter-notices (the 451 for content taken down). |
| `internal/links` | context | Addresses (R45–R47): the canonical `/a/`, `/p/`, `/s/` links, what a pasted link points at (`links/resolve`), Open in Cadenza (`cadenza://open?url=…`) and the app-link files under `/.well-known/`. |
| `internal/adapter/sqlstore` | adapter | SQL storage: `sqlite` and `postgres` (generated from `sqlite`), one conformance suite (`storetest`). On SQLite, writes queue in Go for one writer connection, reads use their own pool, and a background checkpointer keeps the write-ahead log short. |
| `internal/adapter/diskblob`, `internal/adapter/s3` | adapter | File storage on disk or S3. |
| `internal/adapter/webpush`, `expopush`, `fcm` | adapter | Push providers. |
| `internal/adapter/smtpmail` | adapter | Email over SMTP (invites; sign-in links later): `account.Mailer`. |
| `internal/adapter/markdown` | adapter | Markdown rendering. |
| `internal/server` | transport | Composition root; `httpapi`, `mcphttp`, the embedded `webapp`; `/healthz` and `/metrics`. |
| `internal/server/observe` | transport | Request ids, one log line and metrics per request, the Prometheus text format. |
| `internal/server/backup` | tooling | `cadenza-server backup` and `restore`: the archive, its manifest and checksums; the engines' copies live in `sqlstore`. |
| `internal/cli` | program | The agent CLI; `cli/prepare` converts files before upload; `cli/selfupdate` is `cadenza upgrade`. |
| `internal/mcptools`, `internal/guide` | shared | MCP tool definitions; the generated agent guide and skill. |
| `internal/testkit`, `internal/e2e` | tests | Test wiring; the whole system in one process. |
| `internal/bench` | tooling | Server benchmarks: data set, harness, statistics, budgets, PR comparison ([docs/benchmarks.md](docs/benchmarks.md)). |
| `internal/devtools` | tooling | The checks behind `cmd/cadenza-check`: sizes, baselines, licences, and CI's job selection, test shards, flaky-test quarantine and CI time (CONTRIBUTING.md "CI"). |

v0.2 adds the `sharing` context (copies, origins, share hosts).
`library` was called `review` in v0.1.

### Inside a context (the v0.2 target)

Today's contexts are single packages that mix these roles; they move to this shape as they are touched
in v0.2, starting with `library` and the new contexts. Nothing checks the file layout yet.

```
internal/<context>/
  doc.go        what this context is, in a few lines
  <aggregate>.go  the aggregate: its invariants, no I/O; constructors validate, fields are unexported
  service.go    use cases, one method per spec action; transactions here
  ports.go      the interfaces it needs (Store, Clock, Events), owned here
  errors.go     its error kinds, with fix text
  *_test.go     pure domain tests with hand-written fake ports
```

SQL lives only in `internal/adapter/sqlstore`, split by aggregate. Every error that reaches a person or an
agent has a `kernel` kind and fix text. `ctx` is the first argument of anything that does I/O.

## Web and phone: packages with one job each

| Package | Job | May import |
|---|---|---|
| `@cadenza/app-transport` (`web/packages/app-transport`) | Talking to a server: the client over the endpoint table and types generated from the spec (`@cadenza/app-transport/api`), uploads, sync and the live stream, the offline copy. No DOM, no React. | nothing in the workspace |
| `@cadenza/app-state` (`web/packages/app-state`) | What the apps share beyond transport: the stores (library, sources, settings) and the rules both apps follow, such as filters, grouping, row wording, links and sign-in. No DOM, no React. | app-transport |
| `@cadenza/tokens`, `@cadenza/keys`, `@cadenza/strings` | Theme and font tokens, the key registry, every user-facing sentence. | nothing in the workspace |
| `@cadenza/ui-web` (`web/packages/ui-web`) | Web building blocks: Menu, Dialog, Toast. | app-transport, app-state, tokens, keys, strings |
| `@cadenza/viewer` (`web/packages/viewer`) | Renders artifacts in the locked-down viewer. | app-transport, app-state, tokens |
| `apps/web`, `apps/mobile` | Screens and navigation; they compose the packages. | packages, never each other |
| `tools/bundle-size` | Build tooling: compresses the web build and checks the bundle budgets (CONTRIBUTING.md). It lives here, not in `internal/devtools`, because it reads the web build and uses Node's Brotli. | nothing in the workspace |

- Import a package by its name (`@cadenza/app-state`), never a file inside its `src/`.
- Logic lives in `app-state` as pure functions with unit tests; components render what they are given and
  never call `fetch`.
- Inside an app, folders are by feature (`src/features/library/…`), not by kind. This is the v0.2
  target: today's apps still use `components/` and `pages/`, and nothing checks folders yet.

[web/.dependency-cruiser.cjs](web/.dependency-cruiser.cjs) (`pnpm lint:imports`) checks: packages never
import apps; apps never import each other; nobody imports another package's `src/` except its
`index.ts` (or an entry in its exports map); `app-transport` and `app-state` import no React or React Native;
`app-transport` imports no other workspace package and `app-state` only `app-transport`; `viewer` imports only
`app-transport`, `app-state` and `tokens`; no import cycles; every import resolves. `knip` (`pnpm lint:dead`)
fails on unused files, exports and dependencies, also in production mode. "Logic in `app-state`" and
"components never call `fetch`" are checked in review.

## Where new code goes

| You are adding… | It goes in… |
|---|---|
| A new API call or agent command | `internal/spec` first, then the owning context's service, then `make gen` |
| A rule about artifacts, access or sharing | The owning context's aggregate, with a pure test |
| Something a context needs from the outside world | An interface in its `ports.go`, implemented in `internal/adapter/…`, wired in `internal/server` |
| A database query | `internal/adapter/sqlstore`, in the file for its aggregate, with a `storetest` case |
| A small shared Go helper | A small package named for what it does (`kernel/ids`, `httpx`), never `utils` |
| Shared TypeScript logic | `@cadenza/app-state`, as a pure function with a unit test |
| A screen | The app's `src/features/<feature>/` |
| A repository check | `internal/devtools`, run by `cmd/cadenza-check` |
