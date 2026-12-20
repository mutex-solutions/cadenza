# Rehearse the hosted shape on your machine

The hosted deployment runs the web app and the API on two hostnames (ADR-0020). This folder runs the same shape
locally, with real HTTPS:

| Part | Here | Hosted |
|---|---|---|
| Web app (the `cadenza-web` image, reads `CADENZA_API_URL`) | `https://app.cadenza.localhost` | `https://cadenza.mutex.solutions` |
| API, `/api/mcp`, `/healthz`, `/metrics` (the server image, split mode) | `https://api.cadenza.localhost` | `https://cadenza-api.mutex.solutions` |
| Database | Postgres 18 container | managed Postgres |
| Files | the server's disk (trial storage) | Cloudflare R2 |
| TLS in front of both | Caddy, with its own local CA | the cluster's ingress, public ACME |

## Why `app.` and `api.cadenza.localhost`

Browsers decide which cookies to send by *site*: the registrable domain, from the public suffix rules. Every
`*.localhost` name is its own site, so `cadenza.localhost` and `cadenza-api.localhost` would be two unrelated sites:
the sign-in cookie would not be sent from one to the other, which is the weaker "unrelated domains" case in
ADR-0020. `app.cadenza.localhost` and `api.cadenza.localhost` share the site `cadenza.localhost`, just as
`cadenza.mutex.solutions` and `cadenza-api.mutex.solutions` share `mutex.solutions`.

## Start

```sh
cd deploy/local-hosted
docker compose up -d --build        # builds both images from this checkout; a few minutes the first time
./trust-ca.sh                       # copies Caddy's root CA out and prints how to trust it
```

Then open <https://app.cadenza.localhost> and set up the owner account (the terms checkbox shows because
`CADENZA_TERMS_VERSION` is set).

- Browsers and systemd-resolved send every `*.localhost` name to your own machine. If curl or your OS resolver
  doesn't, add `127.0.0.1 app.cadenza.localhost api.cadenza.localhost` to `/etc/hosts`.
- Port 443 taken? `CADENZA_HTTPS_PORT=8443 CADENZA_HTTPS_PORT_SUFFIX=:8443 docker compose up -d --build`, and use
  `https://app.cadenza.localhost:8443`. The suffix is needed because the origins (allowed by CORS, served as
  `/config.js` and in the page's security policy) then carry the port.

## What to try

```sh
CA="--cacert caddy-root.crt"
API=https://api.cadenza.localhost
```

- **Sign-in across the two hosts.** Sign in on the web app; in the browser's dev tools the `cadenza_session` cookie
  belongs to `api.cadenza.localhost` and is sent with every API call from `app.cadenza.localhost`.
- **CORS allows only the web origin.**
  ```sh
  curl -si $CA -X OPTIONS $API/api/v1/version -H 'Origin: https://app.cadenza.localhost' \
    -H 'Access-Control-Request-Method: GET' | grep -i access-control      # allowed
  curl -si $CA -X OPTIONS $API/api/v1/version -H 'Origin: https://evil.example' \
    -H 'Access-Control-Request-Method: GET' | grep -i access-control      # nothing: refused
  ```
- **The API host sends people to the web app.** `curl -si $CA $API/` redirects to `https://app.cadenza.localhost/`.
- **Takedown.** Send a report at <https://app.cadenza.localhost/report> for a page URL, decide it with `disable`
  (`POST $API/api/v1/reports/<id>/decide`, see [the runbook](../../docs/hosted/runbook.md#takedown-notices)), and that
  path now answers `451`. Send a counter-notice at <https://app.cadenza.localhost/report/counter>, then `restore`.
- **Health and metrics.**
  ```sh
  curl -s $CA $API/healthz
  curl -s $CA $API/metrics -H 'Authorization: Bearer rehearsal-metrics-token-0123456789' | grep cadenza_reports_open
  curl -s -o /dev/null -w '%{http_code}\n' $CA $API/metrics                 # 401 without the token
  ```
- **One server per database.** Start a second server on the same database; it refuses to start:
  ```sh
  docker compose run --rm --no-deps cadenza    # "another Cadenza server is using this database"
  ```
  This is why the hosted API runs one replica that stops before the next starts (`Recreate`).
- **Deploy and rollback.** `docker compose up -d --build cadenza` stops the old container before starting the new
  one; the web app reconnects by itself.

## Status page

There is no status page locally; the hosted one is at `status.mutex.solutions`, checking the API's `/healthz` and
the web app.

## Stop

```sh
docker compose down          # keep the data
docker compose down -v       # delete the database, files and the local CA
```

Remove the trusted CA from your system when you're done (the same tool you added it with).
