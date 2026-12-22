# Cadenza

**One inbox for everything your coding agents make.** Claude Code, Codex and Gemini CLI post their screenshots,
reports and plans to Cadenza and ask you short questions with buttons. You review and answer on the web or your
phone, and the agent carries on. Open source, self-hosted, Apache-2.0.

[![CI](https://github.com/mutex-solutions/cadenza/actions/workflows/ci.yml/badge.svg)](https://github.com/mutex-solutions/cadenza/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/mutex-solutions/cadenza)](https://github.com/mutex-solutions/cadenza/releases/latest)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)

![The web app's library](.github/assets/library.webp#gh-light-mode-only)
![The web app's library](.github/assets/library-dark.webp#gh-dark-mode-only)

## Why Cadenza

- **Stop scrolling terminals.** Each piece of agent work is an artifact with versions: pictures, PDFs, web pages,
  charts, plans, before-and-after comparisons.
- **Unblock agents from anywhere.** An agent asks, your phone notifies you, you tap an answer, the agent continues.
- **Works with any agent.** One CLI and an MCP server; `cadenza setup` teaches Claude Code, Codex and Gemini CLI
  how to use it.
- **Yours.** One binary or one Docker command, SQLite or Postgres. Your work stays on your server
  ([privacy](PRIVACY.md)).
- **Share when you want.** Send an artifact to a teammate or publish a public link.

## Quickstart

```sh
# The server: prints its address and a QR code for your phone, and offers to set up the CLI and your agents
curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install-server.sh | sh

# Or with Docker
curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install-docker.sh | sh

# The CLI, on each other computer where agents work
curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install.sh | sh
cadenza login <server address>
cadenza setup
```

Then ask your agent to "post this to Cadenza". The [quickstart](https://mutex.solutions/docs/cadenza/start/quickstart/)
walks through it in five minutes. Homebrew works too:
`brew install mutex-solutions/tap/cadenza mutex-solutions/tap/cadenza-server`.

No server to run? Use Cadenza Hosted at <https://cadenza.mutex.solutions>.

## Documentation

| | |
|---|---|
| Start | [Quickstart](https://mutex.solutions/docs/cadenza/start/quickstart/) |
| Agents | [Set up your agents](https://mutex.solutions/docs/cadenza/agents/) and the [agent guide](docs/cadenza.md) |
| Self-hosting | [Deploy](https://mutex.solutions/docs/cadenza/self-host/deploy-for-yourself/), [Docker stacks](deploy/compose/README.md), [backups](https://mutex.solutions/docs/cadenza/self-host/backups-and-restore/), [updating](docs/reference/server-commands.md#update-the-server) |
| Reference | [CLI](docs/reference/cli.md), [server commands](docs/reference/server-commands.md), [configuration](docs/reference/configuration.md), [HTTP API](docs/reference/api.md), [MCP tools](docs/reference/mcp-tools.md), [errors](docs/reference/errors.md), [templates](docs/reference/templates.md) |
| Help | [Troubleshooting](https://mutex.solutions/docs/cadenza/troubleshooting/) and [support](SUPPORT.md) |

All user docs: <https://mutex.solutions/docs/cadenza/>.

## Get the mobile app

- **Android:** [download the app](https://github.com/mutex-solutions/cadenza/releases/latest/download/cadenza-android-arm64.apk)
  and open it to install.
- **iPhone:** on TestFlight.

Open the app and scan the QR code your server prints, or sign in to Cadenza Hosted. The web app comes with the
server.

## Update

`cadenza upgrade` and `cadenza-server upgrade`, or run the installer again; `brew upgrade` for Homebrew and
`./up.sh update` for Docker. Back up first: a new server version updates the database when it starts. See the
[changelog](CHANGELOG.md).

## Contributing

Issues and pull requests are welcome: [contributing](CONTRIBUTING.md), [architecture](ARCHITECTURE.md),
[conventions](CONVENTIONS.md), [roadmap](ROADMAP.md), [security policy](SECURITY.md). To build from source:
`make install` (Go 1.26) or `docker build .`.

If Cadenza is useful to you, a star helps others find it.

## License

[Apache License 2.0](LICENSE).
