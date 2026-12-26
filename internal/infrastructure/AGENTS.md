# internal/infrastructure

The outbound adapters: they implement the ports the use cases declare. The files at this level only wire
them: `provider.go` is the wire set, `settings.go` what they need from the configuration, and one file per
part (`store.go`, `repositories.go`, `blobs.go`, `push.go`, `mail.go`, `signin.go`, `secrets.go`, `events.go`).

| Package | What it does |
|---|---|
| `persistence/sqlstore` | SQL storage: schema and migrations, `store` (the code both engines share), the engines `sqlite` and `postgres`, and `storetest`, the conformance suite both pass |
| `blob/diskblob`, `blob/s3` | File storage on disk (trial mode, with signed links) or S3 |
| `push/webpush`, `push/expopush`, `push/fcm` | Push providers |
| `mail/smtpmail` | Email over SMTP |
| `mail/reportmail` | Emails the owner and admins when a report arrives (`legal.Notifier`) |
| `hostclient` | Calls share hosts' `incoming-*` API with a host key, on public addresses only (`internal/pkg/safedial`) |
| `oidc`, `webauthn` | SSO and passkeys for signing in |
| `markdown` | Markdown rendering |
| `discovery`, `discovery/transport` | LAN discovery: UDP multicast protocol and announcer ([docs/maintainers/lan-discovery.md](../../docs/maintainers/lan-discovery.md), package `AGENTS.md`) |
| `updatecheck` | The daily update check's request, signed with a key only releases have ([docs/update-check.md](../../docs/update-check.md)); `updatecheck/maskkey` runs in a release's build |
| `backup` | `cadenza-server backup` and `restore` |

## Rules here

- SQL lives only in `persistence/sqlstore`, in the file for its aggregate. Queries are in `queries/`; sqlc
  writes `store/db` from SQLite's schema, and `pgstatements` keeps Postgres's SQL for them in `postgres/statements.go`.
- `store/` is in the program once, for both engines; what differs is asked of the dialect or is in `sqlite/` and `postgres/`
  (opening, the writer claim, backup, statistics). A copy per engine took 3 MB. sqlc must write the same Go for both:
  `make gen` fails otherwise. What only SQLite has is hidden from sqlc in `sqlc/sqlite_only.sql`.
- A store with transactions embeds its port's `Repo`, never `*repo`: a wrapper per method took 1.5 MB.
- A new store method gets a `storetest` case, so both engines are checked the same way.
- Migrations are numbered and forward-only, tested from the previous release's schema. What SQL can't do the same
  way on both engines is a Go step that runs just before the file, in its transaction (`sqlstore/makewords.go`).
- A transaction that stores a use of a file calls `KeepFiles` right before it. A purge takes the same records with
  `ClaimFiles`, last and without waiting; it must take no lock on an artifact after that (`sqlstore/filelocks.go`).
  It forgets only the files `ClaimFiles` returned: one without a record can't be held, and may be stored right then.
- A purge searches the owner's content before its transaction, and in it only the artifacts added since
  (`sqlstore/filecontent.go`). Content that appears any other way than in a new artifact must call `KeepFiles`.
  The search reads text as it is written and as JSON decodes it, and keeps a file when in doubt. That is about keeping
  only: which files an agent may download comes from `artifact_files`, which leaves a template's data out.
- Locks are taken in one order: the account (`LockOwner`), the artifact, then its files. An account deletion also takes
  the artifacts before the files.
- Bytes are deleted only by `files.Dropper`, which marks the file in `pending_file_deletions` first. The mark goes only
  when storage confirms the delete; while it is there, no use trusts the file's record without looking for the bytes.
- Library search never asks the database what a letter is: `internal/pkg/searchtext` makes the words, and the store
  writes them (`title_words`, `block_words`) wherever it writes a title or block names. `make test-postgres` also
  runs the search tests on a database with the C locale, which it creates.

## Commands

```sh
make gen                                   # sqlc, Postgres's SQL, wiring
go test ./internal/infrastructure/...      # SQLite and fakes only
make test-postgres CADENZA_TEST_POSTGRES='postgres://postgres:cadenza@localhost:5432/cadenza?sslmode=disable'
```
