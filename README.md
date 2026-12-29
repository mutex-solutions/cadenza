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

<p align="center">
  <a href="https://mutex.solutions/docs/cadenza/start/cadenza-hosted/"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/readme/platforms/hosted-dark.svg"><img src="docs/images/readme/platforms/hosted-light.svg" alt="Cadenza Hosted: run by us" width="132"></picture></a>
  <a href="https://mutex.solutions/docs/cadenza/start/quickstart/"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/readme/platforms/self-hosted-dark.svg"><img src="docs/images/readme/platforms/self-hosted-light.svg" alt="Self-hosted: macOS, Linux, Docker" width="132"></picture></a>
  <a href="https://mutex.solutions/docs/cadenza/devices/connect-a-browser/"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/readme/platforms/web-dark.svg"><img src="docs/images/readme/platforms/web-light.svg" alt="Web: any browser" width="132"></picture></a>
  <a href="https://mutex.solutions/docs/cadenza/devices/get-the-app/#android"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/readme/platforms/android-dark.svg"><img src="docs/images/readme/platforms/android-light.svg" alt="Android: APK" width="132"></picture></a>
  <a href="https://mutex.solutions/docs/cadenza/devices/get-the-app/#iphone"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/readme/platforms/iphone-dark.svg"><img src="docs/images/readme/platforms/iphone-light.svg" alt="iPhone: TestFlight" width="132"></picture></a>
  <a href="https://mutex.solutions/docs/cadenza/devices/pair-a-machine/"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/readme/platforms/cli-dark.svg"><img src="docs/images/readme/platforms/cli-light.svg" alt="CLI: macOS, Linux, Windows" width="132"></picture></a>
</p>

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

It is for people who run Claude Code, Codex, Gemini CLI, OpenCode, DeepSeek Harness or other agents, on one computer
or on many, and want to review the work away from the terminal. The server is one binary or one Docker command.

## Quickstart

