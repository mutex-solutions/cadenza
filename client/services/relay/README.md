# Cadenza push relay

Lets self-hosted Cadenza servers notify the official iOS and Android apps. Only the app's
publisher can send to it through Apple and Google, so servers send the relay a signed signal and the relay
forwards it. A push is exactly `{v, handle, kind, id, badge, ts}`, and the relay shows fixed wording for its kind,
or a neutral sentence for a kind newer than the relay.
Unless the owner chose "No names", the server adds `title` and `body` (at most 512 bytes each), by default who and
where (an agent Cadenza knows or a person's @name, and the owner's computer), and the relay shows those instead; anything else is refused. The phone fetches the details from its server.

The protocol is described in `internal/infrastructure/push/relaypush/protocol.go`; `test/vector.json` is a push signed by
the Go server that these tests replay, so both sides agree byte for byte. The shared limits are 512 bytes for a
native push token at registration, 1024 bytes for a sealed handle and 4096 bytes for the body of either request.

## Run it locally

```sh
pnpm dev                                   # http://localhost:8787, real Apple/Google if credentials are set
RELAY_FAKE_UPSTREAM=1 pnpm dev             # records pushes instead; GET /_dev/delivered lists them
CADENZA_RELAY_E2E_URL=http://localhost:8787 go test -run LiveRelay ./internal/infrastructure/push/relaypush   # from the repo root
```

Point a server at it with `CADENZA_PUSH_RELAY=http://localhost:8787`.

## Deploy (Cloudflare Workers)

`wrangler.toml` holds the route (`push.mutex.solutions`), the rate limits and the non-secret settings, including
the APNs key id and team. The **Deploy push relay** workflow (`.github/workflows/deploy-relay.yml`) deploys it from
`main` whenever this folder changes, or by hand, and uploads the secrets in the same `wrangler deploy --secrets-file`
step. They come from the repository's `relay` environment, which the infrastructure repository fills from 1Password
(`infra-repo-secrets/cadenza-relay`), with the Cloudflare token it mints (`relay-deploy-cadenza`: Workers Scripts on
the account, Workers Routes on mutex.solutions). To rotate a key, change it in 1Password, run the infrastructure
repository's secret sync, then run the workflow.

| Secret                | What                                                                                     |
| --------------------- | ---------------------------------------------------------------------------------------- |
| `HANDLE_KEY`          | 32 random bytes, base64url. Seals handles; changing it makes every phone register again. |
| `FCM_SERVICE_ACCOUNT` | The Firebase service account JSON of the official Android app.                           |
| `APNS_KEY`            | The APNs `.p8` key; with `APNS_KEY_ID` and `APNS_TEAM_ID` in `wrangler.toml`.            |

A platform without credentials is simply not served. The relay talks to Apple's production APNs host, which is
what TestFlight and App Store builds use; a development build installed from Xcode gets sandbox tokens, which Apple
refuses there. Test the relay with a TestFlight build.
