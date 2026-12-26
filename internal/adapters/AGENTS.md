# internal/adapters

The inbound adapters: how the world calls the use cases. `provider.go` is the wire set (the API and the
MCP handler); `settings.go` holds what the transport tells clients and the `Services` the API calls.

| Package | What it does |
|---|---|
| `httpapi` | The HTTP API under `/v1/`: one handler per spec route, cookies, CSRF, rate limits, the live stream |
| `mcphttp` | The MCP endpoint at `/api/mcp`, with the tools from `internal/mcptools` |
| `specmap` | Converts between `spec` types and the use cases' own types, one file per context |
| `publicpage` | The script-free pages at `/p/`, `/s/`, `/l/` and `/invites/` for people without the app |
| `webapp` | The embedded web app (`dist/` is filled by `make web`), served pre-compressed; its security headers; `Site`, the app on its own origin for `cmd/cadenza-web`, and `WritePages`, the same as static files for Cloudflare Pages |
| `observe` | Request ids, one log line and metrics per request, the Prometheus text format |

## Rules here

- A handler decodes the spec request, maps it with `specmap.XFromSpec`, calls one use case, and encodes
  `specmap.XToSpec` of the answer (`specmap.Result` maps a two-value call). No business rule, no SQL, no
  storage or infrastructure import. Route tables live in `httpapi/routes_*.go` and `handlers_*.go`.
- Never hand a use-case value to `writeJSON` or an MCP result: the JSON matches today only because the
  field tags were copied, and the contract must not follow the use cases.
- Routes and their guards come from `internal/spec`. `guard_test.go` in `httpapi` and `mcphttp` fails when
  an endpoint has no guard or a session key reaches a route it should not.
- Map `kernel` error kinds to status codes in one place (`api.go`); something the caller cannot see is
  404.
- Tests run handlers against real contexts over in-memory storage (`internal/testkit`).

## Commands

```sh
go test ./internal/adapters/...
```
