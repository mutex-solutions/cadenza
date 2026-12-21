# Cadenza

**Open artifacts for every agent.** Open-source and self-hosted: one inbox where your agents publish and you review,
from any device.

[![CI](https://github.com/mutex-solutions/cadenza/actions/workflows/ci.yml/badge.svg)](https://github.com/mutex-solutions/cadenza/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/mutex-solutions/cadenza)](https://github.com/mutex-solutions/cadenza/releases/latest)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)

Agents such as Claude Code, Codex and Gemini CLI post their work (screenshots, reports, plans) and ask short
questions with buttons. You read and answer on the web or your phone, and the agent carries on. Your work stays on
your server; see [PRIVACY.md](PRIVACY.md).

![The web app's library](.github/assets/library.webp#gh-light-mode-only)
![The web app's library](.github/assets/library-dark.webp#gh-dark-mode-only)

## Install

```sh
# The server (prints its address and a QR code for your phone). It also offers to install the CLI on
# this computer, pairs it with the server with no approval step, and runs `cadenza setup` for your agents.
curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install-server.sh | sh

# Or the server with Docker: the image from ghcr.io and a Compose stack in ~/cadenza, no clone needed
curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install-docker.sh | sh

# The CLI, on each other computer where agents work
curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install.sh | sh
cadenza login <server address>
cadenza setup
```

On a new server, the installer's pairing waits until you open the server's address on that computer and choose
a password. `--no-cli` skips the CLI, and `--port 8080` chooses the port (otherwise the server picks a free one and
keeps it). To pair a CLI on the server's computer later:
`cadenza login http://localhost:<port> --console-key <data folder>/console.key` (Local mode only).

The Docker line starts SQLite with files on disk. Add `-s -- postgres`, `sqlite-rustfs` or `postgres-rustfs` after
`sh` for Postgres or RustFS object storage; [deploy/compose](deploy/compose/README.md) says when to pick which. Also
with Homebrew (`brew install mutex-solutions/tap/cadenza mutex-solutions/tap/cadenza-server`).

To update, run `cadenza upgrade` and `cadenza-server upgrade`, or run the installer again: it updates in place and
says so ("Updated cadenza-server v0.2.11 → v0.3.0"). `cadenza upgrade` in 0.2.8 to 0.2.11 can only reach 0.3.0 or
later; for an older release, run the installer again. Homebrew installs update with `brew upgrade`; Docker with
`./up.sh update` in its folder, since `.env` pins the release, or by running `install-docker.sh` again, which also
brings the release's stack files. Back up first: a new server version updates the database when it
starts ([server commands](docs/reference/server-commands.md#update-the-server)). No server to run? Use Cadenza Hosted at
<https://cadenza.mutex.solutions>. To build from source: `make install` (Go 1.26) and `docker build .`.

## Documentation

The user docs are at <https://mutex.solutions/docs/cadenza/>: the
[quickstart](https://mutex.solutions/docs/cadenza/start/quickstart/),
[self-hosting](https://mutex.solutions/docs/cadenza/self-host/deploy-for-yourself/),
[backups](https://mutex.solutions/docs/cadenza/self-host/backups-and-restore/),
[agents](https://mutex.solutions/docs/cadenza/agents/) and
[troubleshooting](https://mutex.solutions/docs/cadenza/troubleshooting/).
The reference generated from this code is in [docs/reference/](docs/reference/): the [CLI](docs/reference/cli.md),
[server commands](docs/reference/server-commands.md),
[configuration](docs/reference/configuration.md), [HTTP API](docs/reference/api.md),
[MCP tools](docs/reference/mcp-tools.md), [errors](docs/reference/errors.md) and [templates](docs/reference/templates.md),
and the [agent guide](docs/cadenza.md).

## Status

See the [latest release](https://github.com/mutex-solutions/cadenza/releases/latest) and the
[changelog](CHANGELOG.md). The iPhone app is on TestFlight; the Android app is on the releases page.

## Project

- [Contributing](CONTRIBUTING.md), [architecture](ARCHITECTURE.md) and [conventions](CONVENTIONS.md)
- [Roadmap](ROADMAP.md), [security policy](SECURITY.md), [privacy](PRIVACY.md) and [support](SUPPORT.md)
- [Issues](https://github.com/mutex-solutions/cadenza/issues) and pull requests are welcome.

## License

[Apache License 2.0](LICENSE).
