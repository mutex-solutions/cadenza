# Cadenza

**Your coding agents show you their work and ask you questions. You answer from your phone or laptop.**

[![CI](https://github.com/mutex-solutions/cadenza/actions/workflows/ci.yml/badge.svg)](https://github.com/mutex-solutions/cadenza/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/mutex-solutions/cadenza)](https://github.com/mutex-solutions/cadenza/releases/latest)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)

## What is it?

Coding agents (Claude Code, Codex, Gemini, Cursor…) do real work, but you only see it as a long transcript, and
when they need a decision they wait or guess.

With Cadenza, an agent sends you a **screenshot, a test report, a chart or a plan** instead, and asks short
questions with buttons. Your phone buzzes, you look, you tap an answer, and the agent carries on. You never have to
open a terminal.

It is **self-hosted and open source**: one small server you run, and your files stay on your machines and your
storage. The repository also includes the deployment tooling for a hosted Public-mode service at
[cadenza.mutex.solutions](https://cadenza.mutex.solutions) (run by Mutex Solutions with the same open-source
code; not launched yet).

## How it works

```
 your machines                         your server                      you
 ─────────────                         ───────────                      ───
 agent ─► cadenza post / ask ───────►  library · notifications  ───────►  web or phone app
                                                    ◄─────────────────  tap an answer
 agent ◄─ cadenza wait ◄────────────── the answer
```

There are three pieces:

1. **The server** keeps your library and sends notifications. One Docker container (or one binary), with SQLite
   or Postgres.
2. **The `cadenza` command** goes on each machine where agents run. Agents call it like any other tool.
3. **The app** is where you read and answer. It is built into the server (open it in any browser), and there are
   Android and iOS apps from the same code.

## Get started

You need Docker for the server. This takes about five minutes.

The quick start runs in **Local mode** (one person, reachable only from this computer and your private network).
**Public mode** adds accounts, passkeys, company sign-in, invites, roles and public links; pick it with
`CADENZA_MODE=public` or in the app under **Settings → Server mode**. See the
[Public mode walkthrough](docs/self-hosting.md#public-mode-walkthrough).

> [!NOTE]
> The container image is built for **linux/amd64 only**. On arm64 machines, use the `cadenza-server` binary from
> the releases or build from source. For a real deployment see [self-hosting](docs/self-hosting.md).

### 1. Start the server

```sh
docker run -d --name cadenza -p 8080:8080 -v cadenza:/data ghcr.io/mutex-solutions/cadenza
```

Read the first-run setup token from the server log:

```sh
docker logs cadenza 2>&1 | grep -o 'cz_setup_[A-Za-z0-9_-]*'
```

Open **http://localhost:8080**, choose a password, and paste the setup token when asked. (Docker forwards your
browser's connection from the container network, so the server asks for the token; opening Cadenza on the server's
own computer does not need it.) You'll see an empty inbox.

> [!TIP]
> **Want to answer from your phone?** The phone must be able to reach the server, so use your computer's
> network address instead of `localhost`, and tell the server about it:
>
> ```sh
> docker run -d --name cadenza -p 8080:8080 -v cadenza:/data \
>   -e CADENZA_PUBLIC_URL=http://192.168.1.20:8080 ghcr.io/mutex-solutions/cadenza
> ```
>
> Replace `192.168.1.20` with your computer's address (`ip addr` on Linux, `ipconfig getifaddr en0` on a Mac). With
> [Tailscale](https://tailscale.com), use the machine's Tailscale address and it works from anywhere. A new phone or
> browser then asks to connect; approve it in the app under **Settings → Your devices** (or with
> `cadenza-server device list` and `cadenza-server device approve <code>` on the server).

### 2. Connect a machine

On each machine where your agents run:

```sh
curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install.sh | sh
cadenza login http://localhost:8080
```

`cadenza login` prints a code and opens the app. Check the code and press **Approve** (or open
**Settings → Machines → Pair a machine** and enter the code and a name). The terminal says `paired`.

Then teach your agents to use it:

```sh
cadenza setup
```

This installs the guide your agents load when it is relevant: a skill for Claude Code, Codex and Gemini CLI, and
a plain guide for others. The guide itself is [docs/cadenza.md](docs/cadenza.md). For per-agent setup, options and
troubleshooting see [Setting up your agents](docs/agents/README.md).

(On Windows, download `cadenza_windows_amd64.zip` from the [latest release](https://github.com/mutex-solutions/cadenza/releases/latest) instead of
using the install script.)

### 3. Try it

Ask your agent to do something and to check with you, for example *"Fix the failing tests and show me the result
with Cadenza"*. Or try it by hand:

```sh
cadenza ask --session try "Deploy to staging now?" --choice yes --choice later --waiting
```

The question appears in your inbox. Tap **yes**, then **Send answer**, and get the answer back:

```sh
cadenza wait --session try q_…     # use the question id the ask command printed
# {"status":"answered","answer":{"choice":"yes", …}}
```

(`--session` is only needed by hand. Agents have their own session id, so each agent's questions stay together.)

### 4. Get the phone app (optional)

**Android:** open the latest release on your phone and download **`cadenza-android-arm64.apk`**:
[github.com/mutex-solutions/cadenza/releases/latest](https://github.com/mutex-solutions/cadenza/releases/latest).
Android asks you to allow installing apps from your browser. Open the app, enter the server address from step 1
and your password (in Local mode, approve the new phone under **Settings → Your devices**). **The ready-made APK
is built without a Firebase client configuration, so it cannot receive push notifications**; it shows new
questions while it's open. To get notifications, build your own app with your own Firebase project (and Expo
credentials if you use them): [web/apps/mobile/README.md](web/apps/mobile/README.md). The Cadenza push relay
(`https://push.mutex.solutions`, run by Mutex Solutions) is for official app builds configured with the app's
push credentials; it carries only kind, id and badge count, never titles or text, and the phone fetches details
from your server. Set `CADENZA_PUSH_RELAY=off` to turn the relay off.

**iOS:** the same codebase builds an iOS app; CI builds it for the simulator on every change. TestFlight and the
App Store need your own Apple developer account; build it from source as described in
[web/apps/mobile/README.md](web/apps/mobile/README.md#ios). Notifications in a configured build use the same
relay by default.

**No app install:** serve Cadenza over HTTPS (see [Running it for real](#running-it-for-real), or `tailscale serve`),
open it in your phone's browser and choose **Add to Home Screen**. The web app then sends notifications by itself,
on Android and on iPhone (iOS 16.4+). Browsers only allow this over HTTPS.

## What agents can show you

- **15 templates**: UI change (before/after), bug fix, test report, performance comparison, plan, options to choose
  from, incident, release notes and more. Agents can also make their own.
- **Files**: images, short videos, PDFs, charts, diagrams and single-file web pages.
- **Questions** with choices or free text. Asking never blocks the agent: it keeps working and picks up the answer
  later.
- **Your own work**: upload files or write a Markdown canvas, then share it with an agent when you want to.

And how you can answer: pick a choice, write a note, add a photo, pin a comment to a spot in a screenshot, sketch,
or approve / request changes.

Agents that prefer MCP can use `cadenza mcp`, and cloud agents can use MCP on the server.
The full guide agents read is [docs/cadenza.md](docs/cadenza.md).

## Running it for real

The quick start keeps everything in one Docker volume, which is fine for trying it out and for one person.
For long-term use (HTTPS, Postgres, S3 storage, backups, notifications) follow
**[docs/self-hosting.md](docs/self-hosting.md)**. For teams, the
[Public mode walkthrough](docs/self-hosting.md#public-mode-walkthrough) covers SMTP, company SSO, invites and
quotas. Deployment tooling for the planned hosted service (not launched yet) is in
[docs/hosted/runbook.md](docs/hosted/runbook.md) and [deploy/hosted](deploy/hosted/README.md).

Run one server per database: a second server on the same database refuses to start, so stop the old one before
starting a new version.

To update: `docker pull ghcr.io/mutex-solutions/cadenza`, then remove and start the container again (your data
stays in the `cadenza` volume). Update the command on each machine with `cadenza upgrade` (or by running the install script again).

## Documentation

Start at the [documentation index](docs/README.md). Handy entries:

- [Setting up your agents](docs/agents/README.md): Claude Code, Codex, Gemini CLI and others
- [Short examples](docs/examples.md) and [FAQ / troubleshooting](docs/faq.md)
- [Moving agents to v0.2](docs/migrating-to-v0.2.md) and the [v0.2 release notes](docs/release-notes/v0.2.md)
- [Self-hosting](docs/self-hosting.md), [backups](docs/backups.md) and [limits](docs/limits.md)
- [Who can read what](docs/permissions.md), [the library](docs/library.md), [share hosts](docs/share-hosts.md),
  [company sign-in with Keycloak](docs/sso-keycloak.md)
- [Security](SECURITY.md), [support](SUPPORT.md) and [roadmap](ROADMAP.md)

## Status

The latest release tag is **v0.1.7**. The v0.2 line (version v0.2.4) is an **unreleased pre-release** in
development on `main`; see the [v0.2 release notes](docs/release-notes/v0.2.md). It works end to end with real
agents, but expect rough edges. The Android app has been tested on the Android emulator only, and the release APK
cannot receive push notifications until built with a Firebase client configuration; the iOS app is built for the
simulator in CI and has not been tested on a physical device. The hosted service at cadenza.mutex.solutions is not
launched. [Issues](https://github.com/mutex-solutions/cadenza/issues) and pull requests are welcome.

## Contributing

Build from source with Go 1.26+ and Node 24 with pnpm 10:

```sh
make web build    # bin/cadenza and bin/cadenza-server, with the web app
make check        # lint and Go tests; web tests: cd web && pnpm -r test
```

See [CONTRIBUTING.md](CONTRIBUTING.md) for how the code is organised and how it is tested.

## License

[Apache License 2.0](LICENSE).
