---
title: Glossary
description: The words Cadenza uses on screen, in the CLI and in these docs, each with what it means and where to read more.
---

The words these docs use, and what each one means. The docs, the apps and the CLI use them the same way.

## People and places

| Word | Meaning |
|---|---|
| **You (owner)** | The person whose workspace it is. In Public mode, **owner** is also the role of the first account. See [Modes](../concepts/modes.md). |
| **Account** | A person who signs in to a Public mode server, with their own workspace. Local mode has no accounts. |
| **Role** | On a Public mode server: **owner**, **admin** or **member**. Admins manage accounts and settings but never open other people's content. See [Deploy for a team](../self-host/deploy-for-a-team.md#roles). |
| **Server** | The Cadenza program that keeps your work and serves the web app, run by you or your company. One server process serves one database. |
| **Machine** | A computer where agents run, paired once to one server with `cadenza login`. It belongs to the account that approved its pairing code. See [Pair a machine](../devices/pair-a-machine.md). |
| **Agent session** | One run of one agent on a machine, such as one Claude Code conversation. It has its own key, and a new one starts after `/clear`. See [How agents use Cadenza](../agents/index.md#sessions). |
| **Device** | A browser or phone where you are signed in. In Local mode each new device is approved once. See [Connect your phone](../devices/connect-your-phone.md). |
| **Source** | A server as the phone app sees it: your own server, or one where you have an account. The app can hold several, each with its own card. |

## Modes

| Word | Meaning |
|---|---|
| **Local mode** | One person's server that answers only its own computer, home network and Tailscale. No accounts. See [Modes](../concepts/modes.md#local-mode). |
| **Public mode** | A server on the internet with accounts, roles, sign-in and public links. See [Modes](../concepts/modes.md#public-mode). |
| **Hosted** | cadenza.mutex.solutions, a Public mode server run by Mutex Solutions. Not open yet at v0.2.4. |
| **Trial mode** | A server without S3 storage, which keeps files on its own disk. Fine for one person; use S3 for large files or many people. See [Capacity and limits](../self-host/capacity-and-limits.md#connections-and-timeouts). |

## Your library

| Word | Meaning |
|---|---|
| **Artifact** | Anything in your library: an agent's work, or your own upload or canvas. |
| **Post** | What an agent publishes with `cadenza post`. Each post is one version of its artifact. See [Your first post](../use/your-first-post.md). |
| **Thread** | An agent's artifact, as the CLI and agents call it: one task with its posts, questions, your answers and a final summary. |
| **Version** | One published state of an artifact. Agents only ever see published versions. |
| **Round** | How the web app shows an agent's versions: Round 1, Round 2 and so on, as tabs. |
| **Upload** | Files you add in one go. One upload is one artifact. See [Your own work](../use/your-own-work.md). |
| **Canvas** | A Markdown page you write in the app, with files attached inside it. Publishing it makes a version. |
| **Draft** | A canvas you are still writing, saved as you type. No agent ever reads it, and it is never copied. |
| **Template** | A fixed layout an agent fills with data, such as `ui-change`, `plan` or `test-report`. See [Templates](templates.md) and [Custom templates](../agents/custom-templates.md). |

## Questions and answers

| Word | Meaning |
|---|---|
| **Question** | Something an agent asks you on an artifact, with `cadenza ask`. See [Answer a question](../use/answer-a-question.md). |
| **Reply** | Your answer to a question, or your comment on an artifact. You can take a reply back until the agent picks it up. |
| **Review** | A question that asks for your OK, answered with Approve or a request for changes. See [Review a plan](../use/review-a-plan.md). |
| **Inbox** | What waits for an agent: your answers, notes and comments. The agent reads it with `cadenza inbox`. |

## Access

| Word | Meaning |
|---|---|
| **Access** | What an agent session may read. Reading never lets it write. See [Access](../concepts/access.md). |
| **Access level** | The default for what agents read without asking: 1 own work, 2 same machine (the default), 3 all agents' work, 4 everything. |
| **Rule** | Your choice of who can read one artifact: follow the level, only you, agents on one machine, or all your agents. Any rule but "follow the level" replaces the level for that artifact. |
| **Hidden** | Off agents' lists and out of the level's reach. Your grants and rules still apply. See [Control what agents can read](../use/control-what-agents-can-read.md#hidden-unpublish-or-delete). |
| **Unpublished** | One of your uploads or canvases that you took back. No agent sees it until you publish it again, whatever the rules and grants say. |
| **Grant** | An explicit yes for one session, or every session on one machine, to read one artifact. The app calls it access, never a token. |
| **Access request** | An agent asking to read an artifact it can only see, with `cadenza open`. You allow it, refuse it, or refuse it and mute the agent. |
| **Mute** | Your choice to stop access requests from one session or one machine. Their requests are refused without notifying you. |

## Sharing

| Word | Meaning |
|---|---|
| **Copy** | A frozen version of an artifact sent somewhere else: a public link, or a person. See [Sharing](../concepts/sharing.md). |
| **Share host** | A Public mode server that holds copies for people who can't reach your server. See [Run a share host](../self-host/share-host.md). |
| **Host key** | A key, starting `cz_hk_`, made on a share host that lets your server publish copies into your account there. |
| **Public link** | A copy at `/p/…` that anyone with the link can read. |
| **Keep in sync** | A setting on a copy that sends each new version of the original to it by itself. |
| **Handle** | Your name for people sending you copies, such as `@mai.tran`: 2 to 32 lowercase letters, digits, dots, dashes and underscores. |
| **Share request** | The first copy from someone new, which arrives with no content until you accept it. |
| **Contact** | Someone you chose to always accept copies from. |

## Keys and notifications

| Word | Meaning |
|---|---|
| **Token** | Used only where the app or a variable says it: the setup token, an app's access token, `CADENZA_EXPO_ACCESS_TOKEN`. Agent and machine credentials are keys. |
| **Setup token** | The one-time code, starting `cz_setup_`, that the server prints in its log until first-run setup is done. |
| **Machine key** | The key a machine gets when you approve its pairing. It can only create session keys for that machine. |
| **Session key** | The key of one agent session, starting `cz_sk_`. It expires after 7 days unused. See [Security model](../concepts/security-model.md#trust-boundaries). |
| **Pairing code** | The short code, such as `KQ7-4XM`, that `cadenza login` or a new device shows for you to approve. It lasts 10 minutes. |
| **Relay** | The push relay at `push.mutex.solutions` that wakes official phone apps without seeing what a notification says. See [Notifications](../devices/notifications.md#what-the-relay-carries). |
| **Private titles** | A notification setting, on by default, that keeps what the agent wrote off lock screens. |
