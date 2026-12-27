# Trace a server request

Tracing is off unless you set `OTEL_EXPORTER_OTLP_ENDPOINT` on **the server**.
The apps don't contact a collector. To try it, enable an OTLP HTTP receiver on a
collector you control and give the server its base URL. For a collector listening
on the same computer, in the same network namespace:

```sh
export OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:4318
export OTEL_SERVICE_NAME=cadenza-server
export OTEL_TRACES_SAMPLER=traceidratio
export OTEL_TRACES_SAMPLER_ARG=0.1
cadenza-server serve
```

This samples about one trace in ten. The server sends batches of protobuf with
HTTP POST to `/v1/traces` under the base URL. Use HTTPS outside a trusted local
network. If your collector needs authentication, supply `OTEL_EXPORTER_OTLP_HEADERS`
through your secret store. Use comma-separated `name=value` pairs and percent-encode
the values, for example `Authorization=Bearer%20YOUR_TOKEN`. Redirects aren't followed.
Remove the endpoint and restart to stop tracing.

`always_on`, `always_off` and `traceidratio` make the decision here. Prefix any
with `parentbased_` to respect a caller's sampling decision instead when present.
The default is `parentbased_always_on`. On an exposed server prefer `traceidratio`
without the prefix to control volume. A trace id supplied by a caller isn't proof
of identity. If another instrument already makes HTTP server spans, exclude this
process there, not the upstream proxy.

Find `trace_id` in the request log, then search for it in your trace viewer.
Look for repeated statement names under an operation. Timings include fetching
rows. SQL without a generated name uses a fixed operation label. The server sends
route patterns, not URLs, and omits request data, SQL text, errors and user ids.
Use an impersonal service name. Limit access to traces: timings can still reveal activity.

A wait that returns immediately stays in the opening span. A held wait or stream
ends that span before going idle. Follow links to `delivery.wait` for each later
check, including authentication and any pickup. A timer or a missed event links
only to the opening call and doesn't count as an event wakeup. Event links use
a rolling window of 4,096 sequence numbers in memory; a restart, an older replay
or sampling can leave a link without a visible producer. Export is best effort,
not a durable audit log.

`storage.open` measures how long it takes to get a reader from disk or S3, not
how long the caller takes to copy the bytes.

With `CADENZA_METRICS_TOKEN` set, `/metrics` also reports SQL counts and SQLite
writer queue seconds per completed route, open streams, active waits, wakeups and
stream delivery attempts. No collector is needed for those.

## Inspect ten journeys without starting a collector

From a checkout, choose an empty output directory:

```sh
mkdir -p /tmp/cadenza-trees
CADENZA_BENCH_TREES=/tmp/cadenza-trees go test -count=1 ./internal/bench/harness -run '^TestJourneyTrees$'
```

This calls the server's real handler against a temporary SQLite library. Each
text file shows parents by indentation, the occurrence number under that parent
and elapsed time. Parent times include children. Don't commit the output.
