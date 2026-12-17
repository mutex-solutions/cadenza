# Self-hosting Cadenza

Cadenza is one server program plus S3-compatible storage. It runs comfortably on a 1-CPU machine.

## Trial (one minute)

### Published release (v0.1.7)

```sh
docker run -d --name cadenza -p 8080:8080 -v cadenza:/data ghcr.io/mutex-solutions/cadenza
```

or download `cadenza-server` from the releases and run it. The container image is `linux/amd64` only; on other
architectures (for example arm64) use the `cadenza-server` release binary. Open the server in a browser and set the
owner password. (v0.1.7 has no setup token.) Trial mode keeps everything in `CADENZA_DATA_DIR`: a SQLite database
and uploaded files on local disk.

### v0.2 from source (unreleased)

The `:latest` image and release binaries still select v0.1.7 until v0.2.4 is tagged. Build v0.2 with
`make web build` (which embeds the web app in `bin/cadenza-server` and `bin/cadenza`; `make build` alone omits
the web bundle), or build the container with `docker build -t cadenza:v0.2-dev .` and use it in place of the
image above.

While a v0.2 server has no owner it prints a one-time setup token in its log:

```sh
docker logs cadenza 2>&1 | grep -o 'cz_setup_[A-Za-z0-9_-]*'
```

(for `./bin/cadenza-server`, read its stderr). Open the server in a browser and set the owner password. Opened on
the server's own computer (loopback) no token is needed; from any other computer — including a browser reaching a
Docker container — paste the token from the log. If you lose it, restart the server while it still has no owner to
print a new one.

## Real use

Use `deploy/docker-compose.yml` as a starting point: the server, Postgres and SeaweedFS for storage.

1. Pick two HTTPS hostnames, one for the app (`cadenza.example.com`) and one for storage
   (`files.cadenza.example.com`), and point a TLS reverse proxy (Caddy, nginx, Traefik) at ports 8080 and 8333.
   If the proxy reaches the server from another machine or container, set `CADENZA_TRUSTED_PROXIES` to its address
   or subnet (see Configuration) so rate limits and the security log see real clients.
2. Change every value marked `CHANGE` in the compose file and `seaweedfs-s3.json`. Make sure
   `CADENZA_MODE: public` is under the `cadenza` service's `environment`; if the recipe you copied does not set
   it, add it. A public URL already makes a fresh database start in Public mode, and setting `CADENZA_MODE=public`
   locks the mode against later changes. The compose file uses `:latest`, which is still v0.1.7 until v0.2.4 is
   tagged; to run the v0.2 pre-release build `docker build -t cadenza:v0.2-dev .` and use that image instead.
3. Create the bucket and allow browser uploads (CORS), shown below.
4. `docker compose up -d`. For v0.2, read the setup token from `docker compose logs cadenza` and paste it in the
   setup page when asked; v0.1.7 (`:latest` today) just asks for the owner password.
5. On each machine: install `cadenza` (from source with `make web build` for v0.2 until v0.2.4 is tagged), run
   `cadenza login https://cadenza.example.com` and `cadenza setup`.

### Storage

Any S3-compatible store works if your machines and phone can reach it over HTTPS: SeaweedFS, Garage, AWS S3,
Cloudflare R2, Ceph. Files go directly between the store and the CLI or apps through signed links. Uploads carry a
signed SHA-256 checksum so the store rejects bytes that don't match.

| Store | Notes |
|---|---|
| SeaweedFS 4.48+, Garage, AWS S3, Cloudflare R2 | Checksums supported. SeaweedFS 3.x accepts mismatched bytes: use 4.48 or later (tested in CI). |
| Backblaze B2 | Rejects checksum headers: set `CADENZA_S3_CHECKSUM=none`. The server still checks each file's size. Without checksums the store would take any bytes under a file's key, so the server never hands out an upload link for a file it already stores: asking to upload a file your account already has is told it exists, and asking to upload one stored only for another account is refused. Someone who knows a file's hash can therefore learn that it is stored, never read it: a file becomes an account's only after that account uploaded the bytes. Use a store with checksums if two accounts must be able to upload the same file. |
| MinIO | The community edition is archived (2026); prefer another store. |

The bucket needs CORS so the web app can upload photos and load files; uploads send the signed
`x-amz-meta-upload-id` header, which the rule must allow. For example with the AWS CLI:

