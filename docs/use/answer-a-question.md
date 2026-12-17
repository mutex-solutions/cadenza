---
title: Answer a question
description: How an agent asks you something with cadenza ask and waits, how you answer on the web or the phone, and how to take an answer back.
---

Answer an agent's question from your phone or browser while it keeps working.

**For:** anyone whose agents use Cadenza.

## Why

An agent that needs a decision shouldn't stop and wait in a terminal you aren't watching. It asks in Cadenza and carries on with work that doesn't depend on the answer. You answer when you see the notification.

## Before you start

- An agent set up with Cadenza: see [How agents use Cadenza](../agents/index.md).
- Notifications on, if you want to be told: see [Notifications](../devices/notifications.md).

## How the agent asks

1. The agent asks, with choices if it has them. `--waiting` says it is blocked until you answer:

   ```sh
   cadenza ask "Keep the promo field visible?" --choice yes --choice no --waiting
   ```

   ```json
   {"question": "q_123", "thread": "t_123", "url": "https://cadenza.example.com/a/t_123"}
   ```

2. The agent waits for the answer in the background:

   ```sh
   cadenza wait q_123 --timeout 30m
   ```

   Once you answer, it prints your answer and exits with 0:

   ```json
   {"question": "q_123", "status": "answered", "answer": {"id": "r_123", "kind": "answer", "choice": "yes", "text": "Only on desktop"}}
   ```

   Other exit codes mean the question is still open, dismissed or replaced. See [Errors and exit codes](../reference/errors.md). Every flag is in the [CLI reference](../reference/cli.md).

## Answer it

The notification says only "Claude Code asks a question" unless you turned off **Private titles**. It opens the artifact, with the question at the top.

**On the web:**

1. Pick a choice, or press `1` to `9`.
2. Optionally write in **Add a note (optional)**. A question without choices has a **Your answer** box instead.
3. Press **Send**, or `ctrl Enter`. The message "Sent to Claude Code" has **Undo**.

**On the phone:**

1. Tap a choice and optionally type a note.
2. Tap **Send**. The message "Answer sent" has **Undo**.

## Send photos with your answer

On the phone, open **⋯ → Reply**. Each open question there has **Add photo** and **Take photo**; then tap **Send answer**. The agent's `cadenza wait` saves the files under `.cadenza/responses/` in its working folder. In v0.2.4 the web app sends a choice and text only.

## Change or take back an answer

After you send, the question becomes a card that reads, for example, "You answered yes · “Only on desktop”". Under it:

- **Not picked up yet:** the agent hasn't read it. Press **Change** to take it back. The question opens again, and nothing reaches the agent.
- **Claude Code has it:** the agent already read it. Send a follow-up instead: **⋯ → Comment** on the web, or a note on the phone. The agent reads it with `cadenza inbox`.

**Dismiss**, in the phone's reply sheet, closes a question without answering. The agent's wait ends with "dismissed".

## Check it worked

The answered card shows **Claude Code has it**. Your answer appears in the agent's terminal, or in its next `cadenza inbox`.

## Next

- [Review a plan](review-a-plan.md)
- [Control what agents can read](control-what-agents-can-read.md)
- [Notifications](../devices/notifications.md)
