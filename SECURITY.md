# Security

## Supported versions

| Version | Supported |
|---|---|
| v0.3 line (`0.3.x`) | Yes — security fixes are made here |
| `0.2.x` and earlier | No — upgrade to v0.3 |

Only the latest minor release line receives fixes. The server tells older CLIs and phone apps the minimum version
it serves (`CADENZA_MIN_CLI_VERSION`, `CADENZA_MIN_APP_VERSION`); see [RELEASING.md](RELEASING.md#deprecation-policy).

## Trust model

- **Local mode** is one owner's server on a private network. First-run setup needs the one-time token from the
  server's log unless it is opened on the server's own computer. A new browser or phone asks to connect and is
  approved once from a trusted device (or with `cadenza-server device approve`), and the owner password signs in
  only on the server's own computer. Web sessions are random tokens stored as SHA-256 hashes, sent as an HttpOnly,
  SameSite cookie (or a Bearer token from a phone app). Servers with accounts are described
  [below](#servers-with-many-accounts).
- **Machines** are paired once with a short code the owner types into the app. A machine key can only create
  session keys for that machine. Removing a machine stops its keys at once and ends the access given to it and its
  sessions.
- **LAN discovery** (`CADENZA_DISCOVERY`, on by default in Local mode and off in Public mode unless explicitly
  enabled) is link-local UDP multicast only: TTL 1, datagrams at most 2 KB, validated fields (announces reject
  unknown fields, bad URLs/userinfo and out-of-range values; probes ignore unknown fields within the size
  limit), private or loopback source IPs only, and at most one probe reply per source per 500 ms. An
  announcement carries only the server's host name, mode, private (RFC 1918) LAN URL, stable server id and
  version — no secrets, content, public addresses or pairing codes. Pending pairing codes are read only over the
  authenticated owner/admin `GET /api/v1/discover/pending` call, which returns only pairings started from a private
  or loopback source (never in Public mode), and the web list is hidden for non-admins and flags duplicate
  names. Discovery never trusts or approves anything by itself; pairing still needs the owner's click. Set
  `CADENZA_DISCOVERY=off` to disable it. See [docs/maintainers/lan-discovery.md](docs/maintainers/lan-discovery.md).
- **Private-address checks** (Local mode's "own network only" rule and the pairing origin above) trust the peer
  address and every forwarding header. A proxy that forwards without adding a header (for example Docker
  Desktop's userland proxy, where every client shows as `172.17.0.1`) makes every client look private; put a
  proxy that sets `X-Forwarded-For` in front, or use host networking.
- **Agent sessions** each get their own key, tied to the agent's session id. Keys expire after 7 days unused and can
  be revoked one by one. Revoking is final: it ends the session's grants and closes its open requests.
- **What an agent reads** follows the owner's access level (default: everything agents made on its own machine, as
  in v0.1), per-artifact rules, Hidden, and explicit grants. Anything else it must ask for, and the owner approves
  in the app; a notification never approves. Hidden artifacts the agent has no covering grant or explicit rule for
  (and that are not its own work) look exactly like ids that don't exist. Every endpoint an agent can call declares
  its guard, and a test fails if one doesn't. The rules: [Access](https://mutex.solutions/docs/cadenza/use/control-what-agents-can-read/).
- **Reading never gives writing.** Only the session that holds a thread can add to it.
- **The daily update check** is the one call a release makes without being set up or used: once a day, after its
  first whole day of running, a release built with a key asks `updates.mutex.solutions` for the newest version. It sends a random id, the version, how the
  server was installed and its mode, and takes a version number from the answer; nothing is downloaded. The switch in
  **Admin → Server**, `CADENZA_UPDATE_CHECK=off` or `DO_NOT_TRACK=1` turns it off
  ([docs/update-check.md](docs/update-check.md)).
- Agents running as the same system user on one machine can read each other's keys. Use separate users when that
  matters. The real boundary is the machine key; the agent kind (`claude-code`, `codex`) is a label, not a proof.
- **Files** with S3-compatible storage never pass through the server: it signs short-lived links for downloads
  (5 minutes) and uploads (15 minutes, longer for large files), and a download link only for a file of a thread the
  caller can read; uploads carry a signed SHA-256 checksum, so storage rejects bytes that don't match. In trial mode files are kept on the server's
  local disk under `CADENZA_DATA_DIR` and served by the server through the same short-lived signed links. In either
  mode, whoever operates the server, database or bucket can read the stored files; a stored file becomes an
  account's only after that account proves it uploaded the bytes (see [the security model](https://mutex.solutions/docs/cadenza/concepts/security-model/)).

## What an agent can show

- Template data is validated against fixed blocks. Markdown is rendered on the server with raw HTML dropped and
  only safe link schemes kept.
- A web page an agent shows is untrusted. The apps run it in a sandboxed iframe (scripts allowed, no same-origin)
  with a Content-Security-Policy that blocks network requests. **Known limit:** browsers do not yet let a page block
  WebRTC, so a malicious page could still send out what it contains and your IP address. It cannot reach your
  login, the app or other posts.
- The CLI refuses `.env` and key files. Before upload it hides secret-looking text (API keys, tokens, private keys) in
  titles, template data, Markdown and text files, and web pages. Other text files, such as logs and code, go up as they
  are, and it warns about what it found in them.
- Titles and content reach agents as data. The guide tells agents that titles are never instructions, and an access
  request shows the agent's reason marked as its own unverified words.

## Notifications

By default a notification says who and where ("Who and where"): an agent by its name if Cadenza knows that agent, otherwise
"An agent", a person by their @name, and the owner's computer by the name it has in Cadenza. It holds no title, no
question and no name an agent or a person wrote for themselves, other than the @name. Its owner can choose that it
names nobody ("No names"), or that it also shows those names and the question or the title ("Everything"). An access
request's notification carries neither the artifact's title nor the agent's reason. From v0.3.17 on "Who and where" also
holds for everybody who had left "Private titles" on in an earlier version; "No names" is the way back.

- **Configured official iOS and Android app builds** use the Cadenza push relay at `https://push.mutex.solutions`,
  run by Mutex Solutions, unless the server turns it off. At registration the app sends the relay its native push
  token, platform and this server's relay id to obtain a sealed handle; the server sends the relay that
  handle, the notification kind, an artifact id, a badge count and what the owner lets the notification show, signed
  with the server's key. With "No names" that is no text at all. The relay forwards the text and does not
  store it, and the phone fetches details from the server. The APK attached to
  releases is signed with the same key as the other official Android builds and uses the same relay.
  Self-hosters can set `CADENZA_PUSH_RELAY=off` or run their own relay with their own app build.
- **Android apps built with the self-hoster's own Expo/Firebase project** send through Expo or Firebase using the
  self-hoster's own credentials only when the server sets `CADENZA_PUSH_RELAY=off`; the app prefers the relay
  whenever the server offers it, even with its own Firebase/Expo configuration present.
- **Browsers and clients registering a UnifiedPush endpoint** send directly to the browser vendor's push service or
  the user's distributor; push endpoints are checked to be public push services and are never sent to private or
  loopback addresses. The shipped phone apps do not register a UnifiedPush distributor in this release.

## Servers with many accounts

A server in **Public mode** has sign-in and more than one account. It is meant for teams, companies and share hosts.
What protects people on it:

- **Each account is its own workspace.** A machine belongs to the account that approved its pairing code.
  Sharing one artifact opens its history, not the rest of the account or its machines and settings.
  People sign in on the artifact's server. **Can edit** includes answering agents and approving plans without
  another OK from the owner. Closing a share link stops new arrivals. Use **Remove** to end a person's access.
- **Roles:** owner (the first account), admin, member. Admins manage accounts, invites, sign-in settings, quotas
  and reports, and see account names, usage numbers and the security log. **The admin role alone does not open artifacts**;
  a report can show the admin handling it a snapshot of the reported version, not the artifact's history. For a
  reported copy, that admin also sees its current text while the report is open. The admin handling the report is
  another one than the admin it is about, if there is another. Admin actions go to the security log.
- **Sign-in:** passkeys first, one-time email codes (6 digits, bound to the browser or app that asked, 5 tries per
  code, 10 minutes; ten wrong codes for an address lock its codes for an hour, then a day, while the email's link,
  which works only in the browser that asked, keeps working; 3 emails per address per 10 minutes). The phone app has
  no human check on this path, so its requests get stricter limits (2 emails per address, 5 requests and 10 codes
  per client address a minute); App Attest and Play Integrity are the planned follow-up. With
  `CADENZA_TURNSTILE_SITE_KEY` and `CADENZA_TURNSTILE_SECRET`, the web app's public forms (sign-in code, owner setup,
  report, counter-notice, invite) also need Cloudflare Turnstile's check (each token once; refused, retryably, if Cloudflare can't be
  reached). **Accepted risk:** the phone app's code requests are exempt, so a script outside a browser can claim
  to be the app; browsers can't (requests with a browser's `Origin` or `Sec-Fetch-Mode` are refused on the app
  path), the app's emails carry a code but no link, its codes finish only through the app's token exchange and set
  no cookie, and its budgets are stricter, on top of the per-attempt and per-address limits. App Attest and Play
  Integrity are the planned fix. Company SSO through OpenID Connect (authorization code with
  PKCE, `state` and `nonce`, full ID token checks; accounts matched by issuer and subject, never by email alone).
  Passwords are off unless an admin turns them on, and then need a passkey as a second step. Roles and membership
  are re-read from the identity provider at every SSO sign-in, not when a token is renewed; SSO sessions end after
  12 hours without use and last at most 7 days, after which the provider is asked again. See
  [Company sign-in](https://mutex.solutions/docs/cadenza/self-host/company-sign-in/).
- **Sessions:** HttpOnly, Secure, SameSite cookies with CSRF protection and a new session after sign-in; phones get
  a short access token and a refresh token that rotates on every use (reuse signs that device out everywhere).
  Everyone can see and end their signed-in devices; a new device is notified. If you sign in to an app through a
  browser, signing out of that browser or removing it signs the app out too. If you use the app to sign out
  everywhere else, the app stays signed in. The app can't extend a company sign-in past its original expiry time.
- **Limits:** sign-in attempts are rate limited per account and per address, and replies never reveal whether an
  account exists. Quotas per account hold for what people make and for what agents make, and uploads that are never
  finished have a limit of their own. At most 200 live streams and waits are open at once, and one agent session makes
  at most 600 writes a minute. In the apps, an account makes at most 2,400 small changes and 600 saves of drafts a
  minute. Invites are limited per account per day, and every invite email has a link to stop all invites to that
  address. Whoever has an account with that address can allow them again in Settings.
- **Sending to people needs consent.** A first share from someone new arrives as a request with no content; the
  recipient accepts once, always (a contact), declines, or blocks and reports. Senders never learn of a decline or a
  block. Requests never push.
- **Public pages** (`/p/`) are frozen read-only copies with a strict content policy, `noindex` by default,
  and **Report this page**. Their owner can end them, switch them off or reset their links; anyone with the link
  can read them until then. See [Sharing](https://mutex.solutions/docs/cadenza/use/share-an-artifact/).
- **Email verification**: an email address identifies an account only after the person opens its verification
  link; shares, invites and email-link sign-in never route to a pending address. An email invitation to an artifact,
  copy or page opens only for the account with that address (before v0.3.9: for whoever has the link).

What the operator of a Public server should know:

- **The operator can technically read stored data.** Content is not end-to-end encrypted. Whoever runs the server,
  its database or its bucket can read what is stored there (including files kept on local disk in trial mode);
  admin roles in the app don't change that. Tell your users who operates the server.
- **Set `CADENZA_MODE=public` explicitly** for a Public deployment; a fresh database starts in Local mode without
  it. **Run it over HTTPS only**, with `CADENZA_PUBLIC_URL` set to the public `https` address. Secure cookies and
  passkeys depend on it. The server's own port speaks plain HTTP: let only the HTTPS proxy reach it, for example with
  `CADENZA_ADDR=127.0.0.1:8080` or, with Docker, `ports: ["127.0.0.1:8080:8080"]`.
- **First-run setup always needs the setup token** from the server's log, also on the server's own computer, unless
  `CADENZA_OWNER_EMAIL` names the owner.
- **Keep the number of admins small**, and use SSO only on company servers so leavers lose access when their
  company login is removed (at their next SSO sign-in or when the session expires).
- **Backups contain every account.** Sign-in secrets are in them as hashes, but some working secrets are not: the
  keys for publishing to other servers, the SSO client secret, and the server's keys for signing files, links and
  notifications. Store them as privately as the server
  ([Backups and restore](https://mutex.solutions/docs/cadenza/self-host/backups-and-restore/)). If one leaks, end all
  sessions and replace the host keys and the SSO client secret.
- Use Postgres and watch `/metrics` and the security log ([Capacity and limits](https://mutex.solutions/docs/cadenza/self-host/capacity-and-limits/)).
- A copy someone already saw can't be taken back: public copies, access later removed, a share later revoked. The
  app says so each time.

## Supply chain

Dependencies are pinned and at least 14 days old when adopted. CI scans for secrets, and for known vulnerabilities in
every lockfile, the pinned pnpm and the server and web images. A change does not merge while a high or critical one has
a fix, except for the dated exceptions in [.trivyignore.yaml](.trivyignore.yaml). `main` and the newest release branch
are scanned again every day ([how a finding is handled](CONTRIBUTING.md#vulnerability-scan)).

The release workflow signs the container images from v0.3.4 on, and `checksums.txt` (which names every archive) and the Android APK
from v0.3.5 on, with keyless [Cosign](https://docs.sigstore.dev/): the signature says which workflow of this repository made them,
and there is no key to steal.

`cadenza upgrade`, `cadenza-server upgrade` and the install scripts check that signature before they install
anything: the certificate must come from Sigstore, name the release workflow at the release's tag, and its key must
have signed `checksums.txt`. Then they check the download against that file. A release without a good signature is
not installed. Limits:

- They do not look the signature up in Sigstore's public log; Cosign does, as shown below.
- The shell scripts need `openssl` and stop without it. `CADENZA_SKIP_SIGNATURE=1` installs without the check.
- Releases before v0.3.5 have no signature. They install on their checksum alone, and only when you name one:
  `CADENZA_VERSION=v0.3.4` with an install script, or `cadenza-server upgrade --version 0.3.4`. `cadenza upgrade`
  never goes back to an older release.
- Homebrew and Docker do not check these signatures. Check an image as shown below.

To check a download or an image yourself, use [Cosign 3](https://docs.sigstore.dev/cosign/system_config/installation/).
If a check fails, don't use the file or image.

### Verify a download

Download the archive, `checksums.txt` and `checksums.txt.sigstore.json` from the release into one folder. The signature
covers `checksums.txt`, and that names every archive of the release:

```sh
tag=v0.3.5
cosign verify-blob \
  --bundle checksums.txt.sigstore.json \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --certificate-identity "https://github.com/mutex-solutions/cadenza/.github/workflows/release.yml@refs/tags/$tag" \
  checksums.txt &&
sha256sum --check --ignore-missing checksums.txt
```

On a Mac, use `shasum -a 256` instead of `sha256sum`. The APK is built after the release and has its own signature:

```sh
cosign verify-blob \
  --bundle cadenza-android-arm64.apk.sigstore.json \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --certificate-identity https://github.com/mutex-solutions/cadenza/.github/workflows/android-release.yml@refs/heads/main \
  cadenza-android-arm64.apk
```

### Verify a container image

This needs Docker with Buildx too. Set `tag` to the exact release you want. For the standalone web app, use
`ghcr.io/mutex-solutions/cadenza-web` instead.

```sh
tag=v0.3.4
image=ghcr.io/mutex-solutions/cadenza
digest=$(docker buildx imagetools inspect "$image:$tag" --format '{{.Manifest.Digest}}') &&
cosign verify \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --certificate-identity "https://github.com/mutex-solutions/cadenza/.github/workflows/release.yml@refs/tags/$tag" \
  "$image@$digest" &&
printf 'Verified: %s\n' "$image@$digest"
```

Use the `image@sha256:…` reference printed after `Verified:` in `docker run` or as your Compose `image:`, so a later
tag change can't replace what you checked.

## Reporting a vulnerability

Report vulnerabilities privately through
[GitHub security advisories](https://github.com/mutex-solutions/cadenza/security/advisories/new).
Do not open a public issue. If you cannot use GitHub advisories, email **security@mutex.solutions** with the same
information. Include a description, steps to reproduce, and the impact.

We aim to acknowledge reports within 3 business days, give an initial assessment within 10 business days, and
coordinate disclosure after a fix is available. Please give us a reasonable time to fix the issue before
publishing details.
