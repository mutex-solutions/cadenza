# Cadenza with Gemini CLI

## Set up

```sh
cadenza setup --agent gemini      # or plain `cadenza setup` for every agent
```

- The guide goes to `~/.agents/skills/cadenza/SKILL.md` as a skill. Gemini CLI reads skills there (`.agents/skills`
  is its alias for `.gemini/skills`, which it prefers when both exist). With `--project`, it goes to
  `.agents/skills/cadenza/SKILL.md` in the current project. Codex reads the same folder, so the two share one copy.
- If you keep your own Cadenza skill in `~/.gemini/skills/cadenza/`, Gemini CLI uses that one instead: remove it, or
  keep it current yourself.
- If an older setup wrote a Cadenza block into `~/.gemini/GEMINI.md`, setup removes it and leaves the rest of the
  file alone.
- Sessions are found from `GEMINI_SESSION_ID`. If your version of Gemini CLI doesn't set it for shell commands,
  `cadenza` says "no agent session id found": set `CADENZA_SESSION` (any stable id per task) and
  `CADENZA_AGENT=gemini` before starting it.

## MCP instead of the command

Add Cadenza to `~/.gemini/settings.json`:

```json
{
  "mcpServers": {
    "cadenza": { "command": "cadenza", "args": ["mcp"] }
  }
}
```

## Antigravity CLI

Google's Antigravity CLI (`agy`) replaced Gemini CLI for many individual users in 2026. `cadenza setup` does not
support it yet; see [the note on Antigravity](README.md#antigravity-cli) for what works today.

## Verified

The skill install, the old-block removal and session detection are covered by tests. A full run with a live
Gemini CLI session against a v0.2 server is part of the v0.2 release check.
