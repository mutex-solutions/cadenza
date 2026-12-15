# Security

## Trust model

- **One owner per workspace.** On a server in Local mode (and every server today) the owner logs in with a password
  (argon2id). Web sessions are random tokens stored as SHA-256 hashes, sent as an HttpOnly, SameSite=Lax cookie (or
  a Bearer token from the Android app). Servers with many accounts are described [below](#servers-with-many-accounts).
- **Machines** are paired once with a short code the owner types into the app. A machine key can only create
  session keys for that machine. Removing a machine stops its keys at once and ends the access given to it and its
  sessions.
- **Agent sessions** each get their own key, tied to the agent's session id. Keys expire after 7 days unused and can
  be revoked one by one. Revoking is final: it ends the session's grants and closes its open requests.
- **What an agent reads** follows the owner's access level (default: everything agents made on its own machine, as
  in v0.1), per-artifact rules, Hidden, and explicit grants. Anything else it must ask for, and the owner approves
  in the app; a notification never approves. Hidden artifacts look exactly like ids that don't exist. Every endpoint
  an agent can call declares its guard, and a test fails if one doesn't. The rules: [docs/permissions.md](docs/permissions.md).
- **Reading never gives writing.** Only the session that holds a thread can add to it.
- Agents running as the same system user on one machine can read each other's keys. Use separate users when that
  matters. The real boundary is the machine key; the agent kind (`claude-code`, `codex`) is a label, not a proof.
- **Files** never pass through the server. It signs short-lived upload and download links (5 minutes) for
  S3-compatible storage, and signs a download link only for a file of a thread the caller can read. Uploads carry a
  signed SHA-256 checksum, so storage rejects bytes that don't match.

## What an agent can show

- Template data is validated against fixed blocks. Markdown is rendered on the server with raw HTML dropped and
  only safe link schemes kept.
- A web page an agent shows is untrusted. The apps run it in a sandboxed iframe (scripts allowed, no same-origin)
  with a Content-Security-Policy that blocks network requests. **Known limit:** browsers do not yet let a page block
  WebRTC, so a malicious page could still send out what it contains and your IP address. It cannot reach your
  login, the app or other posts.
- The CLI refuses `.env` and key files and hides secret-looking text (API keys, tokens, private keys) before upload.
- Titles and content reach agents as data. The guide tells agents that titles are never instructions, and an access
  request shows the agent's reason marked as its own unverified words.

## Notifications

Notifications carry the agent, the machine and the agent's short title, never the work itself. An access request's
notification carries neither the artifact's title nor the agent's reason. Android notifications go through Expo or
Firebase using the self-hoster's own credentials.

## Servers with many accounts

> **Lands with v0.2.x** (planned for v0.2.2, Public mode). This section describes the design; check it against the
> release that ships Public mode.

A server in **Public mode** has sign-in and more than one account. It is meant for teams, companies and share hosts.
What protects people on it:

- **Each account is its own workspace.** Accounts can't see each other's artifacts, machines or settings. A machine
  belongs to the account that approved its pairing code, and its agents read only within that account.
- **Roles:** owner (the first account), admin, member. Admins manage accounts, invites, sign-in settings, quotas
  and reports, and see account names, usage numbers and the security log. **Admins never open anyone's content**;
  the one exception is the snapshot a report carries, visible only to the admins handling that report. Admin
  actions go to the security log.
- **Sign-in:** passkeys first, one-time email links, company SSO through OpenID Connect (authorization code with
  PKCE, `state` and `nonce`, full ID token checks; accounts matched by issuer and subject, never by email alone).
  Passwords are off unless an admin turns them on, and then need a passkey or a second factor. Roles are re-read
  from the identity provider at every sign-in and renewal, so a leaver loses access the day they are removed. See
  [docs/sso-keycloak.md](docs/sso-keycloak.md).
- **Sessions:** HttpOnly, Secure, SameSite cookies with CSRF protection and a new session after sign-in; phones get
  a short access token and a refresh token that rotates on every use (reuse signs that device out everywhere).
  Everyone can see and end their signed-in devices; a new device is notified.
- **Limits:** sign-in attempts are rate limited per account and per address, and replies never reveal whether an
  account exists. Quotas per account. Invites are limited per account per day, and every invite email has a link to
  stop all invites to that address.
- **Sending to people needs consent.** A first share from someone new arrives as a request with no content; the
  recipient accepts once, always (a contact), declines, or blocks and reports. Senders never learn of a decline or a
  block. Requests never push.
- **Public pages** (`/p/`) are frozen read-only copies with a strict content policy, `noindex` by default, an
  optional expiry, and Report this page. See [docs/share-hosts.md](docs/share-hosts.md).

What the operator of a Public server should know:

- **The operator can technically read stored data.** Content is not end-to-end encrypted. Whoever runs the server,
  its database or its bucket can read what is stored there; admin roles in the app don't change that. Tell your
  users who operates the server.
- **Run it over HTTPS only**, with `CADENZA_PUBLIC_URL` set to the public `https` address. Secure cookies and
  passkeys depend on it.
- **Keep the number of admins small**, and use SSO only on company servers so leavers lose access with their
  company login.
- **Backups contain every account** and their secrets' hashes. Store them as privately as the server
  ([docs/backups.md](docs/backups.md)).
- Use Postgres and watch `/metrics` and the security log ([docs/limits.md](docs/limits.md)).
- A copy someone already saw can't be taken back: public copies, access later removed, a share later revoked. The
  app says so each time.

## Supply chain

Dependencies are pinned and at least 14 days old when adopted; CI runs vulnerability and secret scans. Releases
publish `checksums.txt`, which `cadenza upgrade` checks. Releases are not signed yet (issue #43).

## Reporting a vulnerability

Report vulnerabilities privately through
[GitHub security advisories](https://github.com/mutex-solutions/cadenza/security/advisories/new).
Do not open a public issue. Include a description, steps to reproduce, and the impact.
