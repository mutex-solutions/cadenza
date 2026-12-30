# Architecture

How the code is laid out, which part may depend on which, and where new code goes. The rules here are
checked by CI (`make lint`); [CONTRIBUTING.md](CONTRIBUTING.md) has the rest of the code guidelines. The
words used in names are in [internal/kernel/words.md](internal/kernel/words.md).

## The big picture

One Go module with two programs, and one pnpm workspace with the apps:

- `cmd/cadenza`: the CLI that agents run on their machines. It talks to the server over HTTP only.
- `cmd/cadenza-server`: the server, with the web app embedded.
- `client/`: the web app, the Android app and the packages they share.

`internal/spec` is the contract between them: every API call and agent command is defined there once, and
routes, CLI commands, MCP tools, TypeScript types and the agent guide are generated from it (`make gen`).
New actions start in the spec.

## Server: layers, with the bounded contexts inside them

The server is laid out by layer first, and inside each layer by **bounded context**: a part
of the product with its own rules and words (`access`, `account`, `library`, `permission`, `catalog`,
`files`, `notify`, `eventlog`, `legal`, `links`, `fileshare`, `sharing`).

```
internal/
  domain/           entities and rules with no I/O (see the dependency rule below)
  usecase/<ctx>/    one package per context: its services (use cases), aggregates and ports
  adapters/         inbound: httpapi (the HTTP API), mcphttp (MCP), webapp, observe
  infrastructure/   outbound: persistence/sqlstore, blob/, push/, mail/, oidc, webauthn, markdown, backup
  pkg/              small shared helpers, each named for what it does
  app/              the composition root: configuration, wire, HTTP routing, background jobs
```

```
                    internal/app  (composition root: wire.go → wire_gen.go)
                    │            │             │
                    ▼            ▼             ▼
   adapters (HTTP, MCP) ──► usecase ◄── infrastructure   (implements the use cases' ports)
                               │
                               ▼
                    domain, and the pure rules: kernel, media, template, cadenzafile

   spec (the API contract) is imported by the adapters, never by the use cases or the infrastructure
```

