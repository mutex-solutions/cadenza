# Cadenza

**Open artifacts for every agent.** Open-source and self-hosted: one inbox where your agents publish and you review,
from any device.

[![CI](https://github.com/mutex-solutions/cadenza/actions/workflows/ci.yml/badge.svg)](https://github.com/mutex-solutions/cadenza/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/mutex-solutions/cadenza)](https://github.com/mutex-solutions/cadenza/releases/latest)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)

Coding agents such as Claude Code, Codex and Gemini CLI do real work, but you see it as a long transcript, and when
they need a decision they wait or guess. With Cadenza an agent sends you a screenshot, a test report, a chart or a
plan, and asks short questions with buttons. Your phone buzzes, you tap an answer, and the agent carries on.

It is self-hosted and open source: one small server you run, a `cadenza` command on each machine where agents work,
and a web app and phone app where you read and answer. Your artifacts, files and answers are stored on your server
and in your storage. Notifications pass through push services: the phone apps' through a relay that gets only a
kind, an id and a count, browsers' through the browser vendor's service. See [PRIVACY.md](PRIVACY.md#what-the-apps-handle).

![The web app's library: your uploads and canvases, then each computer's agent sessions and what they made](.github/assets/library.webp#gh-light-mode-only)
![The web app's library: your uploads and canvases, then each computer's agent sessions and what they made](.github/assets/library-dark.webp#gh-dark-mode-only)

## Get started from source

v0.2.4 isn't published yet (the latest release is v0.1.7), so build it. You need Docker, and Go 1.26 for the CLI.
`192.168.1.20` stands for your computer's address on your network (`ip addr` on Linux, `ipconfig getifaddr en0` on a
Mac): put yours in its place, because your phone can't reach `localhost`.

```sh
git clone https://github.com/mutex-solutions/cadenza && cd cadenza
docker build -t cadenza:dev .
docker run -d --name cadenza -p 8080:8080 -v cadenza:/data \
  -e CADENZA_PUBLIC_URL=http://192.168.1.20:8080 cadenza:dev
docker logs cadenza 2>&1 | grep -o 'cz_setup_[A-Za-z0-9_-]*'
```

Open `http://192.168.1.20:8080`, choose a password and paste the setup token the last command printed. Then install
the CLI (`make install` puts it in `~/.local/bin`) and pair this machine:

```sh
make install
cadenza login http://192.168.1.20:8080
cadenza setup
```

`cadenza login` opens the app: check the code and press **Approve**. `cadenza setup` teaches Claude Code, Codex and
Gemini CLI to use Cadenza; in Claude Code you can instead run `/plugin install cadenza --marketplace mutex-solutions/cadenza`.
Once v0.2.4 is released, use the image `ghcr.io/mutex-solutions/cadenza:v0.2.4` and
`curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install.sh | CADENZA_VERSION=v0.2.4 sh`.

## Install from a release

```sh
# The server: SQLite and files on disk, run as a user service (systemd or launchd).
# Drop --yes to choose Postgres and S3 storage; --uninstall removes it.
curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install-server.sh | sh -s -- --yes

# The CLI, on each machine where agents work
curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install.sh | sh

# Or with Homebrew
brew install mutex-solutions/tap/cadenza mutex-solutions/tap/cadenza-server && brew services start cadenza-server

# Or with Docker: SQLite, Postgres, and RustFS object storage in any mix
git clone https://github.com/mutex-solutions/cadenza && cadenza/deploy/compose/up.sh postgres-rustfs
```

The server picks a free port on first start and prints its address and a QR code for your phone.
[deploy/compose/README.md](deploy/compose/README.md) explains the Docker stacks.

## Documentation

The user docs are at <https://mutex.solutions/docs/cadenza/>: the
[quickstart](https://mutex.solutions/docs/cadenza/start/quickstart/),
[self-hosting](https://mutex.solutions/docs/cadenza/self-host/deploy-for-yourself/),
[backups](https://mutex.solutions/docs/cadenza/self-host/backups-and-restore/),
[agents](https://mutex.solutions/docs/cadenza/agents/) and
[troubleshooting](https://mutex.solutions/docs/cadenza/troubleshooting/).
The reference generated from this code is in [docs/reference/](docs/reference/): the [CLI](docs/reference/cli.md),
[configuration](docs/reference/configuration.md), [HTTP API](docs/reference/api.md),
[MCP tools](docs/reference/mcp-tools.md), [errors](docs/reference/errors.md) and [templates](docs/reference/templates.md),
and the [agent guide](docs/cadenza.md).

## Status

The latest release is on the [releases page](https://github.com/mutex-solutions/cadenza/releases/latest); the
[v0.2.9 release notes](docs/release-notes/v0.2.9.md) say what changed. The iPhone app is on TestFlight; the Android
app is on the releases page (without push) and in Firebase test builds (with push). Cadenza Hosted runs at
cadenza.mutex.solutions.

## Project

- [Contributing](CONTRIBUTING.md), [architecture](ARCHITECTURE.md) and [conventions](CONVENTIONS.md)
- [Roadmap](ROADMAP.md), [security policy](SECURITY.md), [privacy](PRIVACY.md) and [support](SUPPORT.md)
- [Issues](https://github.com/mutex-solutions/cadenza/issues) and pull requests are welcome.

## License

[Apache License 2.0](LICENSE).
