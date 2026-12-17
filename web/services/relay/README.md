# Cadenza push relay

Lets self-hosted Cadenza servers notify the official iOS and Android apps (ADR-0016). Only the app's
publisher can send to it through Apple and Google, so servers send the relay a signed signal and the relay
forwards it. It never sees content: a push is exactly `{v, handle, kind, id, badge, ts}`, and anything else is
refused. The phone fetches the details from its server.

The protocol is described in `internal/infrastructure/push/relaypush/protocol.go`; `test/vector.json` is a push signed by
the Go server that these tests replay, so both sides agree byte for byte. The shared limits are 512 bytes for a
native push token at registration, 1024 bytes for a sealed handle and 2048 bytes for a push body.

## Run it locally

```sh
pnpm dev                                   # http://localhost:8787, real Apple/Google if credentials are set
RELAY_FAKE_UPSTREAM=1 pnpm dev             # records pushes instead; GET /_dev/delivered lists them
CADENZA_RELAY_E2E_URL=http://localhost:8787 go test -run LiveRelay ./internal/infrastructure/push/relaypush   # from the repo root
```

Point a server at it with `CADENZA_PUSH_RELAY=http://localhost:8787`.

## Deploy (Cloudflare Workers)

`wrangler.toml` holds the route (`push.mutex.solutions`), the rate limits and the non-secret settings. Set the
secrets once with `wrangler secret put`:

| Secret                | What                                                                                     |
| --------------------- | ---------------------------------------------------------------------------------------- |
| `HANDLE_KEY`          | 32 random bytes, base64url. Seals handles; changing it makes every phone register again. |
| `FCM_SERVICE_ACCOUNT` | The Firebase service account JSON of the official Android app.                           |
| `APNS_KEY`            | The APNs `.p8` key; with `APNS_KEY_ID` and `APNS_TEAM_ID` in `wrangler.toml`.            |

A platform without credentials is simply not served.
