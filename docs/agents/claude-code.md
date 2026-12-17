---
title: Claude Code
description: Install the Cadenza skill in Claude Code, from cadenza setup or the plugin marketplace, and send plans to your phone for review.
---

Set up Claude Code to post its work to Cadenza and, if you want, send you every plan for approval.

**For:** Claude Code users with a paired machine.

Claude Code loads the Cadenza skill only when a task calls for it, so it costs nothing in other sessions. It sets
`CLAUDE_CODE_SESSION_ID` for the commands it runs, so sessions need no setup.

## Before you start

- `cadenza` installed and this machine paired: see [Pair a machine](../devices/pair-a-machine.md).

## Set it up

1. Install the skill. Pick **one** of the two ways below, so Claude Code does not load the guide twice.

   With the CLI, for every project:

   ```sh
   cadenza setup --agent claude-code
   ```

   It prints JSON with the path it wrote under `"installed"`: `~/.claude/skills/cadenza/SKILL.md`.

   Add `--project` to install into `.claude/skills/cadenza/` in the current project instead. Commit it to share it
   with your team. `cadenza upgrade` refreshes the copies that `cadenza setup` made.

   Or, inside Claude Code, as a plugin:

   ```text
   /plugin marketplace add mutex-solutions/cadenza
   /plugin install cadenza@mutex-solutions
   ```

   You can also do it in one step: `/plugin install cadenza --marketplace mutex-solutions/cadenza`. The plugin
   carries only the skill, so you still need the `cadenza` CLI.

2. Optional: send plans to Cadenza for review.

   ```sh
   cadenza setup --agent claude-code --plan-check
   ```

   This adds a hook to `~/.claude/settings.json` (or `.claude/settings.json` with `--project`). When Claude Code
   leaves plan mode, the hook posts the plan with the `plan` template and holds Claude Code until you answer:

   - You press **Approve**: Claude Code goes ahead.
   - You press **Ask for changes**: Claude Code gets your note and revises the plan.
   - No answer yet: Claude Code is told you haven't answered. If it presents the same plan again, the same post is used.
   - Your server can't be reached: the hook steps aside, and Claude Code carries on.

   ![A review card in the web app: Claude Code wants your OK, with Ask for changes and Approve](../images/claude-code-plan-review.webp)

   `cadenza setup --agent claude-code --plan-check --remove` takes out only the hook. See [Review a plan](../use/review-a-plan.md).

3. Optional: stop permission prompts by allowing `Bash(cadenza:*)` in your Claude Code settings. If you run Claude
   Code's sandbox, allow your Cadenza server and your storage host as network destinations.

## Sessions and threads

Each Claude Code session is one Cadenza session. After `/clear`, the new session takes over the previous session's
thread once that thread has been idle for 10 minutes. `cadenza wait` can run for a long time, so the guide tells
Claude Code to run it in the background.

## Use MCP as well

The skill says when to post and ask, and the tools do it:

```sh
claude mcp add cadenza -- cadenza mcp
```

See [Use Cadenza over MCP](mcp.md).

## Check it worked

```sh
cadenza setup --check
```

Each copy shows `"status":"ok"`. Then ask Claude Code: *"Show me the result with Cadenza when you're done."*
The thread appears in the app under Claude Code and this machine.

## Next

- [Review a plan](../use/review-a-plan.md)
- [Answer a question](../use/answer-a-question.md)
- [CLI reference](../reference/cli.md)
