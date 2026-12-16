# Share hosts: public links for a private server

> **Lands with v0.2.x** (planned for v0.2.2, share hosts and people). Written from the v0.2 plan; share hosts are not
> on `main` yet. Check commands and screen names against the released server.

Your own Cadenza server can stay private at home or on your network. To give someone a link that works anywhere,
you send a **frozen copy** of one artifact to a **share host**: any Cadenza server in Public mode. That can be your
own public server, your company's, or cadenza.mutex.solutions once it opens.

## How it works

- **A copy, not a window.** Publishing sends one artifact (the version you see, with its files) to the host, which
  returns a public link `https://<host>/p/<slug>`. Nothing else leaves your server, and the host never reads your
  server. **Keep in sync** only applies to the latest version: an older version is sent frozen, and turning sync on
  updates a copy that is behind to the latest version first.
- **Separate, never deleted for you.** Your server keeps the original and a reference to the copy (host, link, when,
  which version). Deleting, unpublishing or changing access at home does not delete the copy, and the host never
  changes anything at home. Removing a copy is its own action: **Remove copy from <host>**. When you delete an
  original, the dialog offers to remove its copies too (off by default).
- **Updates are manual by default.** The share sheet says "Copy is 2 versions behind"; press **Update copy**. Turn on
  **Keep in sync** for one artifact, or as the default in Settings, and your server pushes each new version itself.
- **Read-only.** No comments or answers travel back from the host.
- **Public pages** have a strict content policy, are not indexed by search engines by default, can expire, and carry
  **Report this page**.
- **A copy can't be taken back from people who already saw it.** The app says so each time.

## Add a host

**Settings → Sources → Add a share host**: enter the host's address and sign in to it. Your server keeps that sign-in
(a token that can manage only its own copies on the host) so Update copy and Keep in sync work while the app is
closed. cadenza.mutex.solutions is built in.

Each host has **Agents may publish here** (on by default). It covers public copies of agents' own work only.

## Publish

In the app: **⋯ → Share → Public link on <host>**.

Agents:

```sh
cadenza hosts                                   # the hosts, and whether agents may publish there
cadenza share t_123 --to cadenza.example.com    # prints the public link
cadenza share t_123 --to cadenza.example.com --sync
```

**Reading never grants publishing.** An agent may publish only what it made. Publishing anything else (yours, or
another agent's that it can read) becomes a publish request you approve in the app, like an access request. You are
notified when an agent publishes.

## Run your own share host

A share host is a Cadenza server in Public mode reachable from the internet:

1. Set it up as in [self-hosting](self-hosting.md), with HTTPS, Postgres (recommended for a public server, see
   [limits](limits.md)) and S3 storage.
2. Switch it to Public mode (Settings → Server mode, or `CADENZA_MODE=public`) and create the first account.
3. Set quotas, and decide who may sign up (invites, or [company SSO](sso-keycloak.md)).
4. Keep the server patched and backed up ([backups](backups.md)), and read the operator section of
   [SECURITY.md](../SECURITY.md#servers-with-many-accounts): a public server receives content from people you
   don't control.

A Local-mode server refuses public addresses, so it cannot be a share host.
