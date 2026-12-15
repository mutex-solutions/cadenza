# internal/usecase

The bounded contexts' use cases: one package per context (`access`, `account`, `library`, `permission`,
`catalog`, `files`, `fileshare`, `notify`, `eventlog`, `legal`, `links`, `sharing`). The files at this level only wire
them: `provider.go` is the wire set, `settings.go` what the use cases need from the configuration, and one
file per group of constructors.

## Reading a context

1. `doc.go`: what the context owns.
2. `ports.go` (and `*_ports.go`): the interfaces it needs from storage and the outside world.
   `*_io.go`: the inputs and outputs of its actions.
3. `service.go`: the service and its constructor; then one file per group of actions.
4. The aggregates (`artifact.go`, `grant.go`, …): their rules, no I/O.

## Rules here

- A service method is one spec action. It opens the transaction and appends its events inside it.
- To call another context, take its `*Service` (or a small port it satisfies) in the constructor; never its
  store. `library.Artifacts` is the one adapter a context offers another over its own store.
- A new constructor goes in `provider.go` (use `wire.Struct` for a ports struct when it needs more than six
  inputs), then `make gen`.
- Tests use the real context with hand-written fakes for its ports; `internal/testkit` gives in-memory SQLite
  when a test needs real storage.

## Traps

- Never import `spec`: a service takes and returns the context's own types (`<topic>_io.go`), and
  `internal/adapters/specmap` maps them. They keep their JSON tags: some are stored or exported as JSON, so a
  renamed tag changes data on disk.
- Aggregates with no I/O move to `internal/domain/<context>domain` when touched; keep them free of ports.
- `eventlog.Bus` orders events in one process: only the server that holds the writer claim publishes.