```sh
aws --endpoint-url https://files.cadenza.example.com s3api create-bucket --bucket cadenza
aws --endpoint-url https://files.cadenza.example.com s3api put-bucket-cors --bucket cadenza --cors-configuration '{
  "CORSRules": [{"AllowedOrigins": ["https://cadenza.example.com"], "AllowedMethods": ["GET", "PUT", "HEAD"],
                 "AllowedHeaders": ["content-type", "x-amz-checksum-sha256", "x-amz-meta-upload-id"],
                 "ExposeHeaders": ["ETag"], "MaxAgeSeconds": 3600}]}'
```

## Configuration

All settings are environment variables.

| Variable | Default | Meaning |
|---|---|---|
| `CADENZA_PUBLIC_URL` | `http://localhost:8080` | The address phones and agents use. Links and cookies depend on it. |
| `CADENZA_ADDR` | `:8080` | Listen address. |
| `CADENZA_DISCOVERY` | `on` in Local mode, `off` in Public mode | Lets this server answer LAN discovery probes and announce its host name, mode, private (RFC 1918) LAN URL (`CADENZA_ADDR`), stable server id and version on UDP multicast `239.255.77.77:53320` (TTL 1, at most 2 KB), never content, secrets or pairing codes. Set `on` to opt in explicitly in Public mode or `off` to disable it; a loopback-only or public listen address is not announced. See [LAN discovery](lan-discovery.md). |
| `CADENZA_MODE` | (empty: stored setting if set; otherwise `public` when the URL or listen address is public, else `local`) | `local` or `public`. When set it wins and locks **Settings → Server mode**. Unset, the stored mode in **Settings → Server mode** applies; without one, a server whose URL and listen address are private starts Local and any other starts Public (a v0.1 database with an owner stores Public). Set `CADENZA_MODE=public` explicitly for a Public-mode deployment to keep the mode locked; see [Local mode](#local-mode) and [Public mode walkthrough](#public-mode-walkthrough). |
| `CADENZA_DATA_DIR` | `./data` | Local files: the SQLite database and trial-mode uploads. |
| `CADENZA_DATABASE` | `sqlite:$CADENZA_DATA_DIR/cadenza.db` | `sqlite:<path>` or `postgres://user:pass@host/db`. |
| `CADENZA_S3_BUCKET` | (empty: trial mode) | Bucket for files. Setting it turns on S3. |
| `CADENZA_S3_ENDPOINT` | (AWS) | The store's address as the server reaches it. |
| `CADENZA_S3_PUBLIC_ENDPOINT` | `CADENZA_S3_ENDPOINT` | The store's address as phones and agents reach it (used in signed links). |
| `CADENZA_S3_REGION` | `us-east-1` | Region. |
| `CADENZA_S3_ACCESS_KEY`, `CADENZA_S3_SECRET_KEY` | | Credentials. |
| `CADENZA_S3_CHECKSUM` | `sha256` | `none` for stores that reject checksum headers. |
| `CADENZA_VAPID_SUBJECT` | `mailto:admin@localhost` | Your contact address for browser push services. |
| `CADENZA_WEBPUSH_SERVICES` | (the browsers' own) | Comma-separated hosts a browser's push subscription may point at; each also allows its subdomains. The default is `fcm.googleapis.com,push.services.mozilla.com,push.apple.com,notify.windows.com` (Chrome, Firefox, Safari, Edge). |
| `CADENZA_EXPO` | | `1` to send Android notifications through Expo. |
| `CADENZA_EXPO_ACCESS_TOKEN` | | Your own Expo access token (turns on Expo; needed if your Expo project uses enhanced push security). |
| `CADENZA_FCM_SERVICE_ACCOUNT_FILE` | | Path to your own Firebase service account JSON, to send to Android directly through FCM. |
| `CADENZA_PUSH_RELAY` | `https://push.mutex.solutions` | The push relay for configured official iOS and Android app builds, run by Mutex Solutions; at registration the app sends its native token, platform and this server's relay id to it; notification sends carry only the notification kind, an id and a badge count, never text. `off` turns it off, or point it at your own relay. |
| `CADENZA_SMTP_URL` | (empty: email off) | SMTP server for sign-in links, email verification and invites: `smtp://user:password@host:587` (STARTTLS) or `smtps://user:password@host:465` (TLS from the start). Without it those emails are not sent. |
| `CADENZA_SMTP_FROM` | | Sender for those emails, e.g. `Cadenza <cadenza@example.com>`. Required when `CADENZA_SMTP_URL` is set. |
| `CADENZA_QUOTA_ARTIFACTS` | `0` (no limit) | Default artifact limit per account in Public mode. Admins can override it for one account (`POST /v1/accounts/{id}/quota`). |
| `CADENZA_QUOTA_MB` | `0` (no limit) | Default stored-file limit per account in megabytes (after dedupe). Admins can override it for one account. |
| `CADENZA_INVITES_PER_DAY` | `20` | How many account invites each admin may send per day; `0` uses the default 20. |
| `CADENZA_INVITE_DOMAINS` | (empty: any) | Comma-separated email domains that share invites to people may be sent to (`Share → Send to a person`, `cadenza share --to-person`); empty allows any. Account invites from **Settings → Invites** are not limited by this. |
| `CADENZA_ANDROID_APP_ID` | | Android package that may open this server's links directly (App Links), e.g. `dev.cadenza.app`. With the next variable it turns on `/.well-known/assetlinks.json`. |
| `CADENZA_ANDROID_CERT_SHA256` | | Comma-separated SHA-256 fingerprints (`AA:BB:…`) of that app's signing certificates; for a Play build, the Play App Signing certificate. |
| `CADENZA_APPLE_APP_ID` | | `<team id>.<bundle id>` of the iOS app that may open this server's links (Universal Links). Turns on `/.well-known/apple-app-site-association`. |
| `CADENZA_MIN_CLI_VERSION` | release default | Older `cadenza` commands are refused with the command that updates them. |
| `CADENZA_MIN_APP_VERSION` | release default | The oldest phone app this server serves; older apps ask to be updated. |
| `CADENZA_TRUSTED_PROXIES` | (empty: none) | Comma-separated addresses or CIDR ranges of your reverse proxies, e.g. `127.0.0.1,10.0.0.0/8`. Only requests arriving from one of them have `X-Forwarded-For` read, and the client is the rightmost address in it that is not one of your proxies; sign-in rate limits and the security log then see real clients instead of the proxy. Leave it empty when nothing sits in front of the server: a client could otherwise pick its own address. |
| `CADENZA_METRICS_TOKEN` | (empty: `/metrics` off) | Turns on `/metrics` for scrapers that send it as a Bearer token. At least 16 characters. |
| `CADENZA_LOG_FORMAT` | `text` | `json` for one JSON object per line (log shippers). |
| `CADENZA_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error`. |
| `CADENZA_WEB_URL` | `CADENZA_PUBLIC_URL` | Where people open the web app. Another origin turns on the split shape (below). |
| `CADENZA_CORS_ORIGINS` | | More web origins allowed to call the API from a browser, comma-separated (preview deploys). |
| `CADENZA_SSO_ALLOW_HTTP` | | `1` accepts a company SSO issuer on plain `http://` instead of `https://`, for trying a provider on the same machine; never in production. |
| `CADENZA_SSO_ALLOW_LOOPBACK` | | `1` lets the company SSO provider be on this computer's own addresses, for tests and trials with every server on one machine (such as a local Keycloak); SSO providers are otherwise reached only on public addresses. Never in production. |
| `CADENZA_SHARE_HOSTS_LOOPBACK` | | `1` lets share hosts be on this computer's own addresses, for tests and trials; share hosts are otherwise reached only on public addresses. Never in production. |
| `CADENZA_TERMS_URL`, `CADENZA_TERMS_VERSION` | | Your terms of service and their version. Set both or neither; with them, first-run setup needs the current version accepted, and the server records who accepted which version. Bump the version when people must accept again. |
| `CADENZA_PRIVACY_URL`, `CADENZA_SUPPORT_URL`, `CADENZA_STATUS_URL` | | Links the apps show: your privacy policy, support (`https://` or `mailto:`) and status page. |

## One port, or web and API on separate domains

By default one program on one port serves everything: the web app at `/`, the API under `/v1/`, agents at
`/mcp`. To put the web app somewhere else (Cloudflare Pages, any static host) and keep the API on its own domain
(ADR-0020):

1. Build the web app once (`cd client && pnpm --filter @cadenza/web build`) and replace `dist/config.js` with
   `window.cadenzaConfig = { apiUrl: "https://cadenza-api.example.com" };`. The same build works everywhere; only
   this file changes. `deploy/hosted/pages/build.sh` does both for Cloudflare Pages.
2. Run the server with `CADENZA_PUBLIC_URL=https://cadenza-api.example.com` (what the CLI, phones and agents use)
   and `CADENZA_WEB_URL=https://cadenza.example.com`.

The server then allows the web app's origin to call the API with its sign-in cookie, refuses writes that a
browser sends from any other origin, links to artifacts on the web app's address, and sends browsers that open the
API's address to the web app. **Use two names under one parent domain** (`cadenza.example.com` and
`cadenza-api.example.com`): browsers count them as the same site, so the sign-in cookie keeps its `SameSite`
protection. Fully unrelated domains are not supported by the web app yet. Allow the web app's origin in your
object store's CORS rule too.

`deploy/local-hosted/` runs this shape on one machine with local HTTPS, and `deploy/hosted/` is the deployment
shape for the planned hosted service at cadenza.mutex.solutions (not launched yet).

## Reports and takedowns

A server open to the public gets reports. Anyone can report a page or file on it at `<web app>/report` (a
copyright takedown notice or an abuse report); nothing changes until you decide. As the owner or an admin, list them with
`GET /v1/reports` and decide with `POST /v1/reports/{id}/decide` and `{"action": "disable" | "reject" | "restore" |
"uphold", "note": "…"}`. Disabled content answers `451` with a link to the counter-notice form
(`<web app>/report/counter`); after a counter-notice the content may be restored once 10 business days have passed,
unless the reporter went to court (uphold). `/metrics` has `cadenza_reports_open` and
`cadenza_takedowns_restore_due` for alerts. [docs/hosted/runbook.md](hosted/runbook.md) has the operator's steps.

## LAN discovery

In Local mode `CADENZA_DISCOVERY` defaults to on: a server listening on a private (RFC 1918) address
answers UDP multicast probes on `239.255.77.77:53320` and announces its host name, mode, private
(RFC 1918) LAN URL, stable server id and version so apps can find it without a typed address. In Public mode
it defaults to off, so a server behind a TLS proxy does not announce a cleartext LAN URL unless you set
`CADENZA_DISCOVERY=on` explicitly. Nothing else is sent: no content, secrets, user names, email addresses or
pairing codes; public addresses are never announced. In **Settings → Machines → Pair a machine** the dialog
lists the server's pending pairings that started from a private address under **Waiting on this network** and
refreshes every 2 seconds while open; the list is hidden in Public mode and for non-admin accounts, duplicate
waiting names are flagged, codes come only from the authenticated `GET /v1/discover/pending` call, and
approving still needs a click. Loopback-only servers are not announced, and interfaces are re-checked each
tick so late networks and DHCP changes work (order systemd units after `network-online.target`). With Docker,
discovery needs `--network host` on Linux; the default bridge (`-p 8080:8080`) hides it from the LAN. The
default and the announced mode follow the mode the server started in; a switch in **Settings → Server mode**
applies to discovery after a restart. Protocol,
security rules and a manual smoke recipe: [LAN discovery](lan-discovery.md).

## Local mode

Local mode is one person's server on a private network: loopback, home networks (10/8, 172.16/12, 192.168/16,
IPv6 ULA) and Tailscale (100.64/10, `*.ts.net`). With `CADENZA_MODE=local` the server refuses to start if
`CADENZA_PUBLIC_URL` or `CADENZA_ADDR` is a public address, and it refuses every request that comes from, or was
forwarded (`X-Forwarded-For`, `Forwarded`, …) from, a public address. Unset, the effective mode is the stored
setting from **Settings → Server mode** if one exists, otherwise `public` when `CADENZA_PUBLIC_URL` or
`CADENZA_ADDR` is a public address and `local` when both are private. A fresh database on a private address
therefore starts Local and refuses public requests until an admin switches it to Public under
**Settings → Server mode**; a fresh database with a public URL or listen address starts Public. A server upgraded
from v0.1 has the stored setting `public` if it has an owner, so an internet-facing server keeps working after the
upgrade. Switching to Local is refused while a public address is configured or more than one account exists; set
`CADENZA_MODE=public` explicitly for any new Public deployment to lock the mode.

