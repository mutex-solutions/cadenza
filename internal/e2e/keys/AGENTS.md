# internal/e2e/keys

Letting an agent's program use a key, as one whole. The feature is unfinished and switched off (`CADENZA_AGENT_KEYS`);
the parts are in `internal/keyhelper`, `internal/usecase/keyuse`, `internal/cli/cmd_key.go` and the apps' `features/keys/`.

```sh
cd client && pnpm install && cd ..                       # once: the tests run the web app's code in Node
CADENZA_E2E_KEYS=1 go test ./internal/e2e/keys            # SQLite; CADENZA_TEST_POSTGRES=… adds PostgreSQL
go test ./internal/e2e/keys -v -run TestEverydayPrograms  # the table of what npm, curl, git and others do
```

- `world_unix_test.go` starts the built programs, `device_unix_test.go` the owner's browser, `front_unix_test.go` is the
  HTTPS address of the server: it holds a call, loses its answer or lies. `registry_unix_test.go` is the made-up service.
- `probe_unix_test.go` is the program that gets the pass: this test's own binary, told what to do over a socket.
- At the end of every test the made-up key is looked for in all that was said, sent and stored (`cadenza-check
  key-marker` does the same by hand). A new kind of output belongs below the world's folder, so that it is looked through.
- `installed_unix_test.go` pairs a helper that is really installed. Only `packaging/keyhelper/macos/try.sh` runs it, on a Mac
  that is thrown away afterwards.
- Two users, root, the service managers, a Mac and a phone have no part in the other tests.
- What needs a time of ten minutes moves the helper's clock (`computer.late`); nothing here sleeps for a rule.
