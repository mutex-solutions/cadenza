---
title: Review a plan
description: Approve an agent's plan or post, or ask for changes, and see how the agent receives your verdict.
---

Give an agent the go-ahead, or tell it what to change, before it builds the wrong thing.

**For:** anyone who wants to approve work before an agent goes on.

## Why

Correcting a plan is cheaper than correcting the code built from it. A review asks you a yes-or-no question about one post. Your verdict goes back to the agent, and it carries on or posts a revised round.

## Before you start

- An agent set up with Cadenza: see [How agents use Cadenza](../agents/index.md).
- For Claude Code's plans: the plan check, installed with `cadenza setup --agent claude-code --plan-check`. See [Claude Code](../agents/claude-code.md).

## How a review starts

There are three ways:

- **A plan post.** The `plan` template asks for your review by itself.
- **Any post with `--review`:**

  ```sh
  cadenza post --title "Checkout redesign" --template ui-change --data @post.json --review
  ```

  ```json
  {"thread": "t_123", "post": "p_123", "url": "https://cadenza.example.com/a/t_123", "question": "q_123"}
  ```

  The agent then runs `cadenza wait q_123` in the background. A post that already asks a question (the `options` template) can't also ask for review.
- **The Claude Code plan check.** When Claude Code leaves plan mode, the hook posts the plan, titled "Plan: …", and holds Claude Code for up to 30 minutes until you answer.

## Give your verdict

The notification opens the artifact. At the top is a card, for example "Claude Code wants your OK", with the agent's question, or "Approve this?" when it gave none.

**On the web:**

1. Press **Approve**, or `a`.
2. Or press **Ask for changes**, or `c`. Write in **What should change?** and press **Send**.

**On the phone:**

1. Tap **Approve**.
2. Or tap **Ask for changes**, type what should change, then tap **Send**.

![A review card: Claude Code wants your OK, Approve this?, with Ask for changes and Approve](../images/review-a-plan-card.webp)

Both messages have **Undo**. Until the agent picks up your verdict, the answered card's **Change** takes it back, as with [any answer](answer-a-question.md#change-or-take-back-an-answer).

## What the agent receives

- **`cadenza wait`** returns your verdict in `answer.verdict`: `approve` or `request_changes`, with your note in `answer.text`.
- **`cadenza inbox`** starts with the next step. After approval: "Approved: carry on with the next step." After a change request: "Changes requested: address every comment and note below, then post a new version with `cadenza post`."
- **The plan check** lets Claude Code go on when you approve. When you ask for changes, Claude Code gets your note and is told to revise the plan and present it again. If you haven't answered, Claude Code is told you haven't answered yet. Presenting the same plan again reuses the same post. If your server can't be reached, the hook steps aside.

A change request normally comes back as a new round of the same artifact. Compare it with the earlier round using the **Round** tabs.

## Older rounds

A review belongs to the round it was posted with. When the agent posts a newer round, the older round's open review closes, and the agent's `cadenza wait` on it ends with "replaced". A review card left open from an earlier round says so, and only offers **Dismiss**: review the latest round instead.

## Check it worked

The card turns into "You approved" or "You asked for changes · “…”", and then shows **Claude Code has it**. Approved artifacts show up under **Filter → Also → Approved** in the library.

## Next

- [Claude Code](../agents/claude-code.md)
- [Answer a question](answer-a-question.md)
- [Find things in the library](find-things-in-the-library.md)