A new phone or browser connects once by approval: it asks to connect and shows a code, and you approve the code
in the app on a device you already use (Settings, Your devices), or on the server's own computer:

```sh
cadenza-server device list            # phones and browsers waiting, with their codes
cadenza-server device approve KQ7-4XM
cadenza-server device deny KQ7-4XM
```

These commands talk to the running server with a key it writes to `$CADENZA_DATA_DIR/console.key` at start
(readable only by the account running the server), so run them as that account with the same configuration.
Approved devices are listed in the app and can be removed, which signs them out. The owner password keeps working.

## Public mode walkthrough

Public mode is for a team, a company or a share host: accounts (owner, admin and member), each its own workspace,
passkeys, email links, company SSO, invites, per-account quotas, public links and sending to people. Local mode is
one person's private server and refuses public addresses. **A fresh database on a private address starts in Local
mode; with a public URL or listen address it starts Public.** Set `CADENZA_MODE=public` explicitly for a Public
deployment (in `cadenza.env`, compose or the service environment) so the mode is locked; unset, a stored setting in
**Settings → Server mode** decides and an admin can change it. Switching back to Local is refused while more than one
account exists or a public address is configured. Use HTTPS (`CADENZA_PUBLIC_URL=https://…`) and Postgres for a
public server (see [limits](limits.md)).

