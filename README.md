# Cadenza

**Your coding agents show you their work and ask you questions. You answer from your phone or laptop.**

[![CI](https://github.com/mutex-solutions/cadenza/actions/workflows/ci.yml/badge.svg)](https://github.com/mutex-solutions/cadenza/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/mutex-solutions/cadenza)](https://github.com/mutex-solutions/cadenza/releases/latest)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)

Coding agents such as Claude Code, Codex and Gemini CLI do real work, but you see it as a long transcript, and when
they need a decision they wait or guess. With Cadenza an agent sends you a screenshot, a test report, a chart or a
plan, and asks short questions with buttons. Your phone buzzes, you tap an answer, and the agent carries on.

It is self-hosted and open source: one small server you run, a `cadenza` command on each machine where agents work,
and a web app and phone app where you read and answer. Nothing leaves your server unless you share it.

![The web app's library: your uploads and canvases, then each machine's agent sessions and what they made](.github/assets/library.webp)

## Get started

```sh
docker run -d --name cadenza -p 8080:8080 -v cadenza:/data \
  -e CADENZA_PUBLIC_URL=http://192.168.1.20:8080 ghcr.io/mutex-solutions/cadenza:v0.2.4
curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install.sh | CADENZA_VERSION=v0.2.4 sh
cadenza login http://192.168.1.20:8080
cadenza setup
```

These pin v0.2.4, which isn't tagged yet: the latest published release is v0.1.7. Until the tag exists, build both
from a clone (`docker build -t ghcr.io/mutex-solutions/cadenza:v0.2.4 .` and `make build`). The
[Quickstart](https://mutex.solutions/docs/cadenza/start/quickstart/) walks through it, from the setup token to a first question answered on
your phone. Claude Code users can also install the skill as a plugin:
`/plugin install cadenza --marketplace mutex-solutions/cadenza`.

## Documentation

The user docs are moving to <https://mutex.solutions/docs/cadenza/> (not live yet). Until then, the reference generated from this code is in
[docs/reference/](docs/reference/): the [CLI](docs/reference/cli.md), [configuration](docs/reference/configuration.md),
the [HTTP API](docs/reference/api.md), [MCP tools](docs/reference/mcp-tools.md), [errors](docs/reference/errors.md)
and [templates](docs/reference/templates.md), and the [agent guide](docs/cadenza.md).

- [What is Cadenza](https://mutex.solutions/docs/cadenza/) and [Choose your setup](https://mutex.solutions/docs/cadenza/start/choose-your-setup/): Local mode, Public mode or hosted
- [Pair a machine](https://mutex.solutions/docs/cadenza/devices/pair-a-machine/), [Connect your phone](https://mutex.solutions/docs/cadenza/devices/connect-your-phone/) and
  [How agents use Cadenza](https://mutex.solutions/docs/cadenza/agents/)
- Self-host: [for yourself](https://mutex.solutions/docs/cadenza/self-host/deploy-for-yourself/), [for a team](https://mutex.solutions/docs/cadenza/self-host/deploy-for-a-team/),
  [backups](https://mutex.solutions/docs/cadenza/self-host/backups-and-restore/), [upgrading](https://mutex.solutions/docs/cadenza/self-host/upgrading/) and
  [Troubleshooting](https://mutex.solutions/docs/cadenza/troubleshooting/)

## Status

The latest release is on the [releases page](https://github.com/mutex-solutions/cadenza/releases/latest); the
[v0.2 release notes](docs/release-notes/v0.2.md) say what changed. The Android app is tested on the emulator, the
iPhone app is built in CI but not yet released, and the hosted service at cadenza.mutex.solutions has not launched.

## Project

- [Contributing](CONTRIBUTING.md), [architecture](ARCHITECTURE.md) and [conventions](CONVENTIONS.md)
- [Roadmap](ROADMAP.md), [security policy](SECURITY.md), [privacy](PRIVACY.md) and [support](SUPPORT.md)
- [Issues](https://github.com/mutex-solutions/cadenza/issues) and pull requests are welcome.

## License

[Apache License 2.0](LICENSE).
