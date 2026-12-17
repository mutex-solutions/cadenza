# Cadenza

**Open artifacts for every agent.** Open-source and self-hosted: one inbox where your agents publish and you review,
from any device.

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

There are two paths:

- **Published release (v0.1.7)** — what the Docker image `:latest` and the install script currently give you.
  Start here for a working install.
- **v0.2 from source (unreleased pre-release)** — what is on `main` today; build it yourself until v0.2.4 is
  tagged.

### Published release (v0.1.7)

You need Docker for the server. This takes about five minutes.

#### 1. Start the server

```sh
docker run -d --name cadenza -p 8080:8080 -v cadenza:/data ghcr.io/mutex-solutions/cadenza
```

Open **http://localhost:8080** and choose a password. You'll see an empty inbox. (v0.1.7 has no setup token;
the v0.2 pre-release adds one, see below.)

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
> [Tailscale](https://tailscale.com), use the machine's Tailscale address and it works from anywhere.

#### 2. Connect a machine

On each machine where your agents run:

```sh
curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install.sh | sh
cadenza login http://localhost:8080
```

The install script selects the latest published release (currently v0.1.7). `cadenza login` shows a code like
`KQ7-4XM`. In the app, go to **Machines**, type the code and a name, and press **Approve**. The terminal says
`paired`.

Then teach your agents to use it:

```sh
cadenza setup
```

In v0.1.7 this adds a short guide to Claude Code, Codex and Gemini so they know when to show you work and ask
questions. (v0.2 installs the guide as a skill instead.)

(On Windows, download `cadenza_windows_amd64.zip` from the [latest release](https://github.com/mutex-solutions/cadenza/releases/latest) instead of
using the install script.)

#### 3. Try it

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

#### 4. Get the Android app (optional)

Open the [latest release](https://github.com/mutex-solutions/cadenza/releases/latest) on your phone and download
**`cadenza-android-arm64.apk`**. Android asks you to allow installing apps from your browser. Open the app, enter
the server address from step 1 and your password. The ready-made APK is built without a Firebase client
configuration, so it cannot receive push notifications; it shows new questions while it's open. To get
notifications, build your own app with your own Firebase project (see the v0.1.7 tag's Android README at
<https://github.com/mutex-solutions/cadenza/blob/v0.1.7/web/apps/android/README.md>), or use the web app over
HTTPS described below.

**No app install:** serve Cadenza over HTTPS (see [Running it for real](#running-it-for-real), or `tailscale serve`),
open it in your phone's browser and choose **Add to Home Screen**. The web app then sends notifications by itself,
on Android and on iPhone (iOS 16.4+). Browsers only allow this over HTTPS.

### Try v0.2 from source (unreleased pre-release)

The Docker image `:latest` and `install.sh` still select v0.1.7. Until v0.2.4 is tagged, build v0.2 from `main`
(Go 1.26+, Node 24, pnpm 10):

```sh
make web build          # bin/cadenza-server and bin/cadenza, with the web app embedded
./bin/cadenza-server    # trial mode; the setup token is printed in its log while no owner exists
```

Or build the container locally:

```sh
docker build -t cadenza:v0.2-dev .
docker run -d --name cadenza -p 8080:8080 -v cadenza:/data cadenza:v0.2-dev
docker logs cadenza 2>&1 | grep -o 'cz_setup_[A-Za-z0-9_-]*'
```

Open **http://localhost:8080**, choose a password and paste the setup token when asked. (Opening Cadenza on the
server's own computer does not need the token; from another computer, including a browser reaching a Docker
container, it does.) The container image is built for **linux/amd64 only**; on arm64 use the built binary or
`make web build`.

A fresh v0.2 database on a **private address** starts in **Local mode** (one person, reachable only on your
computer and private network); a new browser or phone asks to connect and is approved under **Settings → Your
devices**. A public URL or listen address starts Public. In Local mode the server announces itself so the apps can
find it, and **Pair a machine** lists machines waiting on the network; nothing secret or public is announced,
Public mode leaves discovery off by default, and `CADENZA_DISCOVERY=off` turns it off
([LAN discovery](docs/lan-discovery.md)). Discovery does not cross Docker's default bridge (`-p 8080:8080`); on
Linux run the container with `--network host` for the apps to find it. **Public mode** adds accounts, passkeys,
company sign-in, invites, roles and public links: set `CADENZA_MODE=public` explicitly to lock it, with HTTPS and
Postgres ([Public mode walkthrough](docs/self-hosting.md#public-mode-walkthrough)). The iOS app is part
of this line: CI builds it for the simulator, and the repository includes TestFlight tooling; it has not been
tested on a physical device.

On each machine where agents run, use the `cadenza` you built (build it there too until v0.2.4 is tagged):

```sh
export PATH="$PWD/bin:$PATH"             # or run ./bin/cadenza
cadenza login http://localhost:8080      # opens the app; check the code and press Approve (or Settings → Machines → Pair a machine)
cadenza setup                            # v0.2 installs the guide as a skill for Claude Code, Codex and Gemini CLI
```

In Claude Code you can also install the same skill as a plugin straight from this repository, without
`cadenza setup`:

```text
/plugin install cadenza --marketplace mutex-solutions/cadenza
```

or in two steps: `/plugin marketplace add mutex-solutions/cadenza`, then `/plugin install cadenza@mutex-solutions`.
The plugin carries only the skill; the `cadenza` CLI is installed as above first.

The guide itself is [docs/cadenza.md](docs/cadenza.md); per-agent setup and options are in
[Setting up your agents](docs/agents/README.md) (v0.2; for v0.1.7 see that release's README). Try it with the
examples in [Short examples](docs/examples.md), and see the [v0.2 release notes](docs/release-notes/v0.2.md).

## What agents can show you

- **15 templates**: UI change (before/after), bug fix, test report, performance comparison, plan, options to choose
  from, incident, release notes and more. Agents can also make their own.
- **Files**: images, short videos, PDFs, charts, diagrams and single-file web pages.
- **Questions** with choices or free text. Asking never blocks the agent: it keeps working and picks up the answer
  later.
- **Your own work** (v0.2): upload files or write a Markdown canvas, then share it with an agent when you want to.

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

To update a published release: `docker pull ghcr.io/mutex-solutions/cadenza`, then remove and start the container
again (your data stays in the `cadenza` volume). Update the command on each machine by running the install script
again (v0.1.7 has no `cadenza upgrade`; v0.2 adds it with `cadenza upgrade --version`).

## Documentation

Start at the [documentation index](docs/README.md). Handy entries:

- [Setting up your agents](docs/agents/README.md): Claude Code, Codex, Gemini CLI and others (v0.2)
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
make check        # lint and Go tests; web tests: cd client && pnpm -r test
```

See [CONTRIBUTING.md](CONTRIBUTING.md) for how the code is organised and how it is tested.

## License

[Apache License 2.0](LICENSE).
