# Upgrade rehearsal

What happens to a used server when it is replaced by the code of a commit. No real server and no real data are used.

```sh
scripts/upgrade-rehearsal.sh <commit>                          # everything, SQLite and Postgres at the same time
REHEARSAL_ARTIFACTS=200 scripts/upgrade-rehearsal.sh <commit>  # a small one, for work on the rehearsal itself

# From every release people may still run, and from one that is not out yet, built from its branch:
REHEARSAL_FROM="v0.3.5 v0.3.6 v0.3.7=v037/part8" scripts/upgrade-rehearsal.sh <commit>
```

It needs Docker, Go, pnpm and Node. It ends with an error when a report has a problem.

| Variable | Default | |
|---|---|---|
| `REHEARSAL_FROM` | the last release | which releases the upgrade starts from, one after the other; the script needs their sums, or `<release>=<commit>` to build one |
| `REHEARSAL_ENGINES` | `postgres sqlite` | which databases |
| `REHEARSAL_ARTIFACTS` | `5000` | how many artifacts, on top of the mock world |
| `REHEARSAL_BROWSER` | `on` | `off` leaves out the old web app in open tabs |
| `REHEARSAL_ONLY_KILLS` | | `1` leaves out everything but filling, the undisturbed upgrade and step 8 |
| `REHEARSAL_DIR` | a folder under `~/.cache/cadenza-build/rehearsal` | where the two reports go |
| `CADENZA_WORK` | `~/.cache/cadenza-build` | where downloads, builds and reports are kept |
| `TMPDIR` | `CADENZA_WORK` | where the data is while it runs; `/dev/shm/…` keeps a busy disk out of it |

## What it does

1. Downloads the released server and CLI and checks their SHA-256 sums, which are in the script.
2. Fills the released server through its API and CLI: the [mock world](../mockdata/README.md), then more people, computers,
   agent sessions, artifacts with files, pages and templates, canvases, drafts, questions, answers, public links, copies,
   reports, passkeys and phones. Somebody blocked a person, and some links were killed before their answer came back.
   Each person also has a canvas in every state of `notes.go`: never published, with unsent changes, with two drafts, that
   an agent may edit, with a copy or link that does or doesn't keep up to date, archived, Only you.
3. Waits until the old server has told people about all of it: what a stop leaves untold, the next server tells, and that is
   no difference the upgrade makes. Writes down what every person, every agent and a stranger sees, also what they are refused.
4. Replaces the server while three tabs of the old web app and three old `cadenza wait` stay open.
   On SQLite the old server leaves the words of 150 artifacts out of the search index, marked as waiting, as a stop at a bad
   moment does. The new one must find them from its first answer on, and write them.
5. Looks again and compares. Then goes on with everything that was left half done, with the old CLI and the new one.
   In the canvases a third of the people write with an app of today, which saves by itself, a third with the old release's
   own editor code, and a third do nothing. At the end every text ever saved must be in a version or a draft, and unsent
   words must have been read by nobody else.
6. Upgrades a second copy that nobody uses and compares every row and file, and on SQLite the words of every row of the search index.
7. Measures the start and the disk it needs. Kills the server five times while it reads the older artifacts for search and
   compares the end with an undisturbed upgrade; then has people search, write and delete while it reads.
8. Kills the server inside each migration, at its first change and with everything done, just after each, and at 24
   moments spread over the first start, and starts it again. The first change is the first change of a table's shape on
   PostgreSQL and the first row written on SQLite; a migration without one says so. When search has read everything, the
   database must be exactly that of the undisturbed upgrade: every row, column, index and trigger, and the words in
   SQLite's search index, with nothing doubled. A next start that ends by itself is a problem; the server is then started
   once more, and the report says if that one finished.
9. Starts the old release on a copy of the upgraded database: it must refuse when the upgrade ran a migration, and start when it
   ran none. Then goes back with the commands an operator uses: `open-links save`, `restore --force` with the old release, `open-links check` and
   `close`, all before the server starts. A copy that is started without the closing shows what is missing then and which
   links would be open. A second backup includes two people and two links on a shared artifact. One person leaves and one
   link is switched off. Only those two close after restoring it. Going back to the old backup loses the other two.
   It checks that a link removed and a page taken down after the backup answer 404 while the others open.

A second server, which holds pages for the first one, stays on the old release while the first is upgraded and follows
later: its pages must open all the time, and what an older server can't do must be refused before anything is made.

Which migrations there are is read from the database, so a new one needs no change here, and a change that only adds a
migration, a table or a field runs with the same command.

With `REHEARSAL_ONLY_KILLS=1` every table nothing filled gets rows first, up to 200. They are made from the old release's own
schema: columns, foreign keys and `CHECK`s are read from the database (`shape.go`), so a table of a later release needs no
change here. The old release then runs until it has done what it does with them by itself. A table that accepts no made
row, or whose rows the old release removes, is named as a problem with the reason.

## Manual test: one library through several releases

`REHEARSAL_FROM` tests each starting release against the same commit. To test changes that accumulate, use one
throwaway installation for the whole chain. Repeat with the downloaded server and the Docker image, each on SQLite
and PostgreSQL 18. Use only published versions. Keep the address, database, data folder and server key (if set) the same.

1. On the oldest release, set up the owner, sign in on a phone and pair the CLI. Keep its configuration and session.
2. With each release's CLI, post a new Markdown file and a picture together. Ask a question about the post.
   Answer some and leave others open. Open the post in that release's web app. Record the IDs, text, question state,
   answers and the hash of the picture **as served**: the CLI may have converted it.
3. Run that release's `cadenza-server backup <file>` while it serves. Keep a separate archive and list of expected
   contents for each release. Stop the server. Start the next release and time it to the first `200` from `/healthz`.
   Record warnings and when search finishes reading old artifacts. Before adding anything, compare the library with
   the list, download the pictures again and try the old phone and `cadenza list` without pairing again. Repeat from 2.
4. Separately, start over at the oldest release and go straight to the last. Make the same checks and post again.
5. With the last release's `cadenza-server restore <file>`, restore each archive into its own empty database and data
   folder on the same engine. Supply the matching key separately if needed. Start the last release in isolation.
   Check against the list from **that backup**, including that later posts are absent. Open a restored post in the
   browser. A successful restore command alone doesn't check that the server can start or serve the files.

## When it finds a difference

Every difference is a problem unless a rule in `rules.go` says why it is right. Add one only for what the changelog
announces, as narrow as it can be, with the release that made the change in `by`: it then holds only for upgrades from
an earlier release. A field that old servers did not send is listed and is no problem.

## When a server did not stop

The report names the program and a file `did-not-stop-….log` beside it, with what each goroutine was doing. One that
waits in an `fsync` while SQLite closes has a slow disk: run it again with `TMPDIR=/dev/shm/…`. Anything else is a
server that hangs.

## For the next release

Add its sums from `checksums.txt` at the top of `scripts/upgrade-rehearsal.sh` and make it the default of `release`. The
rules stay: their `by` ends them.
