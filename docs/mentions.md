# Mentions

An **@name** in running text is a **mention**. Writing `@mai` in a note, an answer or a comment mentions Mai. The
server finds the name only in text somebody wrote: a name in code, in a link, in an address or in HTML names nobody
(`internal/kernel/mention`).

**Who it shares with.** A mention shares the artifact with that person, under the rules of whoever wrote it:

- the **owner** writing a name shares the artifact in **Can view**;
- a **member** writing a name asks the owner first;
- an **agent** of the owner shares by the owner's setting, and asks first for a person the owner does not know. An
  agent of a member shares with nobody;
- a name nobody owns, or a removed or blocked person, is left alone.

The owner's setting is **Mentions by agents** in Settings → People: **Off**, **Can view** or **Can edit**. With Off,
agents need permission even for people the owner knows.

**Where to answer.** Open the artifact. The question appears above the post, sometimes a moment after the agent
posts. **Allow** invites that person to view this artifact. **Don't allow** sends nothing. Neither choice answers a
question on another artifact.

**What the agent sees.** The answer to a post says `invited` for an invitation sent. `needs_owner` does not mean a
question reached the owner. For privacy, a new person's @name and a name nobody has claimed get the same answer.
A name suggested in **Settings → People** is private until the person confirms it or first sends or accepts something.

A **known** person is one who accepted something from the owner before. Each name is one invitation or question per
person and artifact: writing it again changes nothing, and editing it out changes nothing.

**Plain text, never a mention.** A name is a mention only where somebody wrote it. In a **copy**, on a
**public page**, in an **export**, in an **import**, and in a version **put back**, names are plain text: they light
up nothing and invite nobody. Copying never invites anybody.
