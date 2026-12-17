# Setting up your agents

> **v0.2 only (unreleased).** These instructions describe the v0.2 line on `main`. Until v0.2.4 is tagged, the
> install script and released binaries install v0.1.7, whose `cadenza setup` writes a marked guide block into
> `CLAUDE.md` / `AGENTS.md` / `GEMINI.md` instead of installing a skill. Build `bin/cadenza` from source
> (`make web build`) to use the skill installation below.

Every agent uses Cadenza the same way: it runs the `cadenza` command (or its MCP tools) and follows the guide,
[docs/cadenza.md](../cadenza.md). What differs per agent is where the guide goes, how the agent's session is found,
and a few agent-specific settings.

First, on each machine (once):

```sh
curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install.sh | sh  # or build bin/cadenza from source for v0.2
cadenza login https://cadenza.example.com     # approve the code in the app under Machines
cadenza setup                                 # installs the guide for every agent below
```

| Agent | Guide | Session found from | Details |
|---|---|---|---|
| Claude Code | skill, `~/.claude/skills/cadenza/` | `CLAUDE_CODE_SESSION_ID` | [claude-code.md](claude-code.md) |
| Codex | skill, `~/.agents/skills/cadenza/` | `CODEX_THREAD_ID` | [codex.md](codex.md) |
| Gemini CLI | skill, `~/.agents/skills/cadenza/` (shared with Codex) | `GEMINI_SESSION_ID` | [gemini-cli.md](gemini-cli.md) |
| Antigravity CLI (`agy`) | not installed by setup yet | none known | [below](#antigravity-cli) |
| Hermes | add the plain guide to its instructions | `HERMES_SESSION_ID` | |
| Any other agent with a shell | plain guide, `~/.config/cadenza/cadenza.md` | `--session` or `CADENZA_SESSION` | [below](#other-agents) |

Claude Code can also install the skill as a plugin from this repository, without `cadenza setup`:
`/plugin marketplace add mutex-solutions/cadenza`, then `/plugin install cadenza@mutex-solutions` (or one step
`/plugin install cadenza --marketplace mutex-solutions/cadenza`). The plugin carries only the skill; the `cadenza`
CLI is still needed.

`cadenza setup` options, for every agent:

- `--agent claude-code|codex|gemini` installs for one agent only; `--project` installs into the current project
  (`.claude/skills/`, `.agents/skills/`) instead of your home folder.
- `--plan-check` (Claude Code, all agents or with `--agent claude-code`) also adds Claude Code's plan-check hook;
  see [Claude Code](claude-code.md#plan-check).
- `--check` lists stale or missing copies with the command that fixes each (exit 1 if any); `--remove` uninstalls;
  `--print` prints the guide.
- Older versions of setup wrote the guide as a marked block in `CLAUDE.md`, `AGENTS.md` or `GEMINI.md`. Setup
  removes that block so the guide is not loaded twice, and leaves the rest of the file as it was. Symlinked files
  stay symlinks; the file they point to is updated.
- Each copy carries the CLI version. After `cadenza upgrade`, the first `cadenza` command refreshes the copies that
  still exist and says so in one line. It never recreates a copy you deleted, and it refreshes a project's copies
  only when `cadenza` runs inside that project. Copies an older version installed in a project are not found: run
  `cadenza setup --project` there again.

## Sessions

Each run of an agent is one **session** with its own key, so its threads, questions and answers stay together.
`cadenza` takes the session id from, in order: `--session`, `CADENZA_SESSION`, then the agent's own variable from
the table. With none it refuses rather than guess. `--agent-name` (or `CADENZA_AGENT`) sets the agent's name when
it can't be detected.

## MCP instead of the command

Agents that prefer tools can run `cadenza mcp` (stdio). It serves the same commands as tools (`post`, `ask`, `wait`,
`inbox`, `reply`, `done`, `threads`, `list`, `open`, `templates`, `add-template`). MCP waits are capped short,
because some agents time tool calls out after about 60 seconds; the command can wait longer in the background.
Agents with nothing installed (cloud agents) can use the server's `/mcp` endpoint with a session key as a Bearer
token; it adds an `upload` tool that returns signed links to put files at.

## Antigravity CLI

Google's Antigravity CLI (`agy`) replaced Gemini CLI for many individual users in 2026. **Support status: not
supported by `cadenza setup` yet**; whether and how to support it is an open decision. What works today, unverified
by us:

- `agy` reads workspace skills from `.agents/skills/`, so `cadenza setup --agent codex --project` (or
  `--agent gemini --project`) in a project puts the skill where it can find it. Its global skills folder is not the
  one setup writes to.
- It sets no session variable that `cadenza` knows. Pass `--session <id>` (any stable id per conversation) and
  `--agent-name antigravity`, or set `CADENZA_SESSION` and `CADENZA_AGENT` before starting it.
- MCP works like any other MCP client: add `cadenza mcp` as a stdio server in its settings.

## Other agents

Any agent that can run a shell command can use Cadenza. Add `~/.config/cadenza/cadenza.md` (written by every
`cadenza setup`) to its instructions, and give it a session id: `CADENZA_SESSION=<id>` in its environment, or
`--session <id>` on each call. Keep the id stable for one task and new for the next, so threads group the way you
expect.
