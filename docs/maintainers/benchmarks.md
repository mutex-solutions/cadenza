# Server benchmarks

Cadenza's server is measured on every pull request and every night, so a
change that makes it slower is caught before it ships. The code
lives in `internal/bench` and runs through `cmd/cadenza-bench`.

For a call tree of ten real requests, see [Trace a server request](tracing.md).

## What is measured

- **Latency of every action** at p50, p95 and p99: the owner's library (the whole list, and the paged API: first page with counts, scrolling, the filter line and search, [Find things in the library](https://mutex.solutions/docs/cadenza/use/find-things-in-the-library/)) and
  artifacts, posting, asking, answering, waiting, replies, the live stream,
  file links, pairing, keys, sign-in, settings and sharing. Most actions run
  200 times (1,000 in the full tier) over HTTP against the real server in the
  same process, while twenty agents and an owner on two devices keep up the
  expected background load. The client reads through the last byte, but
  does not keep successful responses it will not use. `first-share` takes 100
  samples across seven owners with 30 versions each. Profile calls and
  warmups also count toward each account's limit of 20 per minute.
- **Prepared calls**: `send-answers` sends two fresh answers together. At
  most 120 pairs wait at once. `post-answers` reads a post with both answers
  ready. `access-request-wait` reads the owner's decision, not the time the
  owner took to decide. The measured inbox has one pending reply in a fresh
  session at both library sizes. `files` refreshes a reply's download link.
  `withdraw`, `reply-take-back` and `session-end` each get a fresh question,
  note or session per call. These setups run outside the timed calls, and
  none of these one-use actions runs as background traffic.
- **Cost per call**: SQL statements, bytes allocated and CPU time, measured
  by calling the server's handler directly with nothing else running.
- **Queries that grow with the library**: every action is profiled on a
  1,000-artifact library too; making more queries on 10,000 fails.
- **Health**: startup time, goroutines and database connections back to
  their baseline after load, the slow-query log (statements over 25 ms),
  binary and image size. The binary is the release build (`make web build`:
  web app embedded, `-tags nodynamic,nopgxregisterdefaulttypes`, `-s -w`),
  built in a parallel job on a pull request and taken out of the image in the full tier.
