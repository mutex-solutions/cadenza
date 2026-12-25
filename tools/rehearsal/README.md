# Upgrade rehearsal

What happens to a used server when it is replaced by the code of a commit. No real server and no real data are used.

```sh
scripts/upgrade-rehearsal.sh <commit>                          # everything, SQLite and Postgres at the same time
REHEARSAL_ARTIFACTS=200 scripts/upgrade-rehearsal.sh <commit>  # a small one, for work on the rehearsal itself
```

It needs Docker, Go, pnpm and Node. It ends with an error when a report has a problem.

| Variable | Default | |
|---|---|---|
| `REHEARSAL_ENGINES` | `postgres sqlite` | which databases |
| `REHEARSAL_ARTIFACTS` | `5000` | how many artifacts, on top of the mock world |
| `REHEARSAL_BROWSER` | `on` | `off` leaves out the old web app in open tabs |
| `REHEARSAL_DIR` | a folder under `~/.cache/cadenza-build/rehearsal` | where the two reports go |
| `CADENZA_WORK` | `~/.cache/cadenza-build` | where the data is while it runs; `/dev/shm/…` keeps a busy disk out of it |

## What it does

1. Downloads the released server and CLI and checks their SHA-256 sums, which are in the script.
2. Fills the released server through its API and CLI: the [mock world](../mockdata/README.md), then more people, computers,
   agent sessions, artifacts, canvases, drafts, questions, answers, public links, copies, reports, passkeys and phones.
3. Writes down what every person, every agent and a stranger sees, also what they are refused.
4. Replaces the server while three tabs of the old web app and an old `cadenza wait` stay open.
5. Looks again and compares. Then goes on with everything that was left half done, with the old CLI and the new one.
6. Upgrades a second copy that nobody uses and compares every row and file.
7. Measures the start, then kills the server inside each migration and starts it again.
8. Goes back: the old release on the backup from before, and what is missing then.

Which migrations there are is read from the database, so a new one needs no change here.

## When it finds a difference

Every difference is a problem unless a rule in `rules.go` says why it is right. Add one only for what the changelog
announces, as narrow as it can be. A field that old servers did not send is listed and is no problem.

## When a server did not stop

The report names the program and a file `did-not-stop-….log` beside it, with what each goroutine was doing. One that
waits in an `fsync` while SQLite closes has a slow disk: run it again with `CADENZA_WORK=/dev/shm/…`. Anything else is a
server that hangs.

## For the next release

Set `release` and the sums at the top of `scripts/upgrade-rehearsal.sh`, and empty the rules that spoke of the last upgrade.
