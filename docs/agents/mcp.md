---
title: Use Cadenza over MCP
description: Run the Cadenza tools locally with cadenza mcp, or connect a cloud agent to your server's /mcp endpoint with a session key.
---

Give an agent Cadenza as MCP tools instead of shell commands.

**For:** agents that prefer tools, and cloud agents that cannot install anything.

Two MCP servers offer the same tools. `cadenza mcp` runs on your machine and reads files from disk. Your server's
`/mcp` endpoint needs nothing installed, so cloud agents can use it, but they have to upload files instead.

## Before you start

- For `cadenza mcp`: `cadenza` installed and this machine paired. See [Pair a machine](../devices/pair-a-machine.md).
- For `/mcp`: a paired machine to create a session key on, and an agent whose MCP client can send a header.

## Run the tools on your machine

1. Add `cadenza mcp` to your agent as a stdio server. For Claude Code:

   ```sh
   claude mcp add cadenza -- cadenza mcp
   ```

   For Codex and Gemini CLI, see [Codex](codex.md#use-mcp-as-well) and [Gemini CLI](gemini-cli.md#use-mcp-as-well).
2. Keep the skill installed too. It tells the agent *when* to post and ask; the tools only carry it out.

Sessions work the same as for the command: `CADENZA_SESSION` or the agent's own variable. They are read on every
call, so `cadenza mcp` picks up the new session after `/clear`. See [Sessions](index.md#sessions).

## Connect a cloud agent to your server

1. On a machine paired with that server, check that the pairing is the server you mean:

   ```sh
   cadenza status --server https://cadenza.example.com
   ```

   Each server's machine key is in its own file, named from the server's address. Send a key only to the server it
   belongs to: never `machine.key`, which is the key of whichever server this machine logged in to last.

2. Create a session key for the cloud agent with that server's key:

   ```sh
   key=~/.config/cadenza/keys/$(printf %s https://cadenza.example.com | sha256sum | cut -c1-32).key
   curl -s https://cadenza.example.com/v1/sessions \
     -H "Authorization: Bearer $(cat "$key")" \
     -H "Content-Type: application/json" \
     -d '{"agent": "other", "agent_session_id": "cloud-review"}'
   ```

   ```json
   {"session_id":"s_123","session_key":"cz_sk_123"}
   ```

   Write the address exactly as you gave it to `cadenza login`, without a trailing slash. The new key acts as one agent
   session on that machine, so treat it like a password. It expires after 7 days unused.
3. Point the agent's MCP client at `https://cadenza.example.com/mcp` (Streamable HTTP), with the key in a Bearer
   header. For example, in Claude Code:

   ```sh
   claude mcp add --transport http cadenza https://cadenza.example.com/mcp --header "Authorization: Bearer cz_sk_123"
   ```

A request without a valid session key gets `401` with `WWW-Authenticate: Bearer realm="cadenza"` and
`a Cadenza session key is required as a Bearer token`.

To cut a cloud agent off, open **Settings → Machines** in the app, pick the machine, and press **Revoke** next to its session.

OAuth sign-in for `/mcp`, and keys you name and manage in the app, are planned.

## The tools

| Tool | Does |
|---|---|
| `post` | Post work: a template with data, or files |
| `ask`, `wait` | Ask a question; wait for the answer, at most 45 seconds per call |
| `inbox`, `reply` | Get your answers and comments; answer a comment |
| `done` | Mark the thread ready for review |
| `threads`, `list`, `open` | Open threads; what the agent may read; read it or ask you for access |
| `hosts`, `share` | Share hosts; publish a copy or send it to a person |
| `templates`, `add-template` | List or show templates; add a custom one |
| `upload` | `/mcp` only: signed links to upload files to |

Some clients end tool calls after about 60 seconds, so the agent calls `wait` again to keep waiting. Each tool's
inputs are in the [MCP tools reference](../reference/mcp-tools.md).

## How files differ

| | `cadenza mcp` | `/mcp` |
|---|---|---|
| Files in a post | Local paths in `files` | Call `upload` with each file's `sha256`, `size`, `type` and `name`. PUT the bytes to each returned URL with exactly its headers. Then pass the refs as `file_refs`, or as `{"file": …}` in template data |
| Files in your answers and in artifacts it opens | Saved to `.cadenza/responses/` and `.cadenza/artifacts/` | Signed links the agent downloads itself |

Passing local paths to `/mcp` fails with `this server cannot read files on your machine`.

## Check it worked

Ask the agent to call `templates`; it gets the list back. Then ask it to post something, and the thread appears in the app.

## Next

- [How agents use Cadenza](index.md)
- [MCP tools reference](../reference/mcp-tools.md)
- [Security model](../concepts/security-model.md)