1. **First run.** Start the server with `CADENZA_MODE=public` (recommended on a new database to lock Public mode), read the setup token from its log
   (`docker logs cadenza 2>&1 | grep -o 'cz_setup_[A-Za-z0-9_-]*'`), open the app, choose the owner password and
   paste the token. If the server has terms (`CADENZA_TERMS_URL` and `CADENZA_TERMS_VERSION`), the setup page
   shows the checkbox to accept them. Add a passkey under **Settings → Your passkeys** and keep the recovery codes.
2. **Sign-in methods.** Under **Settings → Sign-in** (owner and admins) choose passkeys, email links and
   password; a new server starts with passkeys and email links on and password and SSO off. An owner upgrading
   from v0.1 keeps the password until they add a passkey.
   Email-link sign-in needs a **verified email address** on the account. Set it with
   `POST /v1/auth/email-address` (`{"email":"you@example.com"}`, signed in as that account), then open the link in
   the verification email (single use, 24 hours). The web app shows a pending address and a **Resend verification
   email** button under **Settings → Sign-in**; entering a new address is API-only in this release.
3. **Email (SMTP).** Set `CADENZA_SMTP_URL` and `CADENZA_SMTP_FROM` and restart. The URL is
   `smtp://user:password@host:587` (STARTTLS, the default port) or `smtps://user:password@host:465` (TLS from the
   start); only a mail server on the server's own computer may be reached in plain text. The server sends one-time
   sign-in links (10 minutes, only in the browser that asked), email verification links, account invites and share
   invites. Without SMTP, email-link sign-in is unavailable, addresses cannot be verified and invite emails are
   not sent (an account invite still shows its link once, to copy).
