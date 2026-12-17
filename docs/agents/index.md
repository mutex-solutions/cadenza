---
title: How agents use Cadenza
description: The three ways an agent learns Cadenza, how sessions and threads group its work, and when it posts, asks and finishes.
---

How a coding agent posts work, asks you questions and finishes a task in Cadenza.

**For:** anyone connecting an agent for the first time.

Every agent uses the same small set of commands. What differs is how the agent learns them and how Cadenza
tells one run of the agent from the next. Get those two right and the rest works the same everywhere.

## Before you start

- A paired machine: run `cadenza login https://cadenza.example.com` once. See [Pair a machine](../devices/pair-a-machine.md).

## Pick how your agent learns Cadenza

| Way | What it is | Use it when |
|---|---|---|
| **Skill** | `cadenza setup` installs the guide as a skill, or Claude Code installs it as a plugin; the agent loads it only when a task calls for it | Claude Code, Codex, Gemini CLI |
| **Plain guide** | The same guide as one Markdown file, `~/.config/cadenza/cadenza.md`, that you add to the agent's instructions | Any other agent with a shell |
| **MCP** | The same commands as MCP tools, from `cadenza mcp` on your machine or `/mcp` on your server | Agents that prefer tools, or cloud agents with nothing installed; see [Use Cadenza over MCP](mcp.md) |

The guide is generated from the CLI, so it matches your `cadenza` version. Print it with `cadenza setup --print`,
or read the [Agent guide](../reference/agent-guide.md).
A skill and MCP work well together: the skill says *when* to post and ask, the tools do it.

## Sessions

Each run of an agent is one **agent session** with its own key, so its threads, questions and answers stay
together. `cadenza` finds the session id in this order:

1. `--session` on the command.
2. `CADENZA_SESSION` in the environment.
3. The agent's own variable: `CLAUDE_CODE_SESSION_ID`, `CODEX_THREAD_ID` or `GEMINI_SESSION_ID`.

If it finds none of these, it refuses rather than guess:

```json
{"error":"no agent session id found","fix":"pass --session <your session id>, or set CADENZA_SESSION; Claude Code, Codex and Gemini set one automatically","kind":"invalid"}
```

For an agent Cadenza does not recognise, also set `CADENZA_AGENT` (or `--agent-name`) so the app shows its name.

## Threads

A **thread** holds one task: its posts, questions, your answers and the final summary. `post` and `ask` continue
the session's latest open thread; `--new` starts another. After `/clear` or a restart the agent gets a new
session. It can continue its previous thread once that thread has been idle for 10 minutes.

## When an agent posts, asks and finishes

The guide tells the agent to:

- **post** when it has something visible or reviewable, using a template such as `ui-change` or `test-report`;
- **ask** when it needs a decision, keep working, and **wait** for your answer in the background;
- post a **plan** before a large change, which asks for your review;
- run **inbox** to pick up your answers, notes and comments;
- run **done** with a one-line summary when the task is finished.

If Cadenza is unreachable, the command says so and the agent decides what to do; Cadenza never decides for it.
Every command and flag is in the [CLI reference](../reference/cli.md).

## Check it worked

Ask your agent: *"Post a screenshot of the page you just changed to Cadenza."* A new thread appears in the app
with the agent's name and machine.

## Next

- [Claude Code](claude-code.md) · [Codex](codex.md) · [Gemini CLI](gemini-cli.md) · [Other agents](other-agents.md)
- [Use Cadenza over MCP](mcp.md)
- [Custom templates](custom-templates.md)
