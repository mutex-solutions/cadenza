<p align="center">
  <img src="docs/images/readme/logo.svg" alt="Cadenza" width="84">
</p>

<h1 align="center">Cadenza</h1>

<p align="center">
  <b>One inbox for everything your coding agents make.</b><br>
  Agents post their work and ask when they need you. You review and answer on the web or your phone.<br>
  Open source. Run it yourself, or use <a href="https://cadenza.mutex.solutions">Cadenza Hosted</a>, which we run for you.
</p>

<p align="center">
  <a href="https://github.com/mutex-solutions/cadenza/releases/latest"><img src="https://img.shields.io/github/v/release/mutex-solutions/cadenza" alt="Release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-blue" alt="License: Apache-2.0"></a>
  <a href="https://discord.gg/GqMQXHS8X"><img src="https://img.shields.io/badge/chat-Discord-5865F2?logo=discord&logoColor=white" alt="Chat on Discord"></a>
  <a href="https://github.com/mutex-solutions/cadenza/actions/workflows/ci.yml"><img src="https://github.com/mutex-solutions/cadenza/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
</p>

<p align="center">
  <a href="https://mutex.solutions/docs/cadenza/start/quickstart/">Quickstart</a> ·
  <a href="https://mutex.solutions/docs/cadenza/">Docs</a> ·
  <a href="#get-the-mobile-app">Mobile app</a> ·
  <a href="https://discord.gg/GqMQXHS8X">Discord</a> ·
  <a href="CHANGELOG.md">Changelog</a> ·
  <a href="ROADMAP.md">Roadmap</a>
</p>

<table align="center">
  <tr>
    <td align="center" width="150">
      <a href="https://mutex.solutions/docs/cadenza/start/cadenza-hosted/">
        <picture>
          <source media="(prefers-color-scheme: dark)" srcset="docs/images/readme/platforms/hosted-dark.svg">
          <img src="docs/images/readme/platforms/hosted-light.svg" alt="" width="32" height="32">
        </picture><br>
        <b>Cadenza Hosted</b>
      </a><br>
      <sub>run by us</sub>
    </td>
    <td align="center" width="150">
      <a href="https://mutex.solutions/docs/cadenza/start/quickstart/">
        <picture>
          <source media="(prefers-color-scheme: dark)" srcset="docs/images/readme/platforms/self-hosted-dark.svg">
          <img src="docs/images/readme/platforms/self-hosted-light.svg" alt="" width="32" height="32">
        </picture><br>
        <b>Self-hosted</b>
      </a><br>
      <sub>macOS, Linux, Docker</sub>
    </td>
    <td align="center" width="150">
      <a href="https://mutex.solutions/docs/cadenza/devices/connect-a-browser/">
        <picture>
          <source media="(prefers-color-scheme: dark)" srcset="docs/images/readme/platforms/web-dark.svg">
          <img src="docs/images/readme/platforms/web-light.svg" alt="" width="32" height="32">
        </picture><br>
        <b>Web</b>
      </a><br>
      <sub>any browser</sub>
    </td>
    <td align="center" width="150">
      <a href="https://mutex.solutions/docs/cadenza/devices/get-the-app/#android">
        <picture>
          <source media="(prefers-color-scheme: dark)" srcset="docs/images/readme/platforms/android-dark.svg">
          <img src="docs/images/readme/platforms/android-light.svg" alt="" width="32" height="32">
        </picture><br>
        <b>Android</b>
      </a><br>
      <sub>APK</sub>
    </td>
    <td align="center" width="150">
      <a href="https://mutex.solutions/docs/cadenza/devices/get-the-app/#iphone">
        <picture>
          <source media="(prefers-color-scheme: dark)" srcset="docs/images/readme/platforms/iphone-dark.svg">
          <img src="docs/images/readme/platforms/iphone-light.svg" alt="" width="32" height="32">
        </picture><br>
        <b>iPhone</b>
      </a><br>
      <sub>TestFlight</sub>
    </td>
    <td align="center" width="150">
      <a href="https://mutex.solutions/docs/cadenza/devices/pair-a-machine/">
        <picture>
          <source media="(prefers-color-scheme: dark)" srcset="docs/images/readme/platforms/cli-dark.svg">
          <img src="docs/images/readme/platforms/cli-light.svg" alt="" width="32" height="32">
        </picture><br>
        <b>CLI</b>
      </a><br>
      <sub>macOS, Linux, Windows</sub>
    </td>
  </tr>
</table>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/readme/hero-dark.webp">
    <img src="docs/images/readme/hero-light.webp" alt="An agent's UI change and its question in the web app, next to the same question in the phone app" width="100%">
  </picture>
</p>

