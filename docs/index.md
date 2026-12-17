---
title: What is Cadenza
description: Cadenza shows you what your coding agents made and lets you answer their questions from any device.
---

Cadenza is where your coding agents show you their work and ask you questions, so you can answer from your phone instead of a terminal.

**For:** anyone deciding whether Cadenza fits how they work.

## The problem

Agents such as Claude Code, Codex and Gemini CLI work in terminals, often on machines you are not sitting at. Their plans, screenshots and questions stay in those terminals, and the work stops until you come back.

With Cadenza, an agent posts what it made as an artifact you can read on any screen. When it needs a decision it asks, keeps working on what doesn't depend on the answer, and picks up your answer when you give it.

## The three pieces

- **The server** keeps your artifacts and questions, and serves the web app. You run it yourself: one Docker container or one binary.
- **The CLI**, `cadenza`, runs on each machine where agents work. Agents use it to post work, ask questions and wait for your answers.
- **The apps** are where you read and answer: the web app in any browser, and the phone app for Android. The iPhone app is still in testing.

```mermaid
flowchart LR
  A["Agent on your machine<br/>(cadenza CLI)"] -- "posts work, asks" --> S["Cadenza server"]
  S -- "your answers" --> A
  S <--> W["Web app"]
  S <--> P["Phone app"]
```

Nothing an agent posts leaves your server unless you share it.

![The web app's library: your uploads and canvases, then each machine's agent sessions and what they made](images/index-library.webp)

## Pick a path

- **New to Cadenza?** Follow the [Quickstart](start/quickstart.md): a server, one paired machine and a first question answered on your phone.
- **Running it for yourself or a team?** Read [Choose your setup](start/choose-your-setup.md), then [Deploy for yourself](self-host/deploy-for-yourself.md) or [Deploy for a team](self-host/deploy-for-a-team.md).
- **Writing or configuring an agent?** Start with [How agents use Cadenza](agents/index.md).
- **Something refused?** Look up the message in [Troubleshooting](troubleshooting.md).

This site documents v0.2.4. For the previous release, see the [v0.1.7 docs](https://github.com/mutex-solutions/cadenza/tree/v0.1.7/docs).
