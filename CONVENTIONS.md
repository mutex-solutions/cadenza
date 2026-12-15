# Conventions

The rules every server change follows. [ARCHITECTURE.md](ARCHITECTURE.md) has the layout and the import rules;
[CONTRIBUTING.md](CONTRIBUTING.md) has sizes, tests, tooling and CI. Lint checks what it can; review checks the rest.

## Contract first

- Every API call, agent command, flag, exit code and error starts in `internal/spec`. Then `make gen` writes
  the routes, the TypeScript types and the agent guide, and the CLI and MCP tools follow.
- The guide is product surface: an agent with no other context must understand the new text.

## Layers

- **Handlers hold no business logic and no SQL.** A handler in `internal/adapters` reads the request, calls one
  use case and writes the answer. Mapping between spec types and use-case types belongs there, in `internal/adapters/specmap`;
  a use case never imports `spec` (depguard `usecase`).
- **Use cases know nothing about HTTP.** No `net/http`, status codes, cookies or headers in `internal/usecase`.
  They return `kernel` errors; the adapter turns a kind into a status.
- **Authorization is declared on the route.** Each endpoint's `spec.Endpoint.Guard` says who may call it, and
  the guard tests fail on a route without one. Use cases still check what the caller may see.
- **Events are written in the same transaction as the change.** Every change appends to the event log inside
  the store transaction that makes it, so the log and the data never disagree.
- **Anything the caller cannot see is 404, never 403.** A caller must not learn that something exists from the
  answer. 403 is only for things the caller can already see.
- **Interfaces are declared by the consumer.** A use case names what it needs in its `ports.go`, ideally one to
  three methods; infrastructure implements it. Constructors return concrete types.
- **Contexts talk through services or events**, never through another context's repository or tables.

## Errors and context

- Every error that reaches a person or an agent has a `kernel` kind and fix text (the exact command, where
  there is one).
- Wrap with `%w` and inspect with `errors.Is` and `errors.As`; never compare strings. No `panic` outside
  start-up. Never drop an error silently.
- `ctx` is the first argument of anything that does I/O. Every goroutine has an owner that stops it.

## Files and comments

- One purpose per file, named for it; more, smaller files are better than one that does two things.
- Each package has its package comment in `doc.go`. Exported identifiers have doc comments.
- Comments explain a non-obvious why: an ordering, a race, a workaround with its issue. Never what the code
  does, never a changelog, never commented-out code.
- No `utils`, `helpers`, `common` or `misc` packages or files. A shared helper lives in a small package named
  for what it does (in `internal/pkg` when the server layers share it).

## Dead code

- `make lint-dead` runs `deadcode` with and without tests as roots; code that only tests reach is dead too.
  Delete it, or move a test helper into a `_test.go` file.
- A genuine exception (a test-support package, a test seam) goes in `scripts/deadcode-allow.txt` with its
  reason. `unused` and `unparam` run in golangci-lint; a suppression names the linter and the reason.

## Wiring

- The server is built by google/wire v0.7.0. To add a service or adapter, write its constructor, add it to
  the layer's `provider.go` set (with `wire.Bind` when a port takes it), and run `make gen`.
- `internal/app/wire_gen.go` is generated and committed; never edit it. `make lint` runs `wire check`.
- Settings reach a layer through that layer's `Settings` struct, filled from the configuration in
  `internal/app/provider.go`; lower layers never read the environment.
