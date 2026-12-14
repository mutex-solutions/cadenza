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
   access, review, catalog,       sqlstore, diskblob, s3, webpush, expopush,
   files, notify, eventlog        fcm, markdown
             │
             ▼
     pure rules: kernel, spec, media, template
```

### The dependency rule

Dependencies point inwards: transport and adapters depend on contexts; contexts depend on nothing
outside themselves except the pure rules.

- **`kernel`** imports only the standard library.
- **Pure rules** (`media`, `template`, `spec`) import the standard library, `kernel` and `media`. They do
  no I/O and are shared by the CLI and the server.
- **A context** imports the standard library, `kernel`, the pure rules and other contexts' top-level
  package (their service API). Never an adapter, `internal/server`, the CLI or an SDK: it declares the
  interface it needs in its `ports.go`, and an adapter implements it.
- **Contexts talk through each other's service API or through events**, never through another context's
  sub-packages or tables. A use case that spans contexts lives in the one that owns the outcome.
- **Adapters** implement ports. They never import `internal/server` or the CLI.
- **The CLI** (`internal/cli`) never links the server or an adapter.
- **`internal/testkit`** wires real in-memory adapters for tests; only test files import it.

These rules are `depguard` rules in [.golangci.yml](.golangci.yml): breaking one fails `make lint` with
the reason and the fix. When you add a context, add it to the `contexts` rule and give it a
`no-internals-of-…` rule.

### Packages

| Package | Kind | Owns |
|---|---|---|
| `internal/kernel` | pure | Ids, error kinds with fix text, secrets, the clock. The glossary is `words.md` here. |
| `internal/spec` | pure | The contract: wire types, routes, agent commands and errors. |
| `internal/media`, `internal/template` | pure | File formats and limits; template blocks and validation. |
| `internal/access` | context | Owner sign-in, machines, pairing, session keys (accounts and roles in v0.2). |
| `internal/review` | context | Artifacts (today "threads"), posts, questions, replies, delivery to agents. Becomes `library` in v0.2. |
| `internal/catalog` | context | The template catalog. |
| `internal/files` | context | Content-addressed files and their limits. |
| `internal/notify` | context | Notifications and push devices. |
| `internal/eventlog` | context | The numbered change log every change appends to, and the live event bus. |
| `internal/adapter/sqlstore` | adapter | SQL storage: `sqlite` and `postgres` (generated from `sqlite`), one conformance suite (`storetest`). |
| `internal/adapter/diskblob`, `internal/adapter/s3` | adapter | File storage on disk or S3. |
| `internal/adapter/webpush`, `expopush`, `fcm` | adapter | Push providers. |
| `internal/adapter/markdown` | adapter | Markdown rendering. |
| `internal/server` | transport | Composition root; `httpapi`, `mcphttp`, the embedded `webapp`. |
| `internal/cli` | program | The agent CLI; `cli/prepare` converts files before upload. |
| `internal/mcptools`, `internal/guide` | shared | MCP tool definitions; the generated agent guide. |
| `internal/testkit`, `internal/e2e` | tests | Test wiring; the whole system in one process. |
| `internal/devtools` | tooling | The size and licence checks behind `cmd/cadenza-check`. |

v0.2 adds the `permission` (levels, grants, hidden, requests) and `sharing` (copies, origins, share hosts)
contexts, and renames `review` to `library`.

### Inside a context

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
| `@cadenza/core` (`web/packages/core`) | API client (types generated from the spec), sync and the live stream, stores, domain rules such as filters and grouping. No DOM, no React. | nothing in the workspace |
| `@cadenza/viewer` (`web/packages/viewer`) | Renders artifacts in the locked-down viewer. | core |
| `apps/web`, `apps/android` | Screens and navigation; they compose the packages. | packages, never each other |

- Import a package by its name (`@cadenza/core`), never a file inside its `src/`.
- Logic lives in `core` as pure functions with unit tests; components render what they are given and
  never call `fetch`.
- Inside an app, folders are by feature (`src/features/library/…`), not by kind.

These rules are in [web/.dependency-cruiser.cjs](web/.dependency-cruiser.cjs) (`pnpm lint:imports`).

## Where new code goes

| You are adding… | It goes in… |
|---|---|
| A new API call or agent command | `internal/spec` first, then the owning context's service, then `make gen` |
| A rule about artifacts, access or sharing | The owning context's aggregate, with a pure test |
| Something a context needs from the outside world | An interface in its `ports.go`, implemented in `internal/adapter/…`, wired in `internal/server` |
| A database query | `internal/adapter/sqlstore`, in the file for its aggregate, with a `storetest` case |
| A small shared Go helper | A small package named for what it does (`kernel/ids`, `httpx`), never `utils` |
| Shared TypeScript logic | `@cadenza/core`, as a pure function with a unit test |
| A screen | The app's `src/features/<feature>/` |
| A repository check | `internal/devtools`, run by `cmd/cadenza-check` |
