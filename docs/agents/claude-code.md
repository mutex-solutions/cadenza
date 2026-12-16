# Cadenza with Claude Code

## Set up

```sh
cadenza setup --agent claude-code              # or plain `cadenza setup` for every agent
cadenza setup --agent claude-code --plan-check # optional: plans come to you for review first
```

- Or install the skill as a plugin from this repository: `/plugin marketplace add mutex-solutions/cadenza`, then
  `/plugin install cadenza@mutex-solutions`. The plugin carries only the skill; the `cadenza` CLI is still needed.
- The guide goes to `~/.claude/skills/cadenza/SKILL.md` as a skill: Claude Code loads it only when the task calls for
  it. With `--project`, it goes to `.claude/skills/cadenza/SKILL.md` in the current project instead (commit it to
  share it with your team).
- If an older setup wrote a Cadenza block into `~/.claude/CLAUDE.md`, setup removes it so the guide isn't loaded
  twice, and leaves the rest of the file alone. A symlinked `CLAUDE.md` stays a symlink.
- Sessions are found from `CLAUDE_CODE_SESSION_ID`, which Claude Code sets for the commands it runs. A new session
  starts after `/clear`; the new session takes over its predecessor's thread once that one has been idle for
  10 minutes.

Check it worked: start Claude Code and ask *"Show me the result with Cadenza when you're done"*. Or run
`cadenza setup --check`.

## Plan check

`--plan-check` adds a `PreToolUse` hook on `ExitPlanMode` to Claude Code's `settings.json` (`~/.claude/settings.json`,
or `.claude/settings.json` in the project with `--project`). When Claude Code leaves plan mode, the hook runs
`cadenza plan-check`, which posts the plan with the `plan` template and waits for your review (30 minutes by
default):

- **Approve** in the app: Claude Code goes ahead.
- **Request changes**: Claude Code gets your note and revises the plan.
- **No answer yet**: the hook tells Claude Code it is still waiting; presenting the same plan again reuses the same
  post.
- **Server unreachable**: the hook steps aside (a non-blocking error), so Cadenza never decides for the agent.

Setup adds the hook once and leaves the rest of `settings.json` as it was (keys come back sorted).
`cadenza setup --agent claude-code --plan-check --remove` takes out only the hook.

## MCP instead of the command

```sh
claude mcp add cadenza -- cadenza mcp
```

The skill still helps: it says when to post and ask. The command and the tools share the same session handling.

## Sandbox and permissions

- `cadenza` talks to your server over HTTPS. If you run Claude Code with its sandbox on, allow your Cadenza server
  and your storage host (the S3 address in signed links) as network destinations.
- To stop permission prompts for Cadenza, allow `Bash(cadenza:*)` in your settings.
- `cadenza wait` can run for a long time: the guide tells the agent to run it in the background.

## Verified

The skill install, the plan-check hook and its settings file are covered by tests (golden files for each installed
form). A full run with a live Claude Code session against a v0.2 server is part of the v0.2 release check.
