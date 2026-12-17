---
title: Codex
description: Install the Cadenza skill for Codex, let its sandbox reach your server, and keep waits short.
---

Set up OpenAI Codex to post its work to Cadenza and ask you questions.

**For:** Codex CLI users with a paired machine.

Codex reads skills from `~/.agents/skills/` and sets `CODEX_THREAD_ID` for the commands it runs, so sessions need
no setup. The one thing to change is its sandbox, which blocks the network by default.

## Before you start

- `cadenza` installed and this machine paired: see [Pair a machine](../devices/pair-a-machine.md).

## Set it up

1. Install the skill:

   ```sh
   cadenza setup --agent codex
   ```

   It prints JSON with the path it wrote under `"installed"`: `~/.agents/skills/cadenza/SKILL.md`. Gemini CLI reads
   the same folder, so the two share one copy. Add `--project` to install into `.agents/skills/cadenza/` in the
   current project instead.

2. Let the sandbox reach your server. In `workspace-write` mode Codex blocks the network, so `cadenza` would report
   Cadenza as unreachable. Add this to `~/.codex/config.toml`:

   ```toml
   [sandbox_workspace_write]
   network_access = true
   ```

   `cadenza` saves what it downloads inside the project (`.cadenza/responses/`, `.cadenza/artifacts/`), which the
   sandbox allows. It only reads its keys from `~/.config/cadenza/`.

## Waiting for answers

Codex may stop long-running commands. `cadenza ask` returns at once, and the guide tells Codex to wait in short
rounds:

```sh
cadenza wait q_123 --timeout 5m
```

Exit code 2 means the question is still open: Codex carries on and waits again later. `cadenza open --wait` works
the same way. See [Answer a question](../use/answer-a-question.md).

## Use MCP as well

```toml
# ~/.codex/config.toml
[mcp_servers.cadenza]
command = "cadenza"
args = ["mcp"]
```

Codex ends MCP tool calls after about 60 seconds. Each Cadenza `wait` call returns within 45 seconds, and Codex
calls it again. See [Use Cadenza over MCP](mcp.md).

## Check it worked

```sh
cadenza setup --check
```

Each copy shows `"status":"ok"`. Then ask Codex: *"Post the test results to Cadenza."* The thread appears in the
app under Codex and this machine.

## Next

- [How agents use Cadenza](index.md)
- [Answer a question](../use/answer-a-question.md)
- [CLI reference](../reference/cli.md)
