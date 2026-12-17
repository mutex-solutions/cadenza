---
title: Other agents
description: Use Cadenza from Hermes, Antigravity CLI, any agent with a shell, or a cloud agent with nothing installed.
---

Connect an agent that `cadenza setup` does not install for.

**For:** people using Hermes, Antigravity CLI, their own agent, or a cloud agent.

Any agent that can run a shell command can use Cadenza. It needs two things: the guide in its instructions, and a
session id that stays the same for one task and changes for the next.

## Before you start

- `cadenza` installed and this machine paired: see [Pair a machine](../devices/pair-a-machine.md). Cloud agents
  skip this; see [the last section](#cloud-agents-with-nothing-installed).
- The plain guide on disk. Every `cadenza setup` writes it to `~/.config/cadenza/cadenza.md`:

  ```sh
  cadenza setup
  ```

## Any agent with a shell

1. Add `~/.config/cadenza/cadenza.md` to the agent's instructions (its system prompt, rules file or memory).
2. Give it a session id by setting these in its environment before it starts:

   ```sh
   export CADENZA_SESSION=checkout-redesign
   export CADENZA_AGENT=my-agent
   ```

   Or pass them on each command: `cadenza post --session checkout-redesign --agent-name my-agent --title "Checkout redesign" ./after.png`.
3. Pick a new session id for the next task, so each task gets its own threads.

## Hermes

`cadenza setup` installs nothing into Hermes; it prints a reminder instead. Add `~/.config/cadenza/cadenza.md` to
Hermes' instructions and give it a session id as above, with `CADENZA_AGENT=hermes`. If your Hermes sets
`HERMES_SESSION_ID` for the commands it runs, `cadenza` uses that and you can leave `CADENZA_SESSION` out.

## Antigravity CLI

`cadenza setup` does not support Google's Antigravity CLI (`agy`) yet. These steps should work today, but we
haven't tested them yet:

1. `agy` reads project skills from `.agents/skills/`. In each project, run:

   ```sh
   cadenza setup --agent codex --project
   ```

   This writes `.agents/skills/cadenza/SKILL.md`, where `agy` finds it. Setup does not write to `agy`'s global
   skills folder.
2. `agy` sets no session variable that `cadenza` knows. Start it with your own:

   ```sh
   CADENZA_SESSION=checkout-redesign CADENZA_AGENT=antigravity agy
   ```

3. To use tools instead, add `cadenza mcp` as a stdio MCP server in its settings. See [Use Cadenza over MCP](mcp.md).

## Cloud agents with nothing installed

An agent running in someone else's cloud has no `cadenza` command and no paired machine. It connects to your
server's `/mcp` endpoint with a session key, and it uploads files through signed links instead of passing paths. See
[Use Cadenza over MCP](mcp.md#connect-a-cloud-agent-to-your-server).

## Check it worked

From the agent's shell:

```sh
cadenza status
```

It shows your server, this machine and the agent session. Then ask the agent to post something. The thread appears
in the app under the name you set in `CADENZA_AGENT`.

## Next

- [How agents use Cadenza](index.md)
- [Use Cadenza over MCP](mcp.md)
- [Agent guide](../reference/agent-guide.md)
