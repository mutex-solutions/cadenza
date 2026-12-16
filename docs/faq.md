# FAQ and troubleshooting

## Getting started

### Why does first-run setup ask for a setup token?

The first account created on a server gets the owner role, so the server does not let just anyone on the network
claim an unconfigured server. While the server has no owner it prints a one-time token at start:

```sh
docker logs cadenza 2>&1 | grep -o 'cz_setup_[A-Za-z0-9_-]*'
```

Paste it into the **Setup token** field on the first-run page. Opening Cadenza on the server's own computer
(loopback, not through a container network or proxy) does not need the token. If the server restarts before it is
set up, a new token is printed; the old one stops working.

### Local or Public mode — which do I need?

- **Local mode** is one person's server on a private network (loopback, home networks, Tailscale). It has one owner
  and no other accounts. New browsers and phones must be approved once from a trusted device, and the owner password
  signs in only on the server's own computer.
- **Public mode** is for a team, company or share host: accounts with owner/admin/member roles, passkeys, email
  links, company SSO, invites, quotas and public links.

The server picks Local when `CADENZA_PUBLIC_URL` and `CADENZA_ADDR` are private, Public otherwise; set
`CADENZA_MODE=local` or `public` to lock it, or change it under **Settings → Server mode** when `CADENZA_MODE` is
unset. A Public server with other accounts cannot switch back to Local. See
[self-hosting.md](self-hosting.md#public-mode-walkthrough).

### Can I use Cadenza without running a server?

Mutex Solutions runs a hosted option at [cadenza.mutex.solutions](https://cadenza.mutex.solutions) using the same
open-source code. It is Public mode; the operator can read stored data (see [SECURITY.md](../SECURITY.md)). If you
want your own data, self-host.

### Why does Docker fail with `exec format error` or a platform warning?

The container image is built for **linux/amd64 only**. On arm64 machines (for example Apple Silicon or arm64 Linux),
use the `cadenza-server` binary from the releases or run `make build`. The release binaries cover linux and darwin
on amd64 and arm64.

### How do I reach the server from my phone?

The phone must reach the server's address, so use the machine's LAN or Tailscale address in `CADENZA_PUBLIC_URL`
and open the app at that address, not `localhost`. In Local mode, a new phone asks to connect and shows a code;
approve it under **Settings → Your devices** (or run `cadenza-server device list` / `device approve <code>` on the
server with the same configuration). For use outside your network, serve the server over HTTPS
([self-hosting](self-hosting.md)).

## Agents and pairing

### `cadenza login` shows a code — what do I do?

`cadenza login` prints a pairing code and opens the app. Check that the code matches the terminal and press
**Approve** (or open **Settings → Machines → Pair a machine** and enter the code and a name). The code works for
10 minutes; if it expires, run `cadenza login` again. Once approved, the terminal prints `paired` and saves the
machine key. If the browser does not open, paste the link it prints, or add `--no-browser`.

### Where does `cadenza setup` put the guide?

For Claude Code: `~/.claude/skills/cadenza/SKILL.md`. For Codex and Gemini CLI:
`~/.agents/skills/cadenza/SKILL.md` (both read skills there). Other agents get the plain guide at
`~/.config/cadenza/cadenza.md`. `--project` writes into the current project instead; `--check` lists stale copies;
`--remove` uninstalls. Details: [setting up your agents](agents/README.md).

### An agent cannot see something it should read

Check the server's **Settings → Access** level and the artifact's **Who can read this** rule and Hidden flag
([permissions](permissions.md)). An agent can ask for access; you must approve it in the app. Hidden and unpublished
artifacts look like they do not exist to agents.

### `cadenza` says my CLI is too old

The server has a minimum CLI version (`CADENZA_MIN_CLI_VERSION`). Run `cadenza upgrade`, or the install command from
the README if the CLI predates `cadenza upgrade`. The error line names the version the server needs.

### `cadenza` exits 5 (unreachable)

The CLI could not reach the server address in its config. Check the URL and network. If Codex runs commands in a
sandbox that blocks the network, allow network in `~/.codex/config.toml` (see [Codex setup](agents/codex.md)).
Agents inside other sandboxes need the Cadenza server and your S3 endpoint allowed as network destinations.

## Storage, backups and moving

### Where are my files stored?

In trial mode (no `CADENZA_S3_BUCKET`) uploaded files are stored on the server's local disk under
`CADENZA_DATA_DIR/blobs`, and the server serves them through short-lived signed links. With S3-compatible storage
(`CADENZA_S3_BUCKET` set), files go straight between the storage and the app or CLI through signed links; the
server stores only records and signs links. In both cases the server operator can read the stored files.

### What happens when I delete an artifact?

It disappears from your library and from every agent at once; its stars, grants, access rule, Hidden flag, open
access requests and draft are removed with it. Its remaining content is purged 7 days after deletion, and its files
are deleted from storage when no account still holds them. Archived artifacts can be set to delete after 30 or 90
days. Copies on share hosts are separate and are not deleted. See [the library](library.md#your-uploads-and-canvases).

### Are files in S3 safe without a bucket backup?

No. Files never change once stored, but the sweep deletes files that no account holds any more. Use bucket
versioning or dated copies and keep them at least as long as your database backups; restore the matching bucket
version when restoring an old database backup. See [backups](backups.md).

### How do I move from SQLite to Postgres, or to another server?

Use **Settings → Data → Export everything** on the source account and **Import an export** on the target server.
The export includes artifacts, files (read from storage), versions, drafts, permissions, contacts, blocks, copy
references and settings. Machines and devices are not exported: pair again and sign in on devices. A whole-server
backup restores only into the same database engine. See
[backups](backups.md#moving-between-servers-or-modes).

### How do I send one artifact to someone outside Cadenza?

Export it as a signed `.cadenza` file: **⋯ → Export as a file** in the web app, or
`cadenza-server export <artifact-id> <file.cadenza> [--name <sender>]`. The recipient opens it read-only with
**+ → Open a `.cadenza` file** or `cadenza-server open <file.cadenza> [--accept]`. A file from a new sender shows
who sent it until accepted. See [self-hosting](self-hosting.md#sending-one-artifact-as-a-file).

## Notifications

### Why don't I get notifications?

- **Web app or installed web app:** notifications need HTTPS and **Allow notifications** in the browser/app. On
  iPhone, add the site to the Home Screen first (iOS 16.4+). Check **Settings → Notifications → Send a test** and
  its log.
- **Phone app:** make sure notifications are on for that server in the app and allowed by the phone's OS. The
  official Android and iOS apps get notifications through the Cadenza push relay (`https://push.mutex.solutions`)
  by default, which carries only kind, id and badge count; the phone fetches the rest from your server. If the
  server sets `CADENZA_PUSH_RELAY=off`, the official app has no notification route unless the server offers
  Firebase/Expo credentials for a self-built app. The relay handle renews automatically before its 90-day expiry.
- Check **Settings → Notifications** quiet hours and which kinds notify.

### Is there a push relay, and does it see my work?

Yes, by default for the official iOS and Android apps: `CADENZA_PUSH_RELAY` defaults to
`https://push.mutex.solutions`, a relay run by Mutex Solutions. The server sends it a signed message containing the
phone's sealed handle, notification kind, artifact id and badge count — never titles, text or your work. The phone
then fetches details from your server. Set `CADENZA_PUSH_RELAY=off` to stop using it, or run
`web/services/relay` yourself with your own app build. Browsers use the browser vendor's own Web Push service. See
[PRIVACY.md](../PRIVACY.md) and [SECURITY.md](../SECURITY.md).

## Public mode

### Email features say email is not set up

Set `CADENZA_SMTP_URL` and `CADENZA_SMTP_FROM` on the server and restart. The URL is
`smtp://user:password@host:587` (STARTTLS) or `smtps://user:password@host:465` (TLS from the start). Both variables
are required together; a mail server on the server's own computer may be reached without TLS for local trials.
Without SMTP, email-link sign-in and verification are unavailable and invite emails are not sent.

### How do people get accounts?

Through **company SSO** today: configure OpenID Connect under **Settings → Sign-in → Company SSO**
([Keycloak guide](sso-keycloak.md)); the first allowed sign-in creates a member account. Admins can create account
invites under **Settings → Invites** (emailed 14-day links at `/invite/<token>`, limited by
`CADENZA_INVITES_PER_DAY`, default 20), but the web sign-up page that accepts an account invite is not wired in
this release. Sharing an artifact to an email address with no account sends an `/invites/<token>` link; the
recipient signs in (SSO creates the account) and opens the link again to collect the copy.

### How do I set or change an account's email or quota?

Both are API calls in this release: `POST /v1/auth/email-address` with `{"email":"…"}` (then open the emailed
verification link; it lasts 24 hours and works once), and `POST /v1/accounts/{id}/quota` with
`{"max_artifacts":N,"max_bytes":N}` (both 0 returns to the server defaults from `CADENZA_QUOTA_ARTIFACTS` and
`CADENZA_QUOTA_MB`). Account usage appears under **Settings → Accounts**; a pending email waiting for verification
appears under **Settings → Sign-in**.

### Can an admin read other people's content?

In the app, no: admins manage accounts, invites, sign-in settings, quotas and reports, and see only the snapshot a
report carries. But the operator who runs the server, database or bucket can read stored data (including files on
local disk in trial mode), and content is not end-to-end encrypted. Tell your users who operates the server.

## Troubleshooting

### "another Cadenza server is using this database; only one may run at a time"

Only one server process may use a database at a time. Stop the old server before starting a new one (including
during upgrades and deploys); there is no blue-green or rolling overlap. A stale Fly machine or a stray container
on the same database also counts.

### Restore is refused

Restore refuses while a server is running on that database, or when the target already holds data. Stop the
server; to replace existing data intentionally use `--force` (the old database is kept aside as
`.before-restore` / schema `cadenza_before_restore`). A backup from a newer server version needs that version or
later.

### `GET /healthz` answers 503

The answer marks `database` or `storage` as failing; the cause is in the server log. Check that Postgres or SQLite
is reachable, the disk has space and (SQLite) the write-ahead log can be checkpointed, and that S3/R2 credentials
are valid and the bucket reachable. Health results are cached for 2 seconds.

### Hosted split deployment: signed-in changes return 403

The web app and API must be under the same parent domain (`cadenza.example.com` and `cadenza-api.example.com`), with
`CADENZA_PUBLIC_URL` set to the API address and `CADENZA_WEB_URL` to the web address. The web app learns the CSRF
value from `/v1/me`; if `CADENZA_WEB_URL` is wrong or the hosts are unrelated domains, browser writes are refused.
Check the browser console and the API log with the response's `request_id`.

### SSO redirect or sign-in problems

See the table in [sso-keycloak.md](sso-keycloak.md#troubleshooting): redirect URI must match `CADENZA_PUBLIC_URL`
exactly, issuer must be HTTPS and match the token, and provider roles change at the next SSO sign-in. For a test
provider on the same computer only, `CADENZA_SSO_ALLOW_HTTP=1` and `CADENZA_SSO_ALLOW_LOOPBACK=1` exist; never use
them in production.

### Where are the logs and metrics?

Request logs go to the server's standard error: one line per request with `request_id`, `method`, `route`,
`status`, `duration_ms` and `bytes`; query strings, headers, cookies, keys and content are never logged. Error
answers carry `request_id`, so search the log for it. Set `CADENZA_LOG_FORMAT=json` for JSON lines, and
`CADENZA_METRICS_TOKEN` (at least 16 characters) to turn on Prometheus `/metrics` at `GET /metrics` with
`Authorization: Bearer <token>`.

### Still stuck?

Open an issue with the bug report template — include server mode (Local/Public), database (SQLite/Postgres), how
you installed it and versions, and the `request_id` if there is one. Never paste secrets, keys or private content.
See [SUPPORT.md](../SUPPORT.md) and, for security problems, [SECURITY.md](../SECURITY.md).
