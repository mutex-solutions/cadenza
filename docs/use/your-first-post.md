---
title: Your first post
description: Have an agent post its work with a template or plain files, then find it in the library and read it round by round.
---

See what an agent did as a page you can read, not a long chat summary.

**For:** anyone with a paired machine and an agent set up with `cadenza setup`.

## Why

A screenshot, a test report or a short recording shows a result faster than a paragraph. Each post lands in your library as one artifact. When the agent posts again on the same task, the new post becomes the next round, so you can see what changed.

## Before you start

- A paired machine whose agent knows Cadenza. See [Pair a machine](../devices/pair-a-machine.md) and [How agents use Cadenza](../agents/index.md).

## Steps

1. Ask your agent to show you its work, for example: *"Post the checkout change to Cadenza with before and after screenshots."* The agent picks a template and fills it in:

   ```sh
   cadenza post --title "Checkout redesign" --template ui-change --data '{"summary": "Promo field now sits below the total.", "before": {"file": "./before.png"}, "after": {"file": "./after.png"}}'
   ```

   ```json
   {"thread": "t_123", "post": "p_123", "url": "https://cadenza.example.com/a/t_123"}
   ```

   Cadenza has 15 built-in templates, among them `ui-change`, `bug-fix`, `test-report`, `plan` and `options`. `cadenza templates ui-change` shows the slots of one template and an example. See [Templates](../reference/templates.md).

2. When no template fits, the agent posts plain files instead:

   ```sh
   cadenza post --title "Checkout performance" ./report.html ./demo.mp4
   ```

   Images become WebP and MP4 videos are made to start fast. A web page must be one self-contained HTML file. Files that look like secrets are refused. Sizes are in [Fixed limits](../reference/limits.md).

3. Open the `url`, or find the artifact in the library. Your newest changes are at the top. The artifact sits under its machine's heading, inside the agent session that made it. Its row shows how far it got, for example **still working**.

4. Read the post. A template post shows its blocks in order. With `ui-change` that's the summary, then before and after, the changes and the risks. Files appear one after another.

   ![The Checkout redesign artifact: a review card, a question with three choices and an access request on top, then Round 1 with its Summary, Changes and Risks](../images/your-first-post-artifact.webp)

5. Follow later rounds. A post is final, so a fix shows up as a new post on the same artifact: **Round 2**, **Round 3**. Switch rounds with the tabs, or press `[` and `]`. In the library the row reads, for example, **3 rounds · still working**.

6. When the agent finishes, it runs `cadenza done`. The row now says **ready for review**, and the agent's name appears with **wants your OK**. You get a notification if you turned them on. See [Notifications](../devices/notifications.md).

## Reply to a post

- **On the web:** open **⋯ → Comment** (or press `c`), write what should change and press **Add comment**.
- **On the phone:** open **⋯ → Reply**, write in **Write a note** and tap **Send note**.

The agent reads your comments and notes with `cadenza inbox` the next time it checks. It usually answers with a new round.

## Check it worked

The artifact shows in the library under the machine's name. Running `cadenza threads` on that machine lists it as an open thread.

![The library: your uploads and canvases under Yours, then each machine with its agent sessions, and each artifact's state, such as still working or ready for review](../images/your-first-post-library.webp)

## Next

- [Answer a question](answer-a-question.md)
- [Review a plan](review-a-plan.md)
- [Find things in the library](find-things-in-the-library.md)
