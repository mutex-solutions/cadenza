# Cadenza with Codex

## Set up

```sh
cadenza setup --agent codex       # or plain `cadenza setup` for every agent
```

- The guide goes to `~/.agents/skills/cadenza/SKILL.md` as a skill (Codex reads skills there). With `--project`, it
  goes to `.agents/skills/cadenza/SKILL.md` in the current project. Gemini CLI reads the same folder, so the two
  share one copy.
- If an older setup wrote a Cadenza block into `~/.codex/AGENTS.md`, setup removes it and leaves the rest of the
  file alone.
- Sessions are found from `CODEX_THREAD_ID`, which Codex sets for the commands it runs.

## Let Codex reach your server

Codex runs commands in a sandbox. In `workspace-write` mode the sandbox blocks the network by default, so `cadenza`
would exit 5 ("unreachable"). Allow it in `~/.codex/config.toml`:

```toml
[sandbox_workspace_write]
network_access = true
```

`cadenza` writes what it downloads into the project (`.cadenza/responses/`, `.cadenza/artifacts/`), which the
sandbox allows. Its keys live in `~/.config/cadenza/`, which it only reads.

## Waiting

Codex may stop long commands. `cadenza ask` returns at once; for the answer use `cadenza wait <id> --timeout 5m`
(exit 2 means still open: carry on and wait again later) rather than one long wait. `cadenza open --wait` works the
same way.

## MCP instead of the command

```toml
# ~/.codex/config.toml
[mcp_servers.cadenza]
command = "cadenza"
args = ["mcp"]
```

Codex times MCP tool calls out after about 60 seconds; Cadenza's MCP waits return before that, and the agent calls
`wait` again.

## Verified

The skill install, the old-block removal and session detection are covered by tests. A full run with a live Codex
session against a v0.2 server is part of the v0.2 release check.
