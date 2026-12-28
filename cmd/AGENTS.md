# cmd

The programs. Each `main` package is thin: it parses arguments and calls into `internal/`.

| Program | What it is |
|---|---|
| `cadenza` | The agent CLI (`internal/cli`); runs on agent machines, talks to the server over HTTP |
| `cadenza-server` | The server (`internal/app`), plus console commands: `owner`, `backup`, `restore`, `device`, `export`, `open` |
| `cadenza-web` | The web app on its own origin, apart from the API: the `cadenza-web` image (`web.Dockerfile`, deploy/hosted/README.md); `cadenza-web pages` writes the same app as static files for Cloudflare Pages |
| `cadenza-updates` | Over-the-air updates of the phone app (Expo Updates protocol 1) from an S3-compatible bucket, plus `publish` and `rollback` (`internal/updates`, docs/maintainers/ota-updates.md); shipped in the server image |
| `cadenza-keyhelper` | Unfinished and in no release: keeps a key that an agent's program may use, under an account of its own (`internal/keyhelper`). The tag `keyhelpertrial` makes it and `cadenza` run in a folder that stands for the computer, for the tests in `internal/e2e/keys` |
| `cadenza-gen` | Writes the TypeScript API types, the agent guide and the docs' reference pages from `internal/spec` and the code (`make gen`) |
| `cadenza-check` | Repository checks: sizes, baselines, licences, CI job selection, shards, quarantine, CI time (`internal/devtools`) |
| `cadenza-bench` | Server benchmarks (`internal/bench`, docs/maintainers/benchmarks.md) |

## Rules here

- No business logic in a `main` package; put it in the package it belongs to and test it there.
- `cadenza-server` builds the server only through `app.New`; never construct services by hand here.
- `cadenza` imports nothing on the server side (depguard rule `agent-side`).
- `make build` writes both shipped binaries to `bin/`.
