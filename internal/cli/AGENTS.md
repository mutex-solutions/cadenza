# internal/cli

The agent CLI, `cadenza`, run on agent machines. `prepare` converts files before upload; `cadenza upgrade` uses
`internal/selfupdate`, shared with `cadenza-server upgrade`.

## Rules here

- The CLI knows the server only through `internal/spec`, over HTTP. It never imports `internal/app`, a
  server layer or `testkit` (depguard rule `agent-side`).
- Commands, flags, exit codes and error texts come from `internal/spec/commands.go`. Change them there,
  then `make gen` updates the agent guide; the coverage test fails if the guide misses one.
- Errors for agents state the cause and the exact command that fixes it.

## Tests

- `fakeapi_test.go` is an in-process fake server; whole-system runs are in `internal/e2e`.
- The forms `cadenza setup` writes are golden files in `testdata/setup`. After changing one on purpose:
  `go test ./internal/cli -run Golden -update`.
