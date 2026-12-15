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
storage.

## How it works

```
 your machines                         your server                      you
 ─────────────                         ───────────                      ───
 agent ─► cadenza post / ask ───────►  inbox · notifications  ───────►  web app or Android app
                                                    ◄─────────────────  tap an answer
 agent ◄─ cadenza wait ◄────────────── the answer
```

There are three pieces:

1. **The server** keeps the inbox and sends notifications. One Docker container.
2. **The `cadenza` command** goes on each machine where agents run. Agents call it like any other tool.
3. **The app** is where you read and answer. It is built into the server (open it in any browser), and there is an
   Android app too.

## Get started

You need Docker for the server. This takes about five minutes.

### 1. Start the server

```sh
docker run -d --name cadenza -p 8080:8080 -v cadenza:/data ghcr.io/mutex-solutions/cadenza
```

Open **http://localhost:8080** and choose a password. You'll see an empty inbox.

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

### 2. Connect a machine

On each machine where your agents run:

```sh
curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install.sh | sh
cadenza login http://localhost:8080
```

`cadenza login` shows a code like `KQ7-4XM`. In the app, go to **Machines**, type the code and a name, and press
**Approve**. The terminal says `paired`.

Then teach your agents to use it:

```sh
cadenza setup
```

This teaches your agents when to show you work and ask questions, as a skill they load only when it is relevant:

| Agent | Where the guide goes |
|---|---|
| Claude Code | `~/.claude/skills/cadenza/SKILL.md` |
| Codex and Gemini CLI | `~/.agents/skills/cadenza/SKILL.md` (both read skills there) |
| Others | the plain guide, `~/.config/cadenza/cadenza.md`, to add to their instructions |

- `--agent claude-code|codex|gemini` picks one agent; `--project` installs into the current project instead
  (`.claude/skills/`, `.agents/skills/`).
- Older versions of setup put the guide in a marked block in `CLAUDE.md`, `AGENTS.md` or `GEMINI.md`. Setup removes
  that block, so the guide is not loaded twice, and leaves the rest of the file as it was. Symlinked files stay
  symlinks; the file they point to is updated.
- Each copy carries the CLI version. On the first run after an upgrade, `cadenza` refreshes the copies that still exist
  and says so in one line. It never recreates a copy you deleted, and refreshes a project's copies only when it runs
  inside that project. Copies an older version installed in a project are not found: run `cadenza setup --project`
  there again.
- `cadenza setup --check` lists stale or missing copies, with the command that fixes each, and exits 1 if there are
  any. `cadenza setup --remove [--agent NAME] [--project]` uninstalls.

The guide itself is [docs/cadenza.md](docs/cadenza.md).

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

### 4. Get the Android app (optional)

Open the latest release on your phone and download **`cadenza-android-arm64.apk`**:
[github.com/mutex-solutions/cadenza/releases/latest](https://github.com/mutex-solutions/cadenza/releases/latest).
Android asks you to allow installing apps from your browser. Open the app, enter the server address from step 1
and your password.

The ready-made APK can't send notifications, because Android notifications need a Firebase project of your own
([how to build your own](web/apps/android/README.md)). Without that, the app shows new questions while it's open.

Notifications without building anything: serve Cadenza over HTTPS (see [Running it for real](#running-it-for-real),
or `tailscale serve`), open it in your phone's browser and choose **Add to Home Screen**. The web app then sends
notifications by itself, on Android and on iPhone (iOS 16.4+). Browsers only allow this over HTTPS.

## What agents can show you

- **15 templates**: UI change (before/after), bug fix, test report, performance comparison, plan, options to choose
  from, incident, release notes and more. Agents can also make their own.
- **Files**: images, short videos, PDFs, charts, diagrams and single-file web pages.
- **Questions** with choices or free text. Asking never blocks the agent: it keeps working and picks up the answer
  later.

And how you can answer: pick a choice, write a note, add a photo, pin a comment to a spot in a screenshot, sketch,
or approve / request changes.

Agents that prefer MCP can use `cadenza mcp`, and cloud agents can use MCP on the server.
The full guide agents read is [docs/cadenza.md](docs/cadenza.md).

## Running it for real

The quick start keeps everything in one Docker volume, which is fine for trying it out and for one person.
For long-term use (HTTPS, Postgres, S3 storage, backups, notifications) follow
**[docs/self-hosting.md](docs/self-hosting.md)**.
Run one server per database: a second server on the same database refuses to start, so stop the old one before
starting a new version.

To update: `docker pull ghcr.io/mutex-solutions/cadenza`, then remove and start the container again (your data
stays in the `cadenza` volume). Update the command on each machine with `cadenza upgrade` (or by running the install script again).

## Documentation

- [Setting up your agents](docs/agents/README.md): Claude Code, Codex, Gemini CLI and others
- [Moving agents to v0.2](docs/migrating-to-v0.2.md) and the [v0.2 release notes](docs/release-notes/v0.2.md)
- [Self-hosting](docs/self-hosting.md), [backups](docs/backups.md) and [limits](docs/limits.md)
- [Who can read what](docs/permissions.md), [share hosts](docs/share-hosts.md),
  [company sign-in with Keycloak](docs/sso-keycloak.md)
- [Security](SECURITY.md)

## Status

Early release (v0.1). It works end to end with real agents, but expect rough edges. The Android app has been
tested on the Android emulator only. [Issues](https://github.com/mutex-solutions/cadenza/issues) and pull
requests are welcome.

## Contributing

Build from source with Go 1.26+ and Node 24 with pnpm 10:

```sh
make web build    # bin/cadenza and bin/cadenza-server, with the web app
make test         # Go tests; web tests: cd web && pnpm -r test
```

See [CONTRIBUTING.md](CONTRIBUTING.md) for how the code is organised and how it is tested.

## License

[Apache License 2.0](LICENSE).
