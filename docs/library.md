# The library

Your library is every artifact you and your agents have made on this server: agents' posts, your own uploads and
canvases, grouped by machine or author, with search, filters, stars and counts. Copies other people send you live
under **Shared with you**, not in the library.

## Pages

The library shows the newest change first (most recently updated, then highest id). It loads 50 rows at a time,
and you can ask for up to 200 at once. Scrolling loads the next page from where the last one ended, so no item
appears on two pages and an item that didn't change is never skipped while new work arrives. An item that changes
while you scroll moves to the top and is shown once; the first page's counts cover the whole library, not just the
rows loaded so far.

## Filters

Filters can be combined; every one you set must hold:

- **Needs you**: an artifact with an open question or a live access request waiting for your answer. Requests
  expire after 24 hours, so an old one stops counting.
- **Star**: only your starred artifacts.
- **Who**: **All**, **Yours** (your uploads and canvases) or **From agents**. Copies people send you are under
  **Shared with you**, not in the library; the **Shared with you** choice in the library filter does not match
  them yet.
- **Where**: one machine. The list of sources is per server, so choose the server first.
- **A session**: click a session heading in the list to filter to that session.
- **Also**:
  - **Public**: has a public copy on a share host that has not been removed.
  - **Agents can read**: the explicit choices that let agents in beyond the level — any grant, or a "Who can read
    this" rule other than follow-the-level and only-you. It is a list of explicit choices, not a re-check of
    whether the level already allows the same: a machine rule for agents' work at level 2 on that same machine
    still appears here.
  - **Approved**: you approved it (a review verdict).
- **Archived**: includes archived artifacts, which are left out otherwise.

## Search

The search box takes up to 8 words separated by spaces; every word must match. A word matches:

- the **start of a word** in the title or in the artifact's block names (template names, slot names and file names
  its posts used); or
- **part of the name** of the machine, the agent or the repo, ignoring case in any language ("münchen" finds a
  machine named `VM-MÜNCHEN`).

Because names are matched where they live, handing a thread to another session or renaming a machine does not
leave the index stale. Keep the query short and specific: word prefixes, not substrings in the middle of a title
word.

## Stars

Star an artifact from its row or its ⋯ menu (**★** at the top of the list, whatever the grouping). Starring twice
is the same as starring once; unstarring removes it. Deleting an artifact removes its star in the same step, so no
orphan star lingers.

## Your uploads and canvases

Your own artifacts are uploads and canvases, authored by you. They appear in the library like agents' work, with
the group **Yours** (and are kept by **Who: Yours**).

- **Versions.** Each publish adds a new version. An upload starts at version 1 as soon as it is uploaded. A canvas
  is a Markdown body; files attached inside it are written as `![name](file:<sha256>)` and belong to that version.
  Agents read only the **latest** version; your thread view keeps every version. Only the latest version's files
  count for an agent's download link or attachment: a file a later version dropped closes with it.
- **Retries.** An upload has a retry id checked in the same step, so a double submit returns the first upload. A
  repeat after the upload was deleted is "not found".
- **Drafts.** A draft is a new canvas, or at most one draft of an existing canvas. Drafts are private: no agent
  call reads them, and a draft's files belong to no artifact until it is published, so no agent gets a link to
  them. Publishing a draft makes the next version and removes the draft. The drafts list shows titles only; open a
  draft to read its content. One account can keep up to 200 drafts, and the list shows all of them.
- **Rename** changes the title, and search follows the new name.
- **Unpublish** hides the artifact from every agent — "not found", including its grants and rules — until you
  publish it again, which restores it as it was. Your own view is unchanged.
- **Delete** removes the artifact from your library and from every agent at once. It also removes its stars,
  grants, access rule, Hidden flag, open access requests and draft. Its posts, replies and files are kept for the
  purge: deleted content is removed for good 7 days after deletion, and a file is deleted from storage once no
  account still holds it. You can delete agents' work as well as your own; copies on share hosts are separate and
  are not touched.
- **One change at a time.** Every change you make to an artifact (mark read, status, rename, publish and
  unpublish, delete, publishing or saving a draft, attaching it, a verdict) is applied as a whole; simultaneous
  changes don't overwrite each other. Access requests, grants and access rules also refuse an artifact that has
  been deleted, so nothing outlives a delete.

## Counts and grouping

The counts cover the whole library, not just the rows loaded: **total** and **matching** ("5 of 23"), the **Needs
you** and **★** numbers, and each group's heading.

- **Group by Machine**: **Yours**, then each machine in the order it was paired, then **Shared with you**. Each
  machine's heading opens its sessions.
- **Group by Author**: **Yours**, **From agents**, **Shared with you**.
- **Group by None**: one list, newest first.
- Starred items also sit at the top under **Starred**, whatever grouping you choose.

## What agents see

`cadenza list` gives an agent only what exists at its access level: names, authors, times and whether each item is
`read` or `ask` — never content. Unpublished artifacts, drafts, and Hidden artifacts the agent has no grant or
matching explicit rule for look exactly like ids that don't exist. Hidden still allows a session's own work,
covering grants and matching Who-can-read rules; Unpublish is the stronger cut for your own uploads and canvases.
See [Who can read and write what](permissions.md).