- **Full tier only** (nightly, on demand from the Actions tab, and on every
  push to a pull request labelled `bench-full`; SQLite and Postgres): the highest
  request rate the server sustains with every action within its p99 budget,
  twice that rate (it must keep serving, only slower), recovery at half of it,
  and a soak that fits heap size against requests to find leaks. Before that each
  agent gets 40 open artifacts to post to: opening an artifact costs more with
  every version, so on a few the soak would only measure their length. Requests are
  sent when they are due, whatever the earlier ones are doing, and each is
  timed from its due time, so a server that stops for a moment is charged
  for everything that queued. Each engine is judged on its own budgets. After
  the overload the server has three windows to be within budget again: a
  stall of the runner can spoil one, a server that does not recover fails all
  three. Every step, the soak and the measuring phase record what stood
  still (the slowest request, the load generator, the Go runtime, and the
  machine's waits for disk and CPU), to tell a slow server from a slow runner.

The library is 10,000 artifacts across 20 machines and 500 agent sessions,
with versions, files, questions, answers, notes and agent replies, and 600
artifacts six other people sent the owner, of about 4 KB each; one in ten
arrived twice (to a handle and to an email) and shows once. It is built
through the real services (never raw SQL) from a fixed seed and cached under
`~/.cache/cadenza-build/bench`, keyed on the schema and the generator.

Every route needs a budget in `internal/bench/budget`. Add an action in
`internal/bench/harness` and give each variant its own entry in `budget.Actions`.
If the regular suite cannot exercise it, name the reason in `harness.Unmeasured`
and set a limit in `budget/standalone.go` under the route's spec name. The Go
checks require the limit, but the nightly run does not time those routes.

Loosening a budget is a decision: say why
in the pull request. Postgres gets 2.5 times SQLite's latency budgets. Two of
its budgets were lowered on 2026-12-22, to what main reaches on the shared
runners with a quarter to spare, and are to be raised after optimisation: an
action that commits has a p99 budget of at least 200 ms (a commit waits for
the disk, and the runners' disks stop for 50 to 160 ms a few times a run),
and the least sustained rate is 75 requests a second (200 on SQLite).

**When a service changes what it writes** (new columns filled, a different
event, another row per post), bump `dataset.GeneratorVersion` in
`internal/bench/dataset/shape.go`. The cache key includes the schema, but not
the services' behaviour: without the bump, runs keep using libraries built by
the old code.

**When the number of received copies changes**, the library pages read more on
one side than on the other. Those actions (`library-page`, `library-scroll`,
`library-filter`, `library-search`) are then not compared with main or with
earlier nights, and the comment says so; their budgets, and every other
action's comparison, still hold.

## MCP calls and waiting agents

```sh
go run ./cmd/cadenza-bench mcp -agents 64 -waiters 200 -rate 50 -max-rate 6400 -step 5s
CADENZA_PERF=1 go test ./internal/bench/harness -run '^TestMCPExchange$' -count=1 -v
```

The load run uses a throwaway server and starts with 100 artifacts. Each
session initializes over HTTP, lists the tools and posts a note with a
question. Waiting sessions renew 45-second waits. The others send calls
at the given total rate: 50% inbox, 25% open, 10% artifacts, 10% tools/list
and 5% new posts. Calls can overlap. The first call is due at the start
of each step. A call due exactly at the end is outside that step. The rate
doubles up to `-max-rate` (default: `-rate`). The first step must pass.
The first failure ends the search: p99 over 500 ms from scheduled arrival,
any errors or drops, or less than 95% of the rate scheduled. Waiting time
is not part of p99.
Live bytes per waiter include the HTTP client and Go stacks, not kernel
socket buffers. Client and server share CPUs.

The nightly job requires 50 calls/s for ten seconds with 200 waits on each
engine. The exchange test checks SQL statements and allocations per remote
tool, including SDK overhead, and caps the serialized remote tools at 3,000
`o200k_base` tokens (a fixed comparison, not a provider's billing count).
It also runs the local stdio server and the CLI with `--json`. HTTP bytes
are response bodies only, through the real handlers without network or
process startup. `CADENZA_PERF=1` adds a one-second unanswered wait.

## Running it

```sh
go run ./cmd/cadenza-bench gen                    # build the data set (about 20 s, once)
go run ./cmd/cadenza-bench run -o run.json        # quick tier, as on a pull request
go run ./cmd/cadenza-bench run -tier full -soak 2m
CADENZA_TEST_POSTGRES='postgres://…' CADENZA_BENCH_ALLOW_DESTRUCTIVE=1 \
  go run ./cmd/cadenza-bench run -engine postgres -destructive-db
go run ./cmd/cadenza-bench compare -base 'main-*.json' -head 'pr-*.json' -min-runs 5
go run ./cmd/cadenza-bench prune                  # drop cached data sets unused for 2 h
go run ./cmd/cadenza-bench serve -artifacts 2000  # keep a library up, to look at or for the script below
```

`run` exits 1 when a budget or health check fails. `-only thread-view,library`
limits the actions. An unknown name stops the run before server startup.

**The web library by its size.** `client/e2e/src/perf/librarySize.ts` drives the web app on such a library, as on a
slow phone and on an ordinary computer: the first load, the first tap, search, a long scroll, opening and coming back,
with requests, statements and processor time. It is run by hand, after `make web`; its first lines say how.

**Finding a cause.** `CADENZA_BENCH_TRACE=<folder>` makes `run` also write, for each action, its CPU profile
(`<action>.pprof`, for `go tool pprof`) and its SQL statements with calls and time per call (`<action>.sql`),
taken while the action is called alone. The trace costs time: don't judge latency on such a run.

**Postgres is destructive.** The Postgres engine drops the database's entire
`public` schema and rebuilds the data set in it. Point `CADENZA_TEST_POSTGRES`
only at a disposable database (never a real or shared one): use a database
name other than `postgres`, `template0` or `template1`. The run refuses
without an explicit opt-in — `-destructive-db` or
`CADENZA_BENCH_ALLOW_DESTRUCTIVE=1` — and prints a warning naming the database
before dropping it.

## How a pull request is judged

The `Benchmarks` workflow runs main and the pull request on the same runner,
five times each, in ABBA order (main first in odd rounds, the PR first in even
ones) so a runner that speeds up or slows down during the job favours neither.
The one-off checks (query growth, binary size) run once, untimed, after the
timed runs. For every action and quantile it compares the
per-run values with a one-sided Mann-Whitney test. A change fails only when it
is significant (p < 0.05) and large: p50 +15% and +0.2 ms, p95 +20% and
+0.5 ms. A p99 change (+30% and +1 ms, same test) is marked in the comment
but does not fail the build. One noisy run cannot fail a build; a real
slowdown fails it every time.

What five runs can and cannot see: the test works on the five per-run values,
so its smallest possible p-value is 1/252 ≈ 0.004 (all five PR runs slower
than all five main runs); it needs near-complete separation to fail. That is
plenty for p50 and p95. Each run's p99 comes from 200 calls, so it is set by
the two slowest calls, and five of them vary a lot: a p99 change has to be
large (the +30% and +1 ms floor) and consistent to show, and even then noise
gets through: re-judging every 5-against-5 split of ten runs of the same
server (five A/A jobs, 38 actions) with these rules failed p50 and p95 in 0 of
47,880 comparisons and p99 in 177 (0.37% per action, about one pull request in
eight), with an action's p99 varying up to 51x across the runs of one job. So
the quick tier reports p99 and gates on p50 and p95 (issue #38).

**What guards p99**, exactly:

- its **budget** (`internal/bench/budget`), checked on every run, pull requests
  included: the median p99 over the runs above the budget fails the job;
- the **nightly full tier** (1,000 calls per action, on main): it downloads the
  results of the last 7 nightly runs (`cadenza-bench compare -history`). Runners differ up to 2x in speed from
  night to night, so each night's p99 is first divided by its runner's speed:
  the median ratio of each action's p50 that night to its median p50 across
  nights. Only actions measured on at least two nights tell us about runner
  speed. Every action still has its own absolute budget.
  An action fails when its p99 is above every earlier night and
  at least 50% and 2 ms above their median, **two nights running** (tonight
  and the latest previous night); one night alone is printed as a 👀 watch
  line. A stalled runner (a Postgres checkpoint, a noisy neighbour) lifts many
  actions' p99 for one night and the next is clean, so it never fails; a real
  regression persists. A slowdown of every action's p50 is not the tail's job:
  the quick tier gates p50 and p95 on every pull request. On a failure it opens an issue "Nightly
  benchmarks: p99 regression" (or comments on the open one) with the actions
  and numbers. A night whose budgets failed is compared too.

The job also fails when runs are lost: if either side has fewer than five
results (when main has the benchmark), or when an action could not even be
set up. Only actions that need several loopback addresses (Linux) are ever
skipped, and the comment lists them. An action marked with a known issue may
fail at most 1% of its calls. The result is posted as one comment on the pull
request and updated on each push.

## Proving the suite works

`-inject-slow thread-view=5ms` delays one endpoint and `-inject-leak 65536`
keeps 64 KB per request. Both are caught, on a small library: the test in
`internal/bench/selftest` shows that the comparison flags only the slowed
action, the one in `internal/bench/harness` that the soak flags the leak and
not the clean server.

## When the binary grows

`go tool nm -size -sort size` on a build without `-s -w` lists what is in it, largest first.
Two things decide most of the size:

- **The template engine.** `text/template` looks methods up by name while it runs, so the linker keeps
  every method of every package once it is linked: about 8 MB in the server. `html/template` is built on it.
  A test in `cmd/cadenza-server` fails when the server links either. To see every function that turns this
  off, build with `-ldflags=-dumpdep` and look for `<ReflectMethod>` in what it prints.
- **The embedded web app** (`internal/adapters/webapp/dist`, about 8 MB): each script and style as a `.br`
  and a `.gz` copy, the fonts, and the viewer's diagram and chart code beside the app's own.
