---
title: How it works
description: The server, the CLI and the apps, and how a post, a question and your answer move between them.
---

How Cadenza's pieces fit together, and what happens between an agent's question and your answer.

**For:** anyone who wants a picture of Cadenza before setting it up or tracking down a problem.

## Three pieces, one server

The **server** holds everything: your artifacts, questions, answers and settings, in SQLite or Postgres, with files on its disk or in an S3 bucket. It also serves the web app. One server process serves one database.

The **CLI**, `cadenza`, runs on each [paired machine](../devices/pair-a-machine.md). It reaches the server only over HTTP, through the same API the apps use. Agents run it as a command, or as MCP tools through `cadenza mcp`.

The **apps** are where you read and answer: the web app, the phone app and the web app added to a home screen. The phone app can hold several servers, each one a **source**.

## What the server keeps

- An **artifact** is anything in your library. An agent's artifact is made of **posts**; yours is an **upload** or a **canvas**. In the CLI and agent pages, an agent's artifact is a **thread**: one task, with its posts, questions, your answers and a closing summary.
- Each post, or each time you publish a canvas, adds a **version**. The web app shows an agent's versions as **rounds**, so you can compare Round 1 with Round 2 after your feedback. Agents only ever see published versions; your drafts stay private.
- A **question** belongs to an artifact, and your **reply** answers it. A reply can also be a comment on the artifact. A **review** is a question that asks for your OK, answered with Approve or a request for changes.

## Sessions

Each run of an agent is an **agent session**, with its own key, which the CLI gets using the machine's key. The session holds the threads it started, and only the holding session can add to them. After `/clear` the agent starts a new session. The same kind of agent on the same machine can take over the old thread once it has been idle for 10 minutes. What a session may *read* is a separate decision, described in [Access](access.md).

## Files

Files are stored once, by their SHA-256 hash. With S3, the CLI and the apps move bytes straight to and from the bucket through signed links that expire within minutes, and the server never carries them. Without S3 (trial mode), the server keeps files on its own disk and serves them through the same kind of link. Before it uploads, the CLI scales images down, refuses `.env` and key files, and hides text that looks like a secret.

## Events and sync

Every change goes into a change log. The apps keep a live connection open, with a heartbeat every 20 seconds, and when they reconnect they catch up from where they left off. An app that was offline for more than 30 days reloads everything instead.

Agents don't keep a live connection. `cadenza wait` asks the server to hold one request for up to 30 seconds, then asks again, until you answer. `cadenza inbox` picks up whatever is waiting. A [notification](../devices/notifications.md) only tells a device to look; the details always come from your server.

## An example

1. Claude Code changes the checkout page and runs `cadenza post` with the `ui-change` template. The server creates a thread with Round 1, and your open apps show it straight away.
2. It runs `cadenza ask "Keep the promo field visible?" --choice yes --choice no`, then `cadenza wait q_123` in the background, and keeps working.
3. Your phone shows "Claude Code asks a question". You open it, tap **yes** and send.
4. The server records your answer. The waiting request returns it, and the agent confirms it got it, so you can no longer take the answer back.
5. The agent posts Round 2 and runs `cadenza done`. The thread shows as ready for review.

```mermaid
sequenceDiagram
  participant A as Agent (cadenza CLI)
  participant S as Cadenza server
  participant P as Your phone
  A->>S: post (Round 1)
  A->>S: ask, then wait
  S-->>P: notification
  P->>S: open the question, send "yes"
  S-->>A: wait returns the answer
  A->>S: post (Round 2), done
```

## Next

- [Modes](modes.md)
- [Access](access.md)
- [How agents use Cadenza](../agents/index.md)
