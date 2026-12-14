# Server benchmarks

Cadenza's server is measured on every pull request and every night, so a
change that makes it slower is caught before it ships (ADR-0018). The code
lives in `internal/bench` and runs through `cmd/cadenza-bench`.

## What is measured

- **Latency of every action** at p50, p95 and p99: the owner's library and
  artifacts, posting, asking, answering, waiting, replies, the live stream,
  file links, pairing, keys and sign-in. Each action is called 200 times (1,000
  in the full tier) over real HTTP against the real server running in the
  same process, while twenty agents and an owner on two devices keep up the
  expected background load.
- **Cost per call**: SQL statements, bytes allocated and CPU time, measured
  by calling the server's handler directly with nothing else running.
- **Queries that grow with the library**: every action is profiled on a
  1,000-artifact library too; making more queries on 10,000 fails.
- **Health**: startup time, goroutines and database connections back to
  their baseline after load, the slow-query log (statements over 25 ms),
  binary and image size.
- **Full tier only** (nightly and on demand, SQLite and Postgres): the highest
  request rate the server sustains with every action within its p99 budget,
  twice that rate (it must keep serving, only slower), recovery at half of it,
  and a soak that fits heap size against requests to find leaks.

The library is 10,000 artifacts across 20 machines and 500 agent sessions,
with versions, files, questions, answers, notes and agent replies. It is built
through the real services (never raw SQL) from a fixed seed and cached under
`~/.cache/cadenza-build/bench`, keyed on the schema and the generator.

Budgets are in `internal/bench/budget`. Loosening one is a decision: say why
in the pull request.

## Running it

```sh
go run ./cmd/cadenza-bench gen                    # build the data set (about 20 s, once)
go run ./cmd/cadenza-bench run -o run.json        # quick tier, as on a pull request
go run ./cmd/cadenza-bench run -tier full -soak 2m
CADENZA_TEST_POSTGRES='postgres://…' go run ./cmd/cadenza-bench run -engine postgres
go run ./cmd/cadenza-bench compare -base 'main-*.json' -head 'pr-*.json'
```

`run` exits 1 when a budget or health check fails. `-only thread-view,library`
limits the actions.

## How a pull request is judged

The `Benchmarks` workflow runs main and the pull request alternately on the
same runner, five times each. For every action and quantile it compares the
per-run values with a one-sided Mann-Whitney test. A change fails only when it
is significant (p < 0.05) and large: p50 +15% and +0.2 ms, p95 +20% and
+0.5 ms, p99 +30% and +1 ms. One noisy run cannot fail a build; a real
slowdown fails it every time. The result is posted as one comment on the pull
request and updated on each push.

## Proving the suite works

`-inject-slow thread-view=5ms` delays one endpoint and `-inject-leak 65536`
keeps 64 KB per request. Both are caught: the tests in
`internal/bench/harness` run them on a small library (the comparison flags
only the slowed action; the soak flags the leak and not the clean server).
