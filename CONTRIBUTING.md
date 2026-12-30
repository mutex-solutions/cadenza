# Contributing

## Development

Requires Go 1.26 or later. The web and Android apps need Node 24 and pnpm 12.

```sh
git clone https://github.com/mutex-solutions/cadenza.git
cd cadenza
(cd client && pnpm install)
make check                  # every lint and check below, then all Go tests with -race
cd client && pnpm -r test
```

`make lint` runs the checks alone: gofmt, go vet, `wire check`, golangci-lint and dead code (`lint-go`, which
runs `lint-dead`); file and function sizes, file names and dependency licences (`lint-repo`); ESLint, import boundaries,
duplicates and Prettier (`lint-web`). CI runs
the same checks in its first jobs, so the first failure shows in about a minute (see [CI](#ci)).

Tests need no network and no services: storage tests run on in-memory SQLite, object storage and push providers are
faked with `httptest`. To also run the storage tests on Postgres:

```sh
docker run -d --rm -p 5432:5432 -e POSTGRES_PASSWORD=cadenza -e POSTGRES_DB=cadenza postgres:18
make test-postgres CADENZA_TEST_POSTGRES='postgres://postgres:cadenza@localhost:5432/cadenza?sslmode=disable'
```

`internal/e2e` runs the whole system in one process (real server, real CLI, real HTTP and disk storage) through
the plan's done-when scenario. With `CADENZA_PERF=1` it also checks the performance budgets (inbox and thread
reads under 25 ms, idle memory under 60 MB, a templated `cadenza post` under 300 ms); CI runs them on every push.

To try the whole product the way people run it (Local, self-hosted Public with SSO and email, and the hosted
shape), start a seeded stack with `scripts/modes/` and run the smoke, Playwright and phone checks against it:
[docs/maintainers/testing-modes.md](docs/maintainers/testing-modes.md).

## How the code is organised

See [ARCHITECTURE.md](ARCHITECTURE.md): the layers and bounded contexts, the dependency rule, the package table
and where new code goes; [CONVENTIONS.md](CONVENTIONS.md) for the rules every change follows; and
[AGENTS.md](AGENTS.md) for the short map coding agents read first. Names come from the word list in [internal/kernel/words.md](internal/kernel/words.md).

## Code guidelines

The goal is code a stranger can open, understand and change safely. Each rule is checked by CI or answered in
review. If a rule and good sense disagree, say why in the PR and propose changing the rule, rather than
quietly breaking it.

### Size and shape (checked by `cadenza-check size` and golangci-lint)

| Limit | Soft (warning) | Hard (fails) |
|---|---|---|
| File (source) | 300 lines | 500 lines |
| File (tests) | 600 lines | 900 lines |
| Function | 50 lines | 80 lines |
| React component | 150 lines | 250 lines |
| Cyclomatic complexity | 10 | 15 |
| Function arguments | 4 | 6 (use a struct or an options object) |

- Generated files (marked `// Code generated … DO NOT EDIT.`) and test data (`testdata/`) are exempt.
- Files and functions that were already too long are listed in `scripts/size-baseline.txt`, which can only
  shrink: a listed entry may not grow, and when you split one, run `make size-baseline` to lower or drop it.
  Complex functions from before the check are listed in `.golangci.yml` the same way. Never add to either list.
- `go run ./cmd/cadenza-check size -v` lists what is over a soft limit.

### Shared code

- No `utils`, `helpers`, `common` or `misc` packages or files. A shared function lives in a small package named for
  what it does, with its own tests. A helper used by one caller stays next to it.
- Search before adding one: more than about 15 duplicated lines fails CI (`dupl` for Go, `jscpd` for TypeScript).

### Tests (every piece of code has them)

- Domain and `core` logic: pure, table-driven unit tests, no I/O.
- Services: the real domain with hand-written fake ports. Adapters: the shared conformance suites.
- HTTP and CLI: through the spec, against a real server in-process. Web and phone: component tests,
  accessibility checks, Playwright for flows.
- No network, no services, no sleeps (inject the clock). A flaky test is quarantined the same day, with an issue
  ([CI](#ci)).

### Tooling

- Go: `gofmt`, `go vet`, golangci-lint ([.golangci.yml](.golangci.yml): staticcheck, errcheck, errorlint, gosec,
  revive, gocyclo, depguard, dupl, misspell, contextcheck, nilerr, unused, unparam), tests with `-race`.
- Dead code: `make lint-dead` ([scripts/deadcode.sh](scripts/deadcode.sh)) runs `deadcode` twice, with tests as
  roots and without, and fails on any function no program reaches. Code only tests use is dead too: move it into
  a `_test.go` file or delete it. The few kept on purpose are listed, each with its reason, in
  [scripts/deadcode-allow.txt](scripts/deadcode-allow.txt).
- Wiring: the server is built by [google/wire](https://github.com/google/wire) v0.7.0 from each layer's
  `provider.go`; `make lint` runs `wire check`.
- TypeScript: strict `tsc` with `noUncheckedIndexedAccess`; ESLint with typescript-eslint, jsx-a11y and React hooks
  ([client/eslint.config.mjs](client/eslint.config.mjs)); import boundaries with dependency-cruiser; Prettier.
- A lint disable names the rule and says why on the same line:
  `//nolint:gosec // the path is a flag given by the developer`,
  `// eslint-disable-next-line jsx-a11y/no-autofocus -- the page has one field`.
- Dependencies: exact versions, at least 14 days old, with an Apache-2.0-compatible licence
  ([scripts/licenses.txt](scripts/licenses.txt)). A new dependency's PR says why it is needed, its licence and its size.
  After any change of dependencies run `make notices`: it writes `THIRD_PARTY_LICENSES`, which every archive and
  image carries, and `client/apps/mobile/assets/licences.txt`, which the phone app shows. CI checks both files, and what the
  packed archives and images hold. What else a change of the phone app needs is in
  [its notes](client/apps/mobile/licences/README.md).

### Rules review checks

- Every change to a thread, post, question or reply appends an event in the same transaction.
- Interfaces live in the package that uses them (its `ports.go`); infrastructure implements them.
- Errors that reach agents are `kernel` errors with a plain message and, where possible, the exact fix.

### What review rejects

- Code without tests, or tests that only check that code runs.
- Dead code, commented-out code, a `TODO` without an issue link.
- Copy-pasted logic instead of a shared, named function.
- Error handling that hides failures (`catch {}`, `_ = err`).
- Magic numbers and strings: limits, timeouts and wording are named constants.
- Comments that say what the code does instead of why. Public Go identifiers without doc comments; packages
  without a package comment.
- PRs that mix concerns. Aim for under about 400 changed lines, not counting generated code and tests.

### Bundle size

The web app must be usable on a phone on a slow network. The budgets are in
[client/size-budgets.json](client/size-budgets.json), in KB after Brotli: at most 106 KB of JavaScript and 20 KB of CSS
before the library shows, 50 KB per chunk loaded later, 30 KB of JavaScript on the public pages, and one preloaded
WOFF2 font of at most 35 KB. The phone app's Hermes bundle stays under 3.25 MB and its APK under 25 MB. Split routes and
heavy features, prefer the platform to libraries, and import icons one by one.

- The `Bundle size` workflow builds every pull request that touches `client/` and main, comments a table of every file
  (main → this PR, Δ) and fails past a budget, or when a group of files (startup, later chunks, viewer) grows more
  than 5 KB, unless the PR description has a line `size-growth: <why it is worth it>`. Its bundle map
  (`bundle-map.html`, what each chunk is made of) is kept as an artifact; `BUNDLE_MAP=1 pnpm build` makes one locally.
- `cd client && pnpm size` runs the same check against the budgets alone.
- Files that were over budget before the check are listed in [client/size-baseline.txt](client/size-baseline.txt). Like
  the size baseline it only shrinks (`cadenza-check baselines`): when you make one smaller, run `pnpm size:baseline`.
- The build writes a Brotli and a gzip copy of every text asset. The server embeds only those copies (`make web`
  prunes the originals), sends the one the client accepts, and inflates the gzip copy for a client that accepts
  neither. Files outside `assets/` are revalidated with an ETag.

### Phone speed

`scripts/phone-speed.py` measures the Android app on an emulator: cold start, a library of 1,000 rows, a long artifact,
late frames while scrolling, and memory while artifacts are opened one after another. It starts an emulator and a server of
its own and touches no other phone or database. Build a release APK of both versions
(`npx expo prebuild --platform android --no-install`, then
`./gradlew --init-script ../metro/function-names.gradle assembleRelease -PreactNativeArchitectures=x86_64`) and run them on the same computer at the same time, so both meet the same load:

```sh
scripts/phone-speed.py run --label main --apk main.apk --server main/cadenza-server --cli main/cadenza --out main.json &
scripts/phone-speed.py run --label mine --apk mine.apk --server mine/cadenza-server --cli mine/cadenza --out mine.json \
  --port 18391 --emulator-port 5612 & wait
scripts/phone-speed.py compare main.json mine.json
```

Compare processor time first; the clock moves with whatever else the computer does. The server needs the web app built in
(`make web`), since it serves the viewer. Before a release, add `--times 100` for the
99th percentile of starting and opening, and `--minutes 60 --pause 20` for memory after an hour of use.

### Agents are users too

The agent guide and skills are product surface. They are generated from `internal/spec`; never edit the output. A
change to an agent command, flag, exit code or error text updates the spec and runs `make gen` in the same PR.
Errors for agents state the cause and the exact fix.

## Docs

The user docs live in the company site's repository and are published at <https://mutex.solutions/docs/cadenza/>.
This repository keeps what comes from the code, and the site fetches it from GitHub at a release tag:

- `docs/reference/`, written by `cadenza-gen` (`make gen`): the CLI, MCP tools, HTTP API, configuration, errors,
  templates and agent guide pages. Each has frontmatter `title`, `description` and `sidebar.order`.
- `docs/reference/reference.json`: every command and flag, MCP tool and argument, endpoint, environment variable
  (server, CLI and installer), error kind with its HTTP status and exit code, template and block. The site's CI
  checks its hand-written pages against it.
- `docs/maintainers/` (release, store, benchmark and hosted-service setup, and the on-call runbook) and
  `docs/release-notes/`.

```sh
make docs-check            # links and anchors in docs/, names that match the code, the generated reference
make docs-screenshots DOCS_IMAGES=../web/src/content/docs/cadenza/images   # screenshots from a seeded Local stack
```

A change to a command, flag, variable, error or template changes the reference in the same PR; the site's next
pinned release picks it up.

## Generated files

`make gen` regenerates sqlc code (needs [sqlc](https://sqlc.dev)), Postgres's SQL for the same queries
(`postgres/statements.go`), the server's wiring (`internal/app/wire_gen.go`), `client/packages/app-transport/src/api.gen.ts` and `api.later.gen.ts`, the agent guide (`internal/guide/cadenza.md`, `SKILL.md` and
`docs/cadenza.md`) and the docs' reference pages (`docs/reference/`: the CLI, MCP tools, HTTP API, errors, templates,
configuration from `internal/app/config_vars.go`, and the agent guide). Edit the sources, never the output. CI fails if generated files are stale, and if the guide leaves
out an agent command (with each of its flags in its own row), exit code or MCP tool (`internal/spec/commands.go`,
`mcptools.ToolNames`), or names a command or flag the spec no longer has.
The installed forms `cadenza setup` writes are pinned by golden files in `internal/cli/testdata/setup`; after
changing the form on purpose, run `go test ./internal/cli -run Golden -update`.

## CI

CI gets a budget like the product: a pull request gets every result in about **10 minutes**, lint
and unit tests in about 3, and a docs-only change in about one. A change that slows CI says why in its PR.

- **Only what changed.** The first job (`cadenza-check changes`, rules in
  [internal/devtools/changes](internal/devtools/changes/changes.go)) maps the changed files to areas: `go`
  (lint, race tests, Postgres, S3, the e2e budgets, cross-compiles, govulncheck, the image), `web` (lint,
  types, tests, build, the image), `ui` ([seeded screenshots](tools/mockdata/README.md#ui-checks) and layout checks),
  `android` (the release APK), `e2e` (the phone's Maestro flow),
  and `docs` (link and drift checks of `docs/` and the README).
  Other prose (Markdown other than the generated agent guide and test data), licence files, GitHub's
  templates and the workflows that are not part of CI run only the size and baseline checks and the release
  workflow test; the vulnerability scan's workflow and exceptions count as Go. **A file no rule knows runs everything** (a new folder, `go.work`, `install.sh`, `deploy/`): add a
  rule when that is too much. A change to CI itself runs everything, and so does every push to main. Files `make gen` writes
  (`docs/cadenza.md`, `internal/guide/`, `api.gen.ts`, `api.later.gen.ts`) count as Go, so hand edits meet the generated-files
  check.
- **macOS and iOS** (the Go tests on macOS, and the iPhone app in the simulator: it is built, starts, signs in and opens
  a question, a web page and a note, `scripts/ios-e2e.sh`) run nightly on main and on demand, not on
  pull requests or pushes: macOS runners are scarce, and a job that never got one used to fail **CI passed**. Run
  them on your branch (`gh workflow run macos.yml --ref <branch>`) when a change behaves differently per operating
  system (`internal/cli` setup and file preparation, `_darwin`/`_unix` files, network addresses, disk storage,
  dependencies) or touches the phone app's native side. A failed nightly run opens an issue, which the next one
  that passes closes; a night without a free runner starts again, up to three times. A release needs a run that
  passed on the tagged commit.
- **Windows** (`windows-cli.yml`: the CLI's Go tests, the CLI with a real server, and the published program installed and
  upgraded in place) runs on demand, not on pull requests or pushes. Run it before a release, and on your branch
  (`gh workflow run windows-cli.yml --ref <branch>`) when a change to the CLI touches files, paths, processes or
  commands shown to people.
- **Release branches** (`release/vX.Y`) get the full run on every push. A pull request to one also runs
  `cadenza-check patch`: a patch release is a native build of its own when the phone app's native side changed, and only
  then ([RELEASING.md](RELEASING.md)).
- **Several agents at once** (`scripts/e2e-together.sh`) runs nightly on main and on demand, and reports a failed night
  the same way.
- **The phone e2e flow** runs on pull requests that touch the phone app, the packages it uses, or the API
  surface the phone and agents call (`internal/spec`, `internal/adapters/httpapi`, `internal/mcptools`). Other
  server changes are caught by the run on main.
- **Fail fast.** Lint runs first, in parallel per part; tests wait for it. On a release branch, and on a pull request to
  one, lint runs beside the tests instead, so that one run shows every failure.
- **Sharded tests.** `go test -race` is split across three runners, balanced by
  [scripts/test-weights.txt](scripts/test-weights.txt) (seconds per package; refresh it when a package gets
  much slower). The browser tests' four shards are balanced by `PWTEST_SHARD_WEIGHTS` in `ci.yml`.
- **Caches.** Go modules and a build cache per kind of job, golangci-lint, the pnpm store, Gradle, the
  emulator's system image, the benchmark data sets and the image's Docker layers. Pushes to main save
  them, and a release branch the Go and Android ones it finds missing; pull requests restore main's. Together they
  have 10 GB, and Gradle's take 3 GB each: they are kept once per lock file, never per commit.
- **Flaky tests.** A flaky test goes in [scripts/flaky-tests.txt](scripts/flaky-tests.txt) the same day,
  with the date and the link to its issue. Every gating job skips it and the "Quarantined tests" job runs it,
  reporting without failing the build. The PR that fixes it removes the line. The nightly **CI health**
  workflow fails when an entry is older than 30 days or its issue is closed. Never retry a test until it
  passes.
- **Which checks count.** `main` requires two checks: **CI passed** and **Secret scan**. Whoever merges also looks
  that **security-gate** ([Vulnerability scan](#vulnerability-scan)) is green. **CI passed** fails when any job that
  ran failed, was cancelled or never got a runner, and passes when jobs were skipped because their part did not
  change. **Benchmark verdict** and **Bundle size against main** only advise: they comment on the pull request and
  run only when their part changed; review them like a failing test.
- **Merging.** `main` takes changes through pull requests with one approval and every review thread resolved, and
  merges are squashed. There is no merge queue: when main moved since your last run and touches the same part,
  update the branch and let CI run again. (The workflows also know `merge_group`, for the day a queue is turned
  on.) Only the owner creates release tags (`v*`).
- **CI time.** Each run's **CI passed** job prints how long the attempt took and warns past 10 minutes; the
  nightly **CI health** workflow reports the median and slowest of the last 50 pull request runs
  (`cadenza-check ci-time`) and warns when the median is over.

### Vulnerability scan

The **Security scan** workflow looks for known vulnerabilities with [Trivy](https://trivy.dev), and its one job
**security-gate** is a required check. It reads every lockfile, development dependencies included, and the pinned pnpm
itself on every pull request, and the server and web images when Go or web code changed. Pushes to `main` and release
branches scan everything, and so does a daily run, which also starts the scan of the newest release branch. When one of
those fails, or the daily run cannot start the other, an issue opens, or the open one gets a comment.

- **Blocks:** a high or critical vulnerability that has a fix, an operating system past its end of life, a scan that
  could not run, and a vulnerability database older than a day.
- **Only shown**, in the run's summary: medium and low ones, and those without a fix.
- `govulncheck` in CI stays: it finds Go vulnerabilities that our code really calls, whatever their severity.

It can fail on a pull request that did not touch the dependency, because the vulnerability became known today. Fix it
in a pull request of its own; the others pass after they are updated from `main`. To see the same result locally
(needs `trivy`, `jq` and, for an image, Docker):

```sh
scripts/security-scan.sh                    # the lockfiles
docker build -t cadenza . && scripts/security-scan.sh lockfiles cadenza
```

Handle a finding in this order:

1. **Upgrade** the package, or the one that brings it in (`go get`, `pnpm why -r <package>`). For an image, move the
   base image's tag and digest. For pnpm itself, move `packageManager` in
   [client/package.json](client/package.json); an exception for it has the path `package-lock.json`.
2. **Override** an npm package that its parent holds back, in `overrides` of
   [client/pnpm-workspace.yaml](client/pnpm-workspace.yaml), and test what uses it. Or remove it, if nothing here does.
3. **Make an exception**, only when no fix can be used yet, for example because it is not 14 days old. Add it to
   [.trivyignore.yaml](.trivyignore.yaml) with the exact id, files and package version, the reason, and a date at most
   90 days ahead. From that date it blocks again. When the last one goes, leave `vulnerabilities: []`.

A fix that ships goes to the live release branch too ([RELEASING.md](RELEASING.md)).

## Pull requests

- Open it against `main`, whatever is being released: `main` always takes changes, and they go out with the next minor.
  Maintainers pick fixes to the release branches ([RELEASING.md](RELEASING.md#branches-and-tags)).
- `make check` passes, and `cd client && pnpm -r test` if you touched `client/`.
- Put no secrets in tests. Build synthetic keys by string concatenation so the secret scanner does not flag them.
- Commit messages are a short plain sentence (`Server: …`, `CLI: …`, `Web: …`).

## License

Contributions are licensed under the [Apache License 2.0](LICENSE).
