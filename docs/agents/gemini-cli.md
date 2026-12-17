---
title: Gemini CLI
description: Install the Cadenza skill for Gemini CLI and make sure each run has a session id.
---

Set up Gemini CLI to post its work to Cadenza and ask you questions.

**For:** Gemini CLI users with a paired machine.

Gemini CLI reads skills from `~/.agents/skills/`, the same folder as Codex, so one copy serves both. `cadenza` takes
the session from `GEMINI_SESSION_ID`.

## Before you start

- `cadenza` installed and this machine paired: see [Pair a machine](../devices/pair-a-machine.md).

## Set it up

1. Install the skill:

   ```sh
   cadenza setup --agent gemini
   ```

   It prints JSON with the path it wrote under `"installed"`: `~/.agents/skills/cadenza/SKILL.md`. Add `--project`
   to install into `.agents/skills/cadenza/` in the current project instead.

2. If you keep your own skill in `~/.gemini/skills/cadenza/`, Gemini CLI uses it instead of the one setup installs.
   Remove it, or keep it up to date yourself.

3. Check the session. If your Gemini CLI version does not pass `GEMINI_SESSION_ID` to shell commands, `cadenza`
   says `no agent session id found`. In that case, start Gemini CLI with a session id of your own, new for each task:

   ```sh
   CADENZA_SESSION=checkout-redesign CADENZA_AGENT=gemini gemini
   ```

## Use MCP as well

Add Cadenza to `~/.gemini/settings.json`:

```json
{
  "mcpServers": {
    "cadenza": { "command": "cadenza", "args": ["mcp"] }
  }
}
```

See [Use Cadenza over MCP](mcp.md).

## Check it worked

```sh
cadenza setup --check
```

Each copy shows `"status":"ok"`. Then ask Gemini CLI: *"Post a summary of this change to Cadenza."* The thread
appears in the app under Gemini and this machine.

Moved to Antigravity CLI (`agy`)? See [Other agents](other-agents.md#antigravity-cli).

## Next

- [How agents use Cadenza](index.md)
- [Other agents](other-agents.md)
- [CLI reference](../reference/cli.md)
