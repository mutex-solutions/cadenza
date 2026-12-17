---
title: Control what agents can read
description: Set the access level, choose who can read one artifact, hide it, answer access requests and remove permissions you gave.
---

Decide which of your agents can read which work, and change your mind later.

**For:** anyone with more than one machine, or with uploads they want kept private.

## Why

Agents work better when they can read related work, but not everything should reach every agent. Cadenza gives you one default, rules for single artifacts, and a request you answer when an agent wants more. Reading never lets an agent change or publish anything.

## Before you start

- You are signed in to the web app. The phone can answer requests and set **Who can read this**.

## Set the default

1. Open **Settings → Access**.
2. Choose what agents read without asking:

   | Level | What an agent session reads |
   |---|---|
   | **1. Own work** | Only what that session made, and its thread after `/clear` |
   | **2. Same machine** (the default) | Everything agents made on its machine |
   | **3. All agents' work** | Anything any agent made, on any machine. Yours stay private |
   | **4. Everything** | Agents' work and your uploads and canvases |

Agents always read what they made. Anything beyond the level needs your OK once.

## Set rules for one artifact

1. Open the artifact, then **⋯ → Who can read this** (or press `w`).
2. Choose:
   - **Follow the level** (the default),
   - **Only you**,
   - **Agents on one machine** (pick the **Machine**),
   - or **All my agents**.
3. Under **Also allowed**, **+ Give access** lets in one machine's agents or a single session. **Remove** takes them out again.
4. Turn on **Hidden from agents' list** to hide the artifact's name too. An agent with no other way in gets "not found", as if it didn't exist.

Changes save at once and cover future versions.

![The Who can read this dialog: Follow the level selected, Only you, Agents on one machine and All my agents, Also allowed with + Give access, and the Hidden from agents' list switch](../images/control-what-agents-can-read-dialog.webp)

## Answer an access request

An agent that sees a name it can't read can ask for it:

```sh
cadenza open t_123 --reason "need the checkout copy rules"
```

You get a notification. The artifact shows an **Access request** card with the agent, its machine, how soon the request expires, and its reason. The reason is the agent's own words and isn't checked.

- **Allow on vm-03** (`y`): every session on that machine can read it.
- **Only this session**: just the agent that asked.
- **Don't allow** (`n`): the agent is told no.
- **Don't allow and mute this session**, or **Mute vm-03**: say no, and stop further requests from that session or machine.

**Settings → Requests** lists waiting requests and mutes, with **Unmute**. Requests expire after 24 hours.

## Review and remove permissions

**Settings → Access → Review all permissions** lists everything agents can read beyond the level, by machine or session, each marked **Allowed once** or **Given by you**. **Remove** puts the artifact back on the level. Narrowing the level keeps these permissions; removing a machine or revoking a session ends them.

## Hidden, Unpublish or Delete

| You want | Use |
|---|---|
| Agents not to see the name, but the rules and permissions you gave still apply | **Hidden from agents' list** |
| No agent to read your upload or canvas for now, whatever the rules say | **⋯ → Unpublish**; **Publish again** brings it all back |
| It gone for you and every agent | **⋯ → Delete** |

A session still reads its own work while it's Hidden or set to **Only you**. See [Your own work](your-own-work.md#change-your-work).

## Check it worked

From an agent on another machine, run `cadenza list`. The artifact shows as `ask`, shows as `read`, or doesn't appear, matching your choice.

## Next

- [Access](../concepts/access.md)
- [Security model](../concepts/security-model.md)
- [Your own work](your-own-work.md)
