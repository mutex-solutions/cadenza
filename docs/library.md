# The library API

`GET /v1/library` is the owner's library a page at a time, with the filter
line, search and counts the apps show (ADR-0010, plan §5.1, R83–R91). Its
types are `spec.LibraryQuery` and `spec.LibraryPage`; the web gets them in
`api.gen.ts` (`EndpointQueries["library"]`, `LibraryPage`).

## Pages

- Newest change first: `updated_at`, then `id`, both descending. 50 rows by
  default, `limit` up to 200.
- `next` is an opaque cursor: the last row's `(updated_at, id)`. The next page
  is every row strictly after it, so no row shows on two pages and no row
  that stayed put is skipped, however many artifacts arrive meanwhile.
- An artifact that changes while you scroll moves above the cursor: later
  pages do not repeat it. The first page's `as_of` is the event number it
  includes; follow the events after it (`/v1/events/stream`) to show what
  changed. A change may arrive both ways; apply it once, by id.
- The first page also carries `counts`; later pages are one read each, and a
  search adds one small read of the owner's names. Page and counts are
  separate statements: a change committed between them can show in one and
  not yet the other, until its event arrives.

## Filters

All optional, all must hold. They match the mock's filter line (R91):

| Parameter | Keeps |
|---|---|
| `need=1` | Needs you: an open question, or an agent's access request that is open and has not run out (requests expire lazily after 24 hours, so the read compares `expires_at` with now). Approvals and publish requests join as they arrive |
| `star=1` | Your stars (`POST`/`DELETE /v1/artifacts/{id}/star`) |
| `who=yours\|agents\|shared` | Who made it, from `threads.author` (`all` or empty: everyone) |
| `machine=<id>` | Where: one machine. Sources are per server, so the app picks the server |
| `session=<id>` | One agent session (the session heading's filter) |
| `also=public,readable,approved` | Has a public copy; agents can read it beyond the level because you said so (a grant, or a Who can read this rule for one machine or all agents; see below); you approved it |
| `archived=1` | Includes archived artifacts (left out otherwise) |
| `q=…` | Search, below |

From (a person) comes with sharing with people. Until then `who=shared` and
`also=public` match nothing: the facts they read (shares, copies) do not
exist yet. Each fact is one SQL expression in
`internal/infrastructure/persistence/sqlstore/library_sql.go` (or a method in
`library_facts_sql.go` when it needs arguments), so a new one changes the
filter, the row flags and the counts together.

`also=readable` is the explicit choices that let agents in, as R17 and
Review all permissions (R80) count them: any grant, and any rule other than
Follow the level and Only you. It does not work out whether a rule happens to
allow no more than the level already does (a machine rule for agents' work
at level 2 on that machine). That would make the filter change when the
level changes, and the review list shows such a rule too.

## Stars

`POST /v1/artifacts/{id}/star` stars an artifact and `DELETE` removes the
star. Both succeed also when nothing changed (starring twice is starring
once) and answer 404 for an artifact that is not yours. A star is a row in
`stars`, keyed by owner and artifact.

**Deleting an artifact must delete its stars** in the same transaction, for
every owner (#45). `stars` has no foreign key to `threads`, so neither
engine does it for you. A leftover star is not shown (pages and counts read
stars through `threads`), but it can never be removed through the API (the
artifact is gone) and it would come back if the id were restored.
`library.Service.Delete` does it (`Removal.RemoveStars`).

## Your uploads and canvases

Your own artifacts are threads with `author = owner` and `kind` `upload` or
`canvas` (ADR-0002), so the library, the viewer and the permission check
treat them like agents' work. They have no machine or session: their
group is Yours, and `who=yours` keeps them.

- **Versions.** Each publish adds a post, numbered as the version
  (`posts` on the row). An upload is published at once as version 1
  (`POST /v1/artifacts/uploads`). A canvas body is the post's Markdown;
  files attached inside it are written `![name](file:<sha256>)` and are the
  post's attachments. Agents read only the latest version; the owner's
  thread view keeps every one. So only the latest version's files count
  for an agent's download link or attachment: a file a later version
  dropped closes with it. An upload's `retry_id` is kept per owner and
  checked inside its transaction: a double submit returns the first
  upload, and a repeat after its delete is "not found".
- **Drafts** (`/v1/drafts`) live in their own table: a draft of a new
  canvas, or at most one per published canvas. No agent call reads the
  table, and a draft's files belong to no artifact until it is published,
  so no agent gets a link to them. Publishing a draft
  (`POST /v1/drafts/{id}/publish`) makes the next version and removes it.
  The list carries titles only; open one draft to get its content. An
  owner keeps at most `spec.MaxDrafts` (200) drafts, and the list holds
  all of them.
- **Rename** writes the title: SQLite's `threads_search_update` trigger and
  Postgres's expression index both follow it, so search finds the new name
  only.
- **Unpublish** sets `unpublished`: every agent then gets "not found", grants
  and rules included, until `publish` puts it back as it was. The agents'
  list (`GET /v1/artifacts`) leaves unpublished rows out in SQL: it fills
  200 visible rows, and a few unseen ones at the top would otherwise cost
  it a second page.
- **Delete** removes the artifact's `threads` row and records it in
  `deleted_artifacts` (owner, id, kind, when). With the row gone, no read
  needs a filter: pages and counts stay as cheap as before (a `status`
  check on every row cost the library about 10%), SQLite's delete trigger
  drops its search words, and the file check's join no longer finds it.
  The same transaction removes the stars, the grants, the rule and Hidden
  flag, the open access requests (closed as expired) and the draft, each
  with its event. Its posts, replies and files stay for deletion and
  retention (build step 4e, ADR-0017), which starts from
  `deleted_artifacts`. Agents' work is not deleted through this call yet.
- **One change at a time.** Every change the owner makes to an artifact
  (mark read, status, rename, publish and unpublish, delete, publishing or
  saving a draft, attaching it, a verdict) loads it with
  `GetThreadForUpdate`, which takes the row lock first. Postgres runs
  transactions side by side, so without it a change would write back
  what it read and undo another (an unpublish, a title, `next_seq`).
  Access requests, grants and rules lock the row too and refuse an
  artifact in `deleted_artifacts`, so nothing outlives a delete.

## Search

The query is split like the indexes split text: runs of letters and digits,
lowercased, at most 8 words. Every word must match, either

- the start of a word of the title or the block names (template names, slot
  names and file names the artifact's posts used), through the full-text
  index; or
- part of the name of the machine, the agent or the repo, ignoring case in
  any language ("münchen" finds `VM-MÜNCHEN`). These are matched in Go:
  one small read lists the owner's machines, agents and repos, and the page
  and counts then filter by the matching ids. SQLite's `lower()` and `LIKE`
  fold only ASCII, so matching them in SQL would differ between engines.

| Engine | Index |
|---|---|
| SQLite | FTS5, `unicode61` tokenizer, prefix indexes for 2 and 3 characters, contentless with `detail=none` (it stores only which rows hold each word, the cheapest to write). Its rows are numbered by `threads.search_key` (from `search_keys`), not by `threads.rowid`, which `VACUUM` and backups may renumber |
| Postgres | GIN over `to_tsvector('simple', …)` of the same text with every run of non-alphanumerics made a space, queried with `'word':*` prefixes |

Why full text rather than trigrams: both engines then match the same thing
(word prefixes), Postgres needs no extension (`pg_trgm` is not available
everywhere), and SQLite's FTS5 ships in the driver. Trigrams would find the
middle of words but need three characters and differ between the engines.
Because names are matched where they live, handing a thread to another
session or renaming a machine rewrites nothing in the index.

Keeping it current costs the write path little: a post adds its block names
in Go (`sqlstore.AttachmentNames`, one read and usually no write, as most
posts repeat their thread's blocks). SQLite's triggers are kept small and
free of subqueries, because SQLite compiles a statement's triggers each time
it runs and every post updates its thread: one adds a new thread's index row,
one removes a deleted thread's, and one swaps the words when the title or
the block names change (a contentless index forgets a row given the exact
text it indexed, which the trigger has in `OLD`).

## Counts

`counts` covers the whole library, not just what was loaded: `total` and
`matching` ("5 of 23"), the Needs you and ★ chips (whole library), and each
group's heading. `machines` lists Group by Machine's groups in their fixed
order (R86): yours, machines as they were paired, shared with you;
`authors` lists Group by Author's. Each row also carries its group keys
(`groups.machine`, `groups.author`), so the app places it without
reshuffling.

The counts are one statement: a pass over the owner's rows in machine and
author order on an index that holds every column it reads
(`threads_owner_counts`, so the grouping needs no sort), plus, when a filter
is set, a pass over the matching rows only. That index leaves out
`updated_at`, so a post, which changes little else on its thread, does not
touch it; a separate small index walks one machine newest first.