Each layer has a `provider.go` with one `wire.NewSet` of its constructors: `infrastructure.ProviderSet`
opens storage and binds the adapters to the ports, `usecase.ProviderSet` builds every context's service,
`adapters.ProviderSet` builds the API and MCP handlers. `internal/app/wire.go` (build tag `wireinject`)
lists the sets; [google/wire](https://github.com/google/wire) v0.7.0 writes the constructor calls into
the committed `internal/app/wire_gen.go`. Never edit that file: change a provider, then run `make gen`.
`make lint` runs `wire check`, so a missing or ambiguous provider fails at build time, not at start-up.
The server, the end-to-end tests and the benchmarks all build the server through `app.New`, so there is
one wiring.

### The dependency rule

Dependencies point inwards: adapters and infrastructure depend on the use cases; use cases depend on the
domain and the pure rules; the domain depends on nothing but the standard library and `kernel`.
Only `internal/domain/keydomain` may also import `internal/pkg/keywire` for signed requests and their shared limits.
Each rule below is a `depguard` rule in [.golangci.yml](.golangci.yml), applied to every file of the package and its
sub-directories except tests; breaking one fails `make lint` with the reason and the fix.

| Code | May import | Never imports | depguard rule |
|---|---|---|---|
| `internal/kernel` | the standard library | anything else | `kernel` |
| `internal/media`, `template`, `spec`, `cadenzafile` (pure rules: no I/O, shared by CLI and server) | the standard library, `kernel`, `media` | anything else | `pure-rules` |
| `internal/domain/…` | the standard library, `kernel`; `keydomain` alone also `keywire` | anything else | `domain`, `keydomain` |
| `internal/usecase/…` | the standard library, `kernel`, `media`, `template`, `cadenzafile`, `domain`, `pkg`, other contexts' top-level package (their service API), `google/wire` in `provider.go`; `access` alone also `x/crypto/argon2` | `spec`, adapters, infrastructure, `internal/app`, the CLI, `testkit` | `usecase` |
| Another context's sub-packages | — | — (from outside that context) | `no-internals-of-…` |
| `internal/adapters/…` (HTTP, MCP, web app) | use cases, `domain`, `spec` (mapped in `adapters/specmap`), `kernel`, `pkg`, SDKs | infrastructure (only `internal/app` wires it), `internal/app`, the CLI, `testkit` | `adapters` |
| `internal/infrastructure/…` | use cases (to implement their ports), `domain`, `kernel`, `pkg`, SDKs | `spec`, adapters, `internal/app`, the CLI, `testkit` | `infrastructure` |
| `internal/app` (composition root) | every server layer | the CLI, `testkit` | `app` |
| `internal/bench/…`, `cmd/cadenza-bench` (server benchmarks) | use cases, infrastructure, `internal/app`, `spec`, `kernel` | `testkit`, the CLI; and nothing else imports them | `bench`, `no-bench-in-product` |
| `internal/updates/…`, `cmd/cadenza-updates` (the phone app's update service) | the standard library, the AWS S3 SDK | any Cadenza layer; and nothing else imports them | `updates`, `no-updates-in-server` |
| `cmd/cadenza-web` (the web app image's program) | the standard library, `internal/adapters/webapp` | anything else | `web-image` |
| `internal/cli`, `internal/mcptools`, `cmd/cadenza` (run on agent machines) | `spec`, `kernel`, the pure rules, `guide`, `mcptools`, SDKs | `internal/app`, any server layer, `testkit` | `agent-side` |

- A use case declares the interface it needs in its `ports.go` (consumer side); infrastructure implements it.
- **Contexts talk through each other's service API or through events**, never through another context's
  repositories, sub-packages or tables. A use case that spans contexts lives in the one that owns the
  outcome. (Tables are not checked by a tool; review checks them.)
- Values the CLI and the server must agree on (limits, the `latest` thread) live in `internal/spec`; the
  server keeps its own copy in the domain or the use case, with the same value.
- **Use cases take and return their own types** (`<topic>_io.go` in each context; plain values such as
  levels, statuses and event names in `internal/domain/<context>domain`). They keep the JSON field names of
  the contract because some are stored or exported as JSON. `internal/adapters/specmap` converts between
  them and `spec`, one file per context, so `spec` appears only in the adapters.
- **`internal/testkit`** wires real in-memory adapters for tests; only test files import it, and test
  files are exempt from the rules above for that reason.

When you add a context, add it to the `agent-side` deny list and give it a `no-internals-of-…` rule.

### Packages

| Package | Layer | Owns |
|---|---|---|
| `internal/kernel` | pure | Ids, error kinds with fix text, secrets, the clock. The glossary is `words.md` here. |
| `internal/spec` | pure | The contract: wire types, routes, agent commands and errors. |
| `internal/media`, `internal/template`, `internal/cadenzafile` | pure | File formats and limits; template blocks and validation; the signed `.cadenza` file. |
| `internal/usecase/access` | use case | Owner sign-in, machines, pairing, session keys. |
| `internal/usecase/account` | use case | How the server runs and who has a workspace: Local or Public mode, accounts and roles, invites, quotas, reports and the admins' log, and export and import of one account. Sign-in methods call its hooks (`Create`, `AcceptInvite`, `ByEmail`, `CheckSignIn`). |
| `internal/usecase/library` | use case | Artifacts (in the code still "threads"), posts, questions, replies, delivery to agents, stars, your uploads, canvases and drafts, the library in pages ([Find things in the library](https://mutex.solutions/docs/cadenza/use/find-things-in-the-library/)). |
| `internal/usecase/permission` | use case | Who can read what: the access level, per-artifact rules and Hidden, grants, access requests and mutes. “Agents on one computer” applies only to the owner’s agents, not to the agents of invited people. Every agent read asks its `Policy`; `spec.Endpoint.Guard` says how each call is checked ([Access](https://mutex.solutions/docs/cadenza/use/control-what-agents-can-read/)). |
| `internal/usecase/catalog` | use case | The template catalog. |
| `internal/usecase/files` | use case | Content-addressed files and their limits. |
| `internal/usecase/fileshare` | use case | Export and opening of signed `.cadenza` files. |
| `internal/usecase/notify` | use case | Notifications and push devices. |
| `internal/usecase/eventlog` | use case | The numbered change log every change appends to, and the live event bus. |
| `internal/usecase/legal` | use case | What a public server owes: the terms people accept, reports, takedowns and counter-notices (the 451 for content taken down). |
| `internal/usecase/sharing` | use case | Access to the same artifact (people, roles, invitations, links and leaving), and copies: share hosts and host keys, public pages at `/p/` (end, switch, new address, telling people), copies sent to a person at `/s/` with their consent (requests, contacts, blocks, invites), Keep up to date, and agents' `hosts` / `share` with the owner's OK. Reports and the "stop all invites" list are the account context's. |
| `internal/domain/sharingdomain` | domain | Sharing's rules with no I/O: hosts, keys, what a sender keeps of a copy and may see, a recipient's answers, handles and look-alikes, invites and their limits, publish requests. |
| `internal/usecase/links` | use case | Addresses (R45–R47): the canonical `/a/`, `/p/`, `/s/` links, what a pasted link points at (`links/resolve`) and the app-link files under `/.well-known/`. |
| `internal/adapters/httpapi`, `internal/adapters/mcphttp` | adapter (in) | The HTTP API and the MCP endpoint: spec in, use case called, spec out. The API's route tables are `routes_*.go` and `handlers_*.go`, one per area. |
| `internal/adapters/specmap` | adapter (in) | Converts the contract's types to the use cases' and back (`XFromSpec`, `XToSpec`). |
| `internal/domain/permissiondomain` | domain | Access levels, per-artifact rules, grants, the `Policy` that decides what an agent may read. |
| `internal/adapters/webapp` | adapter (in) | The embedded web app, served pre-compressed. The page for keys for agents (`keyspage.go`) is built and served also while they are switched off, always with its own strict policy: one build serves every server, and only the app asks a server whether it has them. It costs about 70 KB of memory. |
| `internal/adapters/publicpage` | adapter (in) | The script-free pages at `/p/`, `/s/`, `/l/` and `/invites/` that people read without the app. |
| `internal/adapters/observe` | adapter (in) | Request ids, one log line and metrics per request, the Prometheus text format. |
| `internal/infrastructure/persistence/sqlstore` | adapter (out) | SQL storage: `store` is the code both engines share, `sqlite` and `postgres` open it, one conformance suite (`storetest`). On SQLite, writes queue in Go for one writer connection, reads use their own pool, and a background checkpointer keeps the write-ahead log short. |
| `internal/infrastructure/blob/diskblob`, `blob/s3` | adapter (out) | File storage on disk or S3. |
| `internal/infrastructure/push/webpush`, `relaypush`, `expopush`, `fcm` | adapter (out) | Push providers: Web Push (also UnifiedPush), the push relay for the official apps (`internal/testkit/relaytest` is a Go stand-in of the relay for tests). |
| `internal/infrastructure/mail/smtpmail` | adapter (out) | Email over SMTP (invites, sign-in links): `account.Mailer`. |
| `internal/infrastructure/hostclient` | adapter (out) | Calls a share host's `incoming-*` API with a host key (`sharing.Remote`). |
| `internal/infrastructure/oidc`, `webauthn` | adapter (out) | SSO and passkeys for signing in. |
| `internal/infrastructure/markdown` | adapter (out) | Markdown rendering. |
| `internal/infrastructure/discovery` | adapter (out) | LAN discovery: pure UDP multicast protocol (`discovery`) and the UDP socket (`discovery/transport`), answering app probes with a LAN-only announcement ([docs/maintainers/lan-discovery.md](docs/maintainers/lan-discovery.md)). |
| `internal/infrastructure/updatecheck` | adapter (out) | The request of the daily update check: `account.Updates` ([docs/update-check.md](docs/update-check.md)); `maskkey` hides a release's signing key in its source. |
| `internal/infrastructure/backup` | tooling | `cadenza-server backup` and `restore`: the archive, its manifest and checksums; the engines' copies live in `sqlstore`. |
| `internal/app` | composition root | Configuration from `CADENZA_*`, the wire injector, HTTP routing and middleware, `/healthz` and `/metrics`, background jobs (sweeps, pruning). |
| `internal/cli` | program | The agent CLI; `cli/prepare` converts files before upload. |
| `internal/pkg/filelock` | shared | A file lock the system drops with its process: the SQLite writer claim and the CLI's settings and session keys. |
| `internal/selfupdate` | shared | Replaces a running binary with a checked release: `cadenza upgrade` and `cadenza-server upgrade`. |
| `internal/mcptools`, `internal/guide` | shared | MCP tool definitions; the generated agent guide and skill. |
| `internal/testkit`, `internal/e2e` | tests | Test wiring; the whole system in one process. |
| `internal/bench` | tooling | Server benchmarks: data set, harness, statistics, budgets, PR comparison ([docs/maintainers/benchmarks.md](docs/maintainers/benchmarks.md)). |
| `internal/updates` | program | The phone app's over-the-air update service and publisher (`cmd/cadenza-updates`, Expo Updates protocol 1, [docs/maintainers/ota-updates.md](docs/maintainers/ota-updates.md)); `updates/s3store` keeps its bucket. |
| `internal/devtools` | tooling | The checks behind `cmd/cadenza-check`: sizes, file names, baselines, licences, and CI's job selection, test shards, flaky-test quarantine and CI time (CONTRIBUTING.md "CI"). |

`library` was called `review` in v0.1.

### Inside a context

A context's package in `internal/usecase/<context>/` holds:

```
internal/usecase/<context>/
  doc.go          what this context is, in a few lines
  <aggregate>.go  an aggregate: its invariants, no I/O; constructors validate, fields are unexported
  service.go      use cases, one method per spec action; transactions here
  <topic>_io.go   the inputs and outputs of its actions (no spec types)
  ports.go        the interfaces it needs (Store, Clock, Events), owned here
  errors.go       its error kinds, with fix text
  *_test.go       pure tests with hand-written fake ports
```

Aggregates with no I/O move to `internal/domain/<context>` as they are touched. SQL lives only in
`internal/infrastructure/persistence/sqlstore`, split by aggregate. Every error that reaches a person or an
agent has a `kernel` kind and fix text. `ctx` is the first argument of anything that does I/O.

## Web and phone: packages with one job each

| Package | Job | May import |
|---|---|---|
| `@cadenza/app-transport` (`client/packages/app-transport`) | Talking to a server: the client over the endpoint table and types generated from the spec (`@cadenza/app-transport/api`), uploads, sync and the live stream, the offline copy. No DOM, no React. | nothing in the workspace |
| `@cadenza/app-state` (`client/packages/app-state`) | What the apps share beyond transport: the stores (library, sources, settings) and the rules both apps follow, such as filters, grouping, row wording, links and sign-in. No DOM, no React. | app-transport |
| `@cadenza/tokens`, `@cadenza/keys`, `@cadenza/strings` | Theme and font tokens, the key registry, every user-facing sentence. | nothing in the workspace |
| `@cadenza/ui-web` (`client/packages/ui-web`) | Web building blocks: Menu, Dialog, Toast. | app-transport, app-state, tokens, keys, strings |
| `@cadenza/viewer` (`client/packages/viewer`) | Renders artifacts in the locked-down viewer. | app-transport, app-state, tokens |
| `apps/web`, `apps/mobile` | Screens and navigation; they compose the packages. | packages, never each other |
| `services/relay` | The push relay, a Cloudflare Worker: forwards a kind, an id and a count from servers to Apple and Google, and a title and body unless the owner chose "No names"; never the work. `pnpm dev` runs it locally under Node. | nothing in the workspace |
| `tools/bundle-size` | Build tooling: compresses the web build and checks the bundle budgets (CONTRIBUTING.md). It lives here, not in `internal/devtools`, because it reads the web build and uses Node's Brotli. | nothing in the workspace |

- Import a package by its name (`@cadenza/app-state`), never a file inside its `src/`.
- Logic lives in `app-state` as pure functions with unit tests; components render what they are given and
  never call `fetch`.
- Inside an app, folders are by feature (`src/features/library/…`), not by kind. This is the v0.2
  target: today's apps still use `components/` and `pages/`, and nothing checks folders yet.

[client/.dependency-cruiser.cjs](client/.dependency-cruiser.cjs) (`pnpm lint:imports`) checks: packages never
import apps; apps never import each other; nobody imports another package's `src/` except its
`index.ts` (or an entry in its exports map); `app-transport` and `app-state` import no React or React Native;
`app-transport` imports no other workspace package and `app-state` only `app-transport`; `viewer` imports only
`app-transport`, `app-state` and `tokens`; no import cycles; every import resolves. `knip` (`pnpm lint:dead`)
fails on unused files, exports and dependencies, also in production mode. "Logic in `app-state`" and
"components never call `fetch`" are checked in review.

## Where new code goes

| You are adding… | It goes in… |
|---|---|
| A new API call or agent command | `internal/spec` first, then the owning context's service in `internal/usecase/<context>`, its inputs and outputs in the context's `<topic>_io.go`, the mapping in `internal/adapters/specmap`, the handler in `internal/adapters/httpapi`, then `make gen` |
| A rule about artifacts, access or sharing | The owning context's aggregate (`internal/domain/<context>domain` when it has no I/O), with a pure test |
| Something a context needs from the outside world | An interface in its `ports.go`, implemented in `internal/infrastructure/…`, added to `internal/infrastructure/provider.go`, then `make gen` |
| A new service or constructor | The layer's `provider.go`, then `make gen` (regenerates `internal/app/wire_gen.go`) |
| A database query | `internal/infrastructure/persistence/sqlstore`, in the file for its aggregate, with a `storetest` case |
| A background job | `internal/app`, started by `Server.Run` and stopped with it |
| A small shared Go helper | A small package in `internal/pkg` named for what it does, never `utils` |
| Shared TypeScript logic | `@cadenza/app-state`, as a pure function with a unit test |
| A screen | The app's `src/features/<feature>/` |
| A repository check | `internal/devtools`, run by `cmd/cadenza-check` |