4. **Company SSO (OpenID Connect).** Open **Settings → Sign-in → Company SSO** as an owner or admin. Enter the
   display name, issuer URL (must be `https://`), client ID, client secret, allowed email domains, optional admin
   group and **SSO only**. Press **Save** first: **Test sign-in** uses the saved settings and is disabled until
   they are on. Test in separate, signed-out browser profiles — one ordinary member and one in the admin group —
   because the browser you administer from is already signed in. Full Keycloak steps and troubleshooting:
   [sso-keycloak.md](sso-keycloak.md). Accounts are matched by issuer and subject, never by email alone; the
   first allowed sign-in creates a member. Roles and membership are re-read at every SSO sign-in, not when a
   token is renewed; an existing SSO session keeps its role until it ends (12 hours idle, 7 days at most).
5. **Invites and accounts.** Admins manage people under **Settings → Accounts** (role, usage, suspend or lift
   suspension) and **Settings → Invites** (invite by email as member or admin, cancel a pending invite). An account
   invite is valid for 14 days and each admin may send `CADENZA_INVITES_PER_DAY` a day (default 20). Invite and
   role changes appear in the security log under **Settings → Signed-in devices → Security log**.
   **Known limit in this release:** the sign-up page that accepts an account invite is not wired into the web app
   yet — `POST /v1/invites` creates and emails the link, but the recipient cannot finish sign-up with it. Until
   that lands, create accounts through company SSO. Share invites (`Share → Send to a person` to an address with
   no account) email an `/invites/<token>` link; the recipient signs in to this server first (SSO can create the
   account), then opens the link again to collect the copy as a share request.
6. **Quotas and limits.** Defaults for every account come from `CADENZA_QUOTA_ARTIFACTS` (artifacts) and
   `CADENZA_QUOTA_MB` (stored file megabytes after dedupe); `0` means no limit. Admins set per-account overrides
   with `POST /v1/accounts/{id}/quota` (`{"max_artifacts": N, "max_bytes": N}`; clear both to `0` to return to the
   server defaults). Admins change members' limits; only the owner changes an admin's, and the owner's limits
   cannot be changed here. Usage is shown under **Settings → Accounts**; quota checks apply to uploads, generated
   artifacts, account imports and `.cadenza` files. A person may send up to 60 copies to people an hour and 20
   share invites a day; `CADENZA_INVITE_DOMAINS` limits share-invite recipients to the listed email domains.
