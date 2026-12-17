# Share hosts: public links for a private server

Your own Cadenza server can stay private at home or on your network. To give someone a link that works anywhere,
you send a **frozen copy** of one artifact to a **share host**: any Cadenza server in Public mode. That can be your
own public server, your company's, or the planned hosted deployment at cadenza.mutex.solutions (not launched yet).

## How it works

- **A copy, not a window.** Publishing sends one artifact (the version you see, with its files) to the host, which
  returns a public link `https://<host>/p/<slug>`. Nothing else leaves your server, and the host never reads your
  server. **Keep in sync** only applies to the latest version: an older version is sent frozen, and turning sync on
  updates a copy that is behind to the latest version first.
- **Separate, never deleted for you.** Your server keeps the original and a reference to the copy (host, link, when,
  which version). Deleting, unpublishing or changing access at home does not delete the copy, and the host never
  changes anything at home. Removing a copy is its own action: open **⋯ → Share** and press **Remove copy from
  <host>** (or **Remove** on a copy sent to a person). The delete dialog only deletes the original for you and
  agents; it does not offer to remove remote copies, and copies already seen or downloaded stay on people's
  machines. If you want a public link gone, remove the copy before deleting the original.
- **Updates are manual by default.** The share dialog says when a copy is behind; press **Update** on the copy.
  Turn on **Keep in sync** for one artifact, or **Keep new public copies in sync** in **Settings → Sources**, and
  your server pushes each new version itself.
- **Read-only.** No comments or answers travel back from the host.
- **Public pages** have a strict content policy, are not indexed by search engines by default, can expire, and carry
  **Report this page**.
- **A copy can't be taken back from people who already saw it.** The app says so each time.
- The host operator can read what is stored on the host (see [SECURITY.md](../SECURITY.md)); copies are not
  end-to-end encrypted.

## Add a host

1. On the share host, sign in and open **Settings → Sources → Host keys** and press **+ Make a host key**. Copy the
   key (`cz_hk_…`); it is shown once. A host key only lets another server publish copies to your account on that
   host, and **Stop** turns it off (copies it made stay).
2. On your private server, open **Settings → Sources → Add a share host**, paste the host's address (for example
   `https://cadenza.example.com`), the host key and an optional name, and press **Add a share host**.

Each host has **This server publishes copies here** and **Agents may publish here** (on by default). The second
covers public copies of agents' own work only.

The phone app lists cadenza.mutex.solutions as a built-in **source** to sign in to. When the hosted service is
available, make a host key in your account there and add it under **Settings → Sources** as above to publish
copies to it.

## Publish

In the app: open an artifact, **⋯ → Share**, choose the share host under **Public link** and press **Publish a
copy** (tick **Keep in sync** if you want new versions pushed automatically).

Agents:

```sh
cadenza hosts                                   # the hosts, and whether agents may publish there
cadenza share t_123 --to cadenza.example.com    # prints the public link
cadenza share t_123 --to cadenza.example.com --sync
```

**Reading never grants publishing.** An agent may publish only what it made. Publishing anything else (yours, or
another agent's that it can read) becomes a publish request you approve in the app, like an access request. You are
notified when an agent publishes.

Sending to a person: **⋯ → Share → Send to a person** (or `cadenza share t_123 --to-person <email|@handle>`) sends
a frozen copy at `https://<host>/s/<slug>`. Sending always needs your OK when an agent asks; a first send to
someone new arrives as a request with no content, and they accept, set always-accept, decline or block. An email
address without an account gets an invite link (`/invites/<token>`, 14 days); the recipient signs in to that server
(or creates an account through company SSO), then opens the link again to collect the copy. Each account may send
60 copies to people an hour and 20 share invites a day; `CADENZA_INVITE_DOMAINS`, when set, limits share invites
to those email domains. Every invite email has a stop-all-invites link.

## Run your own share host

A share host is a Cadenza server in Public mode reachable from the internet:

1. Set it up as in [self-hosting](self-hosting.md), with HTTPS, Postgres (recommended for a public server, see
   [limits](limits.md)) and S3 storage.
2. Switch it to Public mode (`CADENZA_MODE=public`, or **Settings → Server mode**) and create the first account.
3. Set quotas and sign-in methods, and decide how people get accounts: company SSO today (see
   [Public mode walkthrough](self-hosting.md#public-mode-walkthrough) and [company SSO](sso-keycloak.md)).
4. Keep the server patched and backed up ([backups](backups.md)), and read the operator section of
   [SECURITY.md](../SECURITY.md#servers-with-many-accounts): a public server receives content from people you
   don't control.

A Local-mode server refuses public addresses, so it cannot be a share host.