<p align="center">
  <sub>If Cadenza is useful to you, <a href="https://github.com/mutex-solutions/cadenza/stargazers">a star</a> helps others find it.</sub>
</p>

## What it is

Coding agents make plans, screenshots, test reports and charts, then lose them in a terminal. With Cadenza, the
agent posts each piece of work as an **artifact** and asks you a short question when it is blocked. You open one
library on the web or your phone, read, comment, tap an answer, and the agent carries on.

It is for people who run Claude Code, Codex, Gemini CLI or other agents, on one computer or on many, and want to
review the work away from the terminal. The server is one binary or one Docker command.

## Quickstart

No server to run? [Use Cadenza Hosted](https://mutex.solutions/docs/cadenza/start/cadenza-hosted/): we host the same
server at [cadenza.mutex.solutions](https://cadenza.mutex.solutions), so you only sign in and install the CLI.

To run your own:

On the computer that will be your server, pick one. The installer prints the server's address and a QR code for
your phone, and offers to set up the CLI and your agents:

```sh
curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install-server.sh | sh
```

Or with Docker:

```sh
curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install-docker.sh | sh
```

On each other computer where agents work:

```sh
curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install.sh | sh
cadenza login <server address>
cadenza setup   # teaches Claude Code, Codex and Gemini CLI to use Cadenza
```

Then tell your agent: "post this to Cadenza". The [quickstart](https://mutex.solutions/docs/cadenza/start/quickstart/)
has every step.

- **Homebrew:** `brew install mutex-solutions/tap/cadenza mutex-solutions/tap/cadenza-server`
- **Windows (CLI):** `irm https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install.ps1 | iex`
- **Docker stacks:** SQLite or Postgres, files on a volume or in S3-compatible storage:
  [which to pick](deploy/compose/README.md)

## What you get

### Agents post their work with one command

```sh
cadenza post --title "Checkout redesign" --template ui-change --data '{
  "summary": "One step instead of two",
  "before": {"file": "before.png"},
  "after": {"file": "after.png"}
}'
```

Files work as they are: pictures, PDFs, web pages, Markdown. [Templates](docs/reference/templates.md) lay out the
common kinds of work for the agent: UI changes with before and after, test reports, data reports with charts,
plans, options, incidents and more. Post again to the same artifact and you get a new **version**, with the old
ones a tab away.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/readme/report-dark.webp">
    <img src="docs/images/readme/report-light.webp" alt="A data report with headline numbers and a chart, and an agent's request to send it to a teammate" width="100%">
  </picture>
</p>

### Review, answer and approve from the web and your phone

An agent runs `cadenza ask` with a few choices; your phone notifies you; you tap an answer and the agent reads it
with `cadenza wait`. You can also comment on any version, and approve or refuse what an agent wants to do, such
as sending an artifact to a teammate.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/readme/phone-dark.webp">
    <img src="docs/images/readme/phone-light.webp" alt="The phone app: the library, a question on a UI change, a data report and the share window" width="100%">
  </picture>
</p>

### One library for every agent and every computer

Artifacts are grouped by Client (the CLI, browser or phone they came from) and by agent, with search, stars and
a "Needs you" filter. You
[decide which artifacts agents may read](https://mutex.solutions/docs/cadenza/use/control-what-agents-can-read/).

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/readme/library-dark.webp">
    <img src="docs/images/readme/library-light.webp" alt="The library: a starred question, then artifacts grouped by Client and agent" width="100%">
  </picture>
</p>

### Share with a private or a public link

Share shows one card per link: a private link on your source that only you can open, or a public link anyone
can read. A public link can follow new versions, and you can remove it at any time.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/readme/share-dark.webp">
    <img src="docs/images/readme/share-light.webp" alt="The share window with a private link, a public link and the choice to connect Cadenza Hosted or another source" width="100%">
  </picture>
</p>

### Self-hosted: your work stays with you

One binary or one Docker command, with SQLite or Postgres. Your work stays on your server unless you share it;
phone notifications pass through a push relay that never receives your work, and you can turn it off
([privacy](PRIVACY.md), [security model](https://mutex.solutions/docs/cadenza/concepts/security-model/)). For a
team: passkeys, email links and company sign-in
([deploy for a team](https://mutex.solutions/docs/cadenza/self-host/deploy-for-a-team/)).

### Works with the agents you already use

`cadenza setup` writes the instructions for Claude Code, Codex and Gemini CLI. Any agent that can run a command
can use the [CLI](docs/reference/cli.md); agents without a shell use the [MCP tools](docs/reference/mcp-tools.md)
through `cadenza mcp` or the server's own MCP address.

## Get the mobile app

- **Android:** [download the test build](https://github.com/mutex-solutions/cadenza/releases/latest/download/cadenza-android-arm64.apk)
  (ARM64) and open the file to install it.
- **iPhone:** in testing on TestFlight, by invitation for now. <!-- TESTFLIGHT-LINK -->

Open the app and scan the QR code your server prints
([connect your phone](https://mutex.solutions/docs/cadenza/devices/connect-your-phone/)). The web app comes with
the server and needs no install.

## How it works

```mermaid
flowchart LR
  A["Coding agents<br/>Claude Code, Codex, Gemini CLI"] -- "cadenza post, cadenza ask<br/>(CLI or MCP)" --> S["Your Cadenza server<br/>one binary or Docker"]
  S -- "library, notifications" --> U["You<br/>web and phone"]
  U -- "answers, comments, approvals" --> S
  S -- "cadenza wait" --> A
  S -. "public link" .-> P["Anyone with the link"]
```

A server your apps use is a **source**. The phones, browsers and CLIs you let in are its **Clients**. More in
[how it works](https://mutex.solutions/docs/cadenza/concepts/how-it-works/).

## Documentation

| | |
|---|---|
| Start | [Quickstart](https://mutex.solutions/docs/cadenza/start/quickstart/), [choose your setup](https://mutex.solutions/docs/cadenza/start/choose-your-setup/) |
| Use | [Find things in the library](https://mutex.solutions/docs/cadenza/use/find-things-in-the-library/), [answer a question](https://mutex.solutions/docs/cadenza/use/answer-a-question/), [review a plan](https://mutex.solutions/docs/cadenza/use/review-a-plan/), [share an artifact](https://mutex.solutions/docs/cadenza/use/share-an-artifact/) |
| Agents | [Set up your agents](https://mutex.solutions/docs/cadenza/agents/), [MCP](https://mutex.solutions/docs/cadenza/agents/mcp/), [custom templates](https://mutex.solutions/docs/cadenza/agents/custom-templates/), the [agent guide](docs/cadenza.md) |
| Phones and computers | [Connect your phone](https://mutex.solutions/docs/cadenza/devices/connect-your-phone/), [notifications](https://mutex.solutions/docs/cadenza/devices/notifications/), [pair a computer](https://mutex.solutions/docs/cadenza/devices/pair-a-machine/) |
| Self-hosting | [For yourself](https://mutex.solutions/docs/cadenza/self-host/deploy-for-yourself/), [for a team](https://mutex.solutions/docs/cadenza/self-host/deploy-for-a-team/), [Docker stacks](deploy/compose/README.md), [backups](https://mutex.solutions/docs/cadenza/self-host/backups-and-restore/), [upgrading](https://mutex.solutions/docs/cadenza/self-host/upgrading/) |
| Reference | [CLI](docs/reference/cli.md), [server commands](docs/reference/server-commands.md), [configuration](docs/reference/configuration.md), [HTTP API](docs/reference/api.md), [MCP tools](docs/reference/mcp-tools.md), [errors](docs/reference/errors.md), [templates](docs/reference/templates.md) |
| Help | [Troubleshooting](https://mutex.solutions/docs/cadenza/troubleshooting/), [support](SUPPORT.md) |

All user docs: <https://mutex.solutions/docs/cadenza/>.

## Cadenza Hosted

[Cadenza Hosted](https://cadenza.mutex.solutions) is the same server run for you, for when you have no server to
run. [Choose your setup](https://mutex.solutions/docs/cadenza/start/choose-your-setup/) says what is open today.

## Update

`cadenza upgrade` and `cadenza-server upgrade`, or run the installer again; `brew upgrade` for Homebrew and
`./up.sh update` for Docker. Back up first: a new server version updates the database when it starts. See the
[changelog](CHANGELOG.md).

## Contributing

Issues and pull requests are welcome. Start with [contributing](CONTRIBUTING.md), then
[architecture](ARCHITECTURE.md), [conventions](CONVENTIONS.md) and the [roadmap](ROADMAP.md). To build the CLI
and the server with the web app from source: `make web build` (Go 1.26) or `docker build .`.

## Security

Report a vulnerability in private, as the [security policy](SECURITY.md) describes. Please do not open a public
issue for one.

## License

[Apache License 2.0](LICENSE).

## About and contact

Cadenza is made by Mutex Solutions.

- Website: <https://mutex.solutions>
- Chat: [Discord](https://discord.gg/GqMQXHS8X)
- Questions and bugs: [GitHub Issues](https://github.com/mutex-solutions/cadenza/issues)
- Email: <admin@mutex.solutions>
- Security reports: <security@mutex.solutions> or a [private advisory](https://github.com/mutex-solutions/cadenza/security/advisories/new), never to a public issue.