Cadenza needs one server. Choose who runs it and follow only that block: each one is complete. Not sure? Start with
Cadenza Hosted; you can add your own server later. Someone invited you to theirs?
[Join your team](https://mutex.solutions/docs/cadenza/start/join-your-team/).

### Cadenza Hosted: we run the server

1. Open [cadenza.mutex.solutions](https://cadenza.mutex.solutions) and sign in with a code we email you. A new
   address gets a new account.
2. On each computer where your agents work, install the CLI, pair it and teach your agents to use it:

   ```sh
   curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install.sh | sh
   cadenza login https://cadenza.mutex.solutions   # opens your browser: check the code and select Approve
   cadenza setup                                   # teach your agents
   ```

   On Windows, install the CLI in PowerShell with
   `irm https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install.ps1 | iex`, then run the other two.
3. Start a new agent session and tell your agent: "post this to Cadenza".
4. [Get the mobile app](#get-the-mobile-app) and tap **Sign in to Cadenza Hosted**.

Every step in detail: [Start on Cadenza Hosted](https://mutex.solutions/docs/cadenza/start/cadenza-hosted/).

### Your own server: on a Mac or Linux computer

1. On the computer that will be your server, run the installer. It starts the server, prints its addresses, and
   offers to install the CLI and set up your agents:

   ```sh
   curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install-server.sh | sh
   ```

2. Open the `http://localhost:…` address it prints and set your password. The installer then pairs the CLI.
3. Start a new agent session and tell your agent: "post this to Cadenza".
4. [Get the mobile app](#get-the-mobile-app) and connect it to your server.
5. On each other computer where your agents work, use the server's network address and approve the code in your
   browser, under **Settings → Devices → Pair a CLI**:

   ```sh
   curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install.sh | sh
   cadenza login <server address>
   cadenza setup
   ```

Every step in detail: [Start on your own server](https://mutex.solutions/docs/cadenza/start/own-server/). With
Homebrew: `brew install mutex-solutions/tap/cadenza mutex-solutions/tap/cadenza-server`.

### Your own server: with Docker

1. On the computer that will be your server, start it. The script prints the server's address:

   ```sh
   curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install-docker.sh | sh
   ```

2. Open that address and set your password. The page asks for the setup token in the server's log:

   ```sh
   cd ~/cadenza && docker compose logs cadenza
   ```

3. On each computer where your agents work, install the CLI, pair it and teach your agents to use it. Approve the
   code in your browser, under **Settings → Devices → Pair a CLI**:

   ```sh
   curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install.sh | sh
   cadenza login <server address>
   cadenza setup
   ```

4. Start a new agent session and tell your agent: "post this to Cadenza".
5. [Get the mobile app](#get-the-mobile-app) and connect it to your server.

From v0.3.8 your own server asks us once a day for the newest version, and we count servers by it. It begins after the
first whole day of running; **Admin → Server**, or `CADENZA_UPDATE_CHECK=off` in front of `sh`, turns it off before that.
[What is sent](docs/update-check.md).

Every step in detail: [Run with Docker](https://mutex.solutions/docs/cadenza/self-host/docker/). To use Postgres or
S3-compatible storage, see [which stack to pick](deploy/compose/README.md).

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

### Make a page from a template

On the web or your phone, choose **From a template**. Pick a recent template or **Browse all**, fill in the form
and see the page before you create it. Tables are cells you type in or paste from a spreadsheet, and a form you
leave half done waits for you. Ask an agent to make a template or just one block, like a table of test
results. On the web you can add that block to a note or to a page your agent made. When the design changes, old
pages keep theirs. [Templates and blocks](docs/templates-and-blocks.md).

### Review, answer and approve from the web and your phone

An agent runs `cadenza ask` with a few choices; your phone notifies you; you tap an answer and the agent reads it
with `cadenza wait`. You can also comment on any version, and approve or refuse what an agent wants to do, such
as sending an artifact to a teammate.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/readme/phone-dark.webp">
    <img src="docs/images/readme/phone-light.webp" alt="The phone app: the library, a question about a promo field, the checkout drawing and its Publish options" width="100%">
  </picture>
</p>

### Draw it, or let the agent draw it

On the web, **+** → **New drawing** opens a board for boxes, arrows and text. In a note, choose **New drawing**
or drop a drawing into the text. An agent's flowchart becomes your own drawing with **Edit as drawing**.
Each save is a version, people with Can edit save theirs, and the phone shows the drawing and takes comments on a
spot. Agents post an Excalidraw file and change single shapes with `cadenza draw`.
More in [drawings](docs/drawings.md).

### One library for every agent and every computer

What needs you comes first, then what you starred, then the rest by date. You can also group by **Client** (the CLI,
browser or phone it came from) or by **Author**. **Filter** also shows the work of one agent, or what only you can
open. Search looks at titles and inside the work: its text, the questions and what you answered. You
[decide which artifacts agents may read](https://mutex.solutions/docs/cadenza/use/control-what-agents-can-read/).

On your phone, hold an artifact you own and tap **Archive**. To bring it back, open **Archived** in the library
menu, hold the row and tap **Restore**. [More about the library](docs/library.md).

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/readme/library-dark.webp">
    <img src="docs/images/readme/library-light.webp" alt="The library: a starred question, then artifacts grouped by Client and agent" width="100%">
  </picture>
</p>

### Share an artifact, send a copy or publish a page

On Hosted or your own server with sign-in, **Share** lets people open the same artifact. They see every version,
file, comment and answer. Give someone **Can edit** to write a note together or let them answer your agent and
approve a plan. Invite people by @name or email, with a link, or by writing their @name in the text. To see who did
what, open **Trace**.

For just one version, send a read-only copy to the people you name, by @name or email. Or publish a page that
anyone with the link can view. A page can follow new versions or expire by itself. **Unpublish** in the artifact
menu [turns off its public pages and share links](docs/library.md#turn-off-public-pages-and-share-links) and hides it from
agents. It doesn't take back sent copies or remove people you shared with.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/readme/share-dark.webp">
    <img src="docs/images/readme/share-light.webp" alt="The Share window for the checkout drawing, with Share, Send a copy and Publish tabs" width="100%">
  </picture>
</p>

### Self-hosted: your work stays with you

One binary or one Docker command, with SQLite or Postgres. Your work stays on your server unless you share it;
phone notifications pass through a push relay that never receives your work, and you can turn it off
([privacy](PRIVACY.md), [security model](https://mutex.solutions/docs/cadenza/concepts/security-model/)). For a
team: passkeys, email links and company sign-in
([deploy for a team](https://mutex.solutions/docs/cadenza/self-host/deploy-for-a-team/)).

### Works with the agents you already use

`cadenza setup` writes the instructions for Claude Code, Codex, Gemini CLI, OpenCode and DeepSeek Harness (`dsh`),
and for OpenCode a small plugin that tells Cadenza which session is running.
Any agent that can run a command can use the [CLI](docs/reference/cli.md); agents without a shell use the
[MCP tools](docs/reference/mcp-tools.md) through `cadenza mcp` or the server's own MCP address.

## Get the mobile app

- **Android:** on the [releases page](https://github.com/mutex-solutions/cadenza/releases), download
  `cadenza-android-arm64.apk` (ARM64) from the newest release that has it, and open the file to install it.
- **iPhone:** in testing on TestFlight, by invitation for now. Write to <admin@mutex.solutions> from the email address
  of your Apple account. <!-- TESTFLIGHT-LINK -->

Then open the app:

- **Cadenza Hosted:** tap **Sign in to Cadenza Hosted** and sign in with an email code.
- **Your own server:** in your signed-in browser, open **Settings → Devices → Approve device** and scan
  the QR code with the phone's camera. Then approve the phone under **Settings → Devices**
  ([connect your phone](https://mutex.solutions/docs/cadenza/devices/connect-your-phone/)). To use it away from home,
  [reach your server over Tailscale](https://mutex.solutions/docs/cadenza/self-host/tailscale/).

No app? The web app does the same in any browser, with nothing to install.

## How it works

```mermaid
flowchart LR
  A["Coding agents<br/>Claude Code, Codex, Gemini CLI"] -- "cadenza post, cadenza ask<br/>(CLI or MCP)" --> S["Your Cadenza server<br/>one binary or Docker"]
  S -- "library, notifications" --> U["You<br/>web and phone"]
  U -- "answers, comments, approvals" --> S
  S -- "cadenza wait" --> A
  S -. "public page" .-> P["Anyone with the link"]
```

A server your apps use is a **source**. The phones, browsers and CLIs you let in are its **Devices**. More in
[how it works](https://mutex.solutions/docs/cadenza/concepts/how-it-works/).

## Documentation

| | |
|---|---|
| Start | [Quickstart](https://mutex.solutions/docs/cadenza/start/quickstart/), [Cadenza Hosted](https://mutex.solutions/docs/cadenza/start/cadenza-hosted/), [your own server](https://mutex.solutions/docs/cadenza/start/own-server/), [with Docker](https://mutex.solutions/docs/cadenza/self-host/docker/), [join your team](https://mutex.solutions/docs/cadenza/start/join-your-team/) |
| Use | [Find things in the library](https://mutex.solutions/docs/cadenza/use/find-things-in-the-library/), [answer a question](https://mutex.solutions/docs/cadenza/use/answer-a-question/), [review a plan](https://mutex.solutions/docs/cadenza/use/review-a-plan/), [share an artifact](https://mutex.solutions/docs/cadenza/use/share-an-artifact/), [hand work to another agent](https://mutex.solutions/docs/cadenza/use/hand-work-to-another-agent/) |
| Agents | [Set up your agents](https://mutex.solutions/docs/cadenza/agents/), [MCP](https://mutex.solutions/docs/cadenza/agents/mcp/), [custom templates](https://mutex.solutions/docs/cadenza/agents/custom-templates/), the [agent guide](docs/cadenza.md), [drawings](docs/drawings.md) |
| Phones and computers | [Connect your phone](https://mutex.solutions/docs/cadenza/devices/connect-your-phone/), [notifications](https://mutex.solutions/docs/cadenza/devices/notifications/), [pair a computer](https://mutex.solutions/docs/cadenza/devices/pair-a-machine/) |
| Self-hosting | [For yourself](https://mutex.solutions/docs/cadenza/self-host/deploy-for-yourself/), [for a team](https://mutex.solutions/docs/cadenza/self-host/deploy-for-a-team/), [Docker stacks](deploy/compose/README.md), [Tailscale](https://mutex.solutions/docs/cadenza/self-host/tailscale/), [with Cadenza Hosted](https://mutex.solutions/docs/cadenza/self-host/with-cadenza-hosted/), [backups](https://mutex.solutions/docs/cadenza/self-host/backups-and-restore/), [upgrading](https://mutex.solutions/docs/cadenza/self-host/upgrading/) |
| Reference | [CLI](docs/reference/cli.md), [server commands](docs/reference/server-commands.md), [configuration](docs/reference/configuration.md), [HTTP API](docs/reference/api.md), [MCP tools](docs/reference/mcp-tools.md), [errors](docs/reference/errors.md), [templates](docs/reference/templates.md) |
| Help | [Troubleshooting](https://mutex.solutions/docs/cadenza/troubleshooting/), [support](SUPPORT.md) |

All user docs: <https://mutex.solutions/docs/cadenza/>.

## Cadenza Hosted

[Cadenza Hosted](https://cadenza.mutex.solutions) is the same server run by us, for when you have no server to run.
Anyone can make an account: [start on Cadenza Hosted](https://mutex.solutions/docs/cadenza/start/cadenza-hosted/).

Already run your own server? [Use Cadenza Hosted next to it](https://mutex.solutions/docs/cadenza/self-host/with-cadenza-hosted/)
to publish pages or to see both libraries in one app. Your library stays on your server.

## Update

1. [Back up your server](https://mutex.solutions/docs/cadenza/self-host/backups-and-restore/): a new version may
   update the database when it starts, and an older one will not start on it afterwards. `cadenza-server upgrade --check`
   says whether there is a new version and names the backup command for your server.
2. Update the server: `cadenza-server upgrade`, or run its installer again; `brew upgrade` for Homebrew and
   `./up.sh update` for Docker.
3. Update the CLI on each computer: `cadenza upgrade`, or run its installer again.

See the [changelog](CHANGELOG.md). To take the server or the CLI off a computer, see
[Remove Cadenza](docs/reference/server-commands.md#remove-cadenza).

## Contributing

Issues and pull requests are welcome. Start with [contributing](CONTRIBUTING.md), then
[architecture](ARCHITECTURE.md), [conventions](CONVENTIONS.md) and the [roadmap](ROADMAP.md). To build the CLI
and the server with the web app from source: `make web build` (Go 1.26) or `docker build .`.

## Security

Report a vulnerability in private, as the [security policy](SECURITY.md) describes. Please do not open a public
issue for one.

## License

[Apache License 2.0](LICENSE). The programs, libraries and fonts Cadenza ships with, and their licences, are in
[THIRD_PARTY_LICENSES](THIRD_PARTY_LICENSES).

## About and contact

Cadenza is made by Mutex Solutions.

- Website: <https://mutex.solutions>
- Chat: [Discord](https://discord.gg/GqMQXHS8X)
- Questions and bugs: [GitHub Issues](https://github.com/mutex-solutions/cadenza/issues)
- Email: <admin@mutex.solutions>
- Security reports: <security@mutex.solutions> or a [private advisory](https://github.com/mutex-solutions/cadenza/security/advisories/new), never to a public issue.
