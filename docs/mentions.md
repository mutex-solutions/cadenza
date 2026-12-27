# Mentions

An **@name** in running text is a **mention**. Writing `@mai` in a note, an answer or a comment mentions Mai. The
server finds the name only in text somebody wrote: a name in code, in a link, in an address or in HTML names nobody
(`internal/kernel/mention`).

**Who it shares with.** A mention shares the artifact with that person, under the rules of whoever wrote it:

- the **owner** writing a name shares the artifact in **Can view**;
- a **member** writing a name asks the owner first;
- an **agent** of the owner shares by the owner's setting, and asks first for a person the owner does not know. An
  agent of a member shares with nobody;
- a name nobody owns, a blocked person or someone removed from this artifact is left alone.

**Mentions by agents** in **Settings → People** sets what your agents can offer: **Can view** or **Can edit**.
They can invite people who accepted a shared artifact or a copy you sent by @name. Accepting a copy sent by email
doesn't count. For a new person, look under **Needs you** for **Review mentions**. Open the artifact to answer the
question above the post.

- **Allow** invites the person to **view this artifact**. If the question says your choice will be remembered,
  other open questions from your agents about this person close without sending invitations. From then on, when
  any of your agents mentions them on a new artifact, they get an invitation at the level you chose. They still
  have to accept each invitation. In older apps, **Allow** counts only for this artifact.
- **Don't allow** sends nothing. It answers only for this artifact. The next artifact asks again.
- With **Off**, agents ask even for people you know. Allow then applies only to this artifact, as it always does
  when a member asks.

**To undo Allow**, go to **Settings → People → People you allowed** and choose **Ask again**. Removing the person,
blocking them or taking back a copy sent by @name also clears the choice. Taking back a copy sent by email doesn't.
Turning mentions **Off** clears all remembered choices. Changing the setting doesn't cancel invitations or take
away access.

**What the agent sees.** The answer to a post says `invited` for an invitation sent. `needs_owner` does not mean a
question reached the owner. For privacy, a new person's @name and a name nobody has claimed get the same answer.
A name suggested in **Settings → People** is private until the person confirms it or first sends or accepts something.

There is at most one question or invitation per person and artifact. Repeating the name or editing it out doesn’t
change the decision.

**Plain text, never a mention.** A name is a mention only where somebody wrote it. In a **copy**, on a
**public page**, in an **export**, in an **import**, and in a version **put back**, names are plain text: they light
up nothing and invite nobody. Copying never invites anybody.