7. **Moderation.** Anyone can report a page or file at `<web app>/report`; see [Reports and takedowns](#reports-and-takedowns).
   Operators can also read what is stored — see the operator section of [SECURITY.md](../SECURITY.md#servers-with-many-accounts).

## Notifications

- **Browsers and installed web apps** (Android, desktop, iPhone with iOS 16.4+ after "Add to Home Screen") use
  Web Push. It needs no outside account: the server makes its keys on first start and keeps them in the database.
- **An Android app you build** can use Expo push with your own Expo project and Firebase credentials: build the
  app with EAS under your Expo account (see `client/apps/mobile/README.md`), then set `CADENZA_EXPO=1` (and
  `CADENZA_EXPO_ACCESS_TOKEN` if your project uses enhanced security). Or send straight through FCM with
  `CADENZA_FCM_SERVICE_ACCOUNT_FILE`. **Direct Expo/FCM delivery requires `CADENZA_PUSH_RELAY=off` on the server**:
  the app prefers the relay whenever the server offers it, even when it also has its own Firebase/Expo
  configuration. The release APK attached to releases is built without a Firebase client configuration, so it
  cannot get a push token and does not receive notifications until built with your own project.

- **Configured official iOS and Android app builds** (built with the app's own push credentials) get notifications
  through the Cadenza push relay (`client/services/relay`), because only the app's publisher can send to it. By
  default that is `https://push.mutex.solutions`, the relay run by Mutex Solutions. At registration the app sends
  the relay its native push token, platform and this server's relay id and gets a sealed handle; your server sends
  it only "this phone, this kind, this id" and a badge count, signed with a key it makes on first start, and the
  phone then fetches the details from your server. The relay never sees titles or text for a notification. A
  phone's sealed handle lasts 90 days; the official app renews it automatically before it expires, or sooner if the
  server reports it gone. Set `CADENZA_PUSH_RELAY=off` to stop using the relay, or run the same open-source relay
  yourself with your own app build. Notifications built into your own app with your own Expo project or Firebase
  credentials go through those services with your own keys only when `CADENZA_PUSH_RELAY=off`; otherwise the app
  chooses the relay route the server offers.
- **UnifiedPush (server support; shipped apps do not register one)**: the server accepts a device registered with
  provider `unifiedpush` pointing at a distributor's endpoint (for example ntfy, registered through the device API)
  and sends it encrypted Web Push messages directly, with no relay. The shipped iOS and Android apps do not select
  or register a UnifiedPush distributor in this release. The distributor must be reachable at a public address:
  push messages are never sent to loopback, private, link-local or multicast addresses (checked on the address
  actually dialled), go through no proxy and follow no redirects.

Every send is logged; the app's settings page shows the log and has a test button. Settings → Notifications
also chooses which kinds notify, quiet hours (held back, then one summary when they end) and private titles
(on by default: lock screens show "Claude Code asks a question", never what it wrote).

## Links

Every artifact has one address, `<CADENZA_PUBLIC_URL>/a/<id>`; public copies are `/p/<slug>` and copies sent to
people `/s/<slug>`. Old `/t/<id>` links redirect to `/a/<id>`. Pasting any of these into the app (Open a link)
asks the server what it is through `GET /v1/links/resolve`: a signed-out caller learns nothing about private
links, not even whether they exist. A phone's browser shows **Open in Cadenza**, which hands the link to the
app (`cadenza://open?url=…`). To have links open your own build of the app directly, set the `CADENZA_ANDROID_*`
and `CADENZA_APPLE_APP_ID` variables above; without them the well-known files answer 404.

## Operating

- **One server per database.** Live updates (the apps' change stream, agents waiting for replies) are put in
  order inside the server process, so only one server may use a database at a time. A second one refuses to
  start with "another Cadenza server is using this database; only one may run at a time". With Postgres the
  server takes an advisory lock before running schema migrations and holds it for as long as it runs; with SQLite
  it locks `<database file>.lock` before migrations next to the database. Both are released when the process stops,
  even if it crashes. This refuses an older or newer second server before it can change the running server's schema.
- **Upgrades and deploys: stop the old server before starting the new one.** Blue-green, rolling or other
  overlapping deploys don't work: the new server can't start while the old one runs. The apps reconnect and catch
  up on their own after the few seconds of downtime.
- The Postgres `events` sequence must hand out one number at a time (`CACHE 1`, the default). The server checks
  this at startup and tells you the fix if someone changed it.
- `cadenza-server owner reset-password` sets a new owner password (reads it from stdin). Stop the server first:
  like a second server, it needs the database to itself.
- Back up regularly; see [Backups](#backups) and the short checklist in [backups.md](backups.md).
- Sizes and rates the server is measured for, and when to move to Postgres: [limits.md](limits.md).
- The change log keeps 30 days; apps that were offline longer reload everything.

## Backups

```sh
cadenza-server backup /backups/cadenza-$(date +%F).tar.gz     # safe while the server runs
cadenza-server restore /backups/cadenza-2026-12-15.tar.gz     # stop the server first
```

Both read the same `CADENZA_*` settings as the server. With Docker, run them in the server's image with the
same volume and environment, e.g.
`docker run --rm -v cadenza:/data -v "$PWD":/backups ghcr.io/mutex-solutions/cadenza backup /backups/cadenza.tar.gz`
(for `restore`, stop the server container first).

- **What is in a backup:** the whole database and, in trial mode, the files on disk, in one `.tar.gz` with a
  `manifest.json` (the cadenza-server version, the database engine, the schema version, and a SHA-256 for every
  entry).
- **A backup holds secrets.** The database has the owner password hash, machine and session key hashes, the
  link-signing secret and the Web Push keys, and your files are in it too. Store backups as privately as the server
  itself: readable only by you, encrypted if they leave the machine (`age`, `gpg`, or an encrypted bucket).
- **Consistent while serving.** SQLite is copied with `VACUUM INTO` and Postgres with `COPY` of every table, each
  inside one read transaction, so a backup of a running server is a single moment. The database is copied first,
  with the file hashes it references; the files are copied after it and each stored file is checked against its
  SHA-256 name. If any referenced file is missing (for example because deletion removed it while the backup ran)
  or corrupt, the backup fails loudly, names every missing hash, and leaves no backup file behind rather than
  silently omitting it.
- **Postgres** needs no `pg_dump`: the server's own connection does the copy, so it works from the distroless
  image and against any Postgres version the server supports. `pg_dump` remains a fine extra safety net.
- **Files in S3 are not included.** They are named by their SHA-256 and never change, so back the bucket up on its
  own with your store's replication or a copy tool. But stored files are **not immortal**: the hourly sweep purges
  a deleted artifact 7 days after deletion (and archived artifacts after the owner's 30- or 90-day retention
  setting, when one is chosen), and deletes its files from disk or S3 once no account still holds them. A file
  another account also holds stays. Copies on share hosts are independent and are not touched.
- **Back up the bucket with versions.** Use bucket versioning (or dated copies such as `rclone copy` into a new
  folder per day; plain `rclone sync` mirrors deletions) and keep them **at least as long as your database
  backups**, including the retention window above. Deleting content is part of normal use, so a file an older
  database backup names may already be gone from the live bucket. To restore a database backup taken at time T,
  the bucket must contain the files that existed at T: use the matching version/snapshot, or the live bucket only
  if you know nothing has been purged since T. Newer files in the bucket are harmless. Never run a restore drill
  against the production bucket.
- **Restore** checks every entry against the manifest, every file against its SHA-256 name, the SQLite copy with
  `PRAGMA integrity_check`, and that there is room (the unpacked size plus the database once more) before it
  writes anything. It refuses a database or file folder that already holds data, refuses while a server runs on
  that database (the same claim a second server would hit), and then migrates the schema to this release. It
  restores into the same engine it was taken from; a backup made by a newer cadenza-server needs that version or
  later.
- **`--force`** replaces the database but keeps the old one aside until the next forced restore: SQLite as
  `<database file>.before-restore`, Postgres as the tables (and functions) in the schema `cadenza_before_restore`.
  Files are **merged**, not replaced: files already in the folder stay, since a file's name is its content.
- **Test your backups into an isolated place:** start the scratch process with a **clean environment** (`env -i`,
  or unset every `CADENZA_*` variable): `CADENZA_DATA_DIR` alone does not override an explicit `CADENZA_DATABASE`
  or `CADENZA_S3_*` still set in your shell, so a scratch server could otherwise operate against production. Pass
  only scratch values: a freshly created temp dir (`mktemp -d`, mode 700) and explicit scratch SQLite path, or a
  **new, separate Postgres database** — never a production database or a second schema in it. In S3 mode point the
  scratch server only at a **separate scratch bucket** filled from the bucket snapshot matching the backup time,
  never at the production bucket (a scratch server runs the sweep and can delete objects). Isolate outbound
  connections too: leave SMTP unset, set `CADENZA_PUSH_RELAY=off`, supply no Expo/FCM credentials, and block
  outbound network so it cannot contact share hosts or your mail server. Start a separate server process against
  that restored copy on loopback on another port, open a few restored artifacts and **verify their attachments
  actually open** (a download and an image), not just that the list loads. Then delete the scratch database,
  scratch bucket and folder; the restore file holds secrets. CI runs the same restore drill on SQLite and Postgres
  for every change. The exact commands are in [backups.md](backups.md#test-it).

## Sending one artifact as a file

For one artifact you want to hand to someone outside Cadenza (by chat, email, a USB stick), export it as a signed
`.cadenza` file; the recipient opens it read-only in Cadenza. Keep the full server backup for whole-server moves.

```sh
cadenza-server export t_123 launch-plan.cadenza --name "Alex Le"   # with the server's CADENZA_* settings
cadenza-server open launch-plan.cadenza                            # prints sender, title and version
cadenza-server open launch-plan.cadenza --accept                   # a first sender needs --accept
```

These commands open the server against its configured database, as every server process does, so **stop the
running server first** (one server per database); otherwise the command fails with the database-lock error. While
the server runs, use the web app's **Export as a file** and **Open a `.cadenza` file** instead.

- The export is the artifact's latest version: text, files and filled template data, signed with the account's key.
  Whoever receives it can pass it on; they cannot change it without breaking the signature.
- Opening a file from someone new shows their name and key fingerprint and asks before adding it; `--accept` (or
  **OK** in the app) records that sender as known. An opened file becomes a new read-only upload in the library,
  attributed to the sender, and its files count against your storage quota. The opened artifact is owned by you and
  can't be edited back into the original.
- In the web app: **⋯ → Export as a file** on an artifact, and **+ → Open a `.cadenza` file** in the library.
  The server refuses to open an artifact from someone whose key is unknown until accepted; if the server already
  opened a file from that sender, later files open without asking.
- A `.cadenza` file is not a public link: it is a copy of that one version, and revoking access to the artifact
  does not reach copies already sent.

## Share hosts

A private server publishes public links through a share host: another Cadenza server in Public mode that keeps
frozen copies. Any server you run in Public mode can be one, and the deployment tooling for cadenza.mutex.solutions
(not launched yet) is included. See [share hosts](share-hosts.md), and [limits](limits.md) for when to run it on
Postgres.

## Health, logs and metrics

- **`GET /healthz`** checks that the database reads and writes and that file storage works (a file written and
  removed on disk, or the bucket answering). It answers `200` with
  `{"database":"ok","status":"ok","storage":"ok"}`, or `503` with the failing part marked `failing`. Causes go to
  the log, never to the answer. On SQLite the database check also fails while the server cannot checkpoint the
  write-ahead log (copy it into the database file, every second, and restart it when it is long), for example when
  reads that never finish keep it in use; the log says why. A result is reused for 2 seconds and each check times out after 3, so probing it
  often is cheap.
- **Request logs:** one line per request with `request_id`, `method`, `route` (the pattern, such as
  `GET /v1/threads/{id}`, never the path with its ids), `status`, `duration_ms` and `bytes`. Query strings,
  headers, cookies, keys and content are never logged. Health checks and scrapes log at `debug` only.
- **Panics** in a request are logged at `error` with the request id and the stack, counted in
  `cadenza_http_panics_total`, and answered with `500`.
- **Request ids:** a well-formed `X-Request-Id` from your proxy (up to 64 letters, digits, `.`, `_`, `-`, `:`) is
  kept; otherwise the server makes one. It is returned on every response and as `request_id` in error bodies, so
  a user's error can be found in the log.
- **`GET /metrics`** (Prometheus text format) is off until you set `CADENZA_METRICS_TOKEN`; scrapers then send
  `Authorization: Bearer <token>`. It is not "local only" because behind a reverse proxy every request looks
  local. It has requests and their durations per route pattern and status, database connection pools
  (`write` and `read` on SQLite, `main` on Postgres), SQLite's write-ahead log checkpoints (`cadenza_sqlite_*`),
  the live event bus (subscribers, held events, lag, dropped subscribers), open live streams, goroutines and the build
  (`cadenza_build_info`). A Prometheus job:

  ```yaml
  - job_name: cadenza
    scheme: https
    authorization: {credentials_file: /etc/prometheus/cadenza-token}
    static_configs: [{targets: ["cadenza.example.com"]}]
  ```

## Updating the agent CLI

`cadenza upgrade` replaces the CLI with the latest release (or `--version 0.2.1`) after checking the download
against the release's `checksums.txt`; `--check` only reports. It refuses, with the right command, when Homebrew,
Nix or Scoop installed it, or when it may not write to its folder. When the server needs a newer CLI, every
command prints one line saying so and how to update; see [RELEASING.md](../RELEASING.md#deprecation-policy) for
how long older CLIs keep working.
