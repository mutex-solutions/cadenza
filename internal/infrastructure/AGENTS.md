# internal/infrastructure

The outbound adapters: they implement the ports the use cases declare. The files at this level only wire
them: `provider.go` is the wire set, `settings.go` what they need from the configuration, and one file per
part (`store.go`, `repositories.go`, `blobs.go`, `push.go`, `mail.go`, `signin.go`, `secrets.go`, `events.go`).

| Package | What it does |
|---|---|
| `persistence/sqlstore` | SQL storage: schema and migrations, the `sqlite` engine, the `postgres` engine generated from it, and `storetest`, the conformance suite both pass |
| `blob/diskblob`, `blob/s3` | File storage on disk (trial mode, with signed links) or S3 |
| `push/webpush`, `push/expopush`, `push/fcm` | Push providers |
| `mail/smtpmail` | Email over SMTP |
| `mail/reportmail` | Emails the owner and admins when a report arrives (`legal.Notifier`) |
| `hostclient` | Calls share hosts' `incoming-*` API with a host key, on public addresses only (`internal/pkg/safedial`) |
| `oidc`, `webauthn` | SSO and passkeys for signing in |
| `markdown` | Markdown rendering |
| `discovery`, `discovery/transport` | LAN discovery: UDP multicast protocol and announcer ([docs/maintainers/lan-discovery.md](../../docs/maintainers/lan-discovery.md), package `AGENTS.md`) |
| `backup` | `cadenza-server backup` and `restore` |

## Rules here

- SQL lives only in `persistence/sqlstore`, in the file for its aggregate. Queries are in `queries/`; sqlc
  writes `sqlite/db` and `postgres/db`.
- Edit `sqlite/*.go`, never `postgres/*.go` with a "Code generated" header: `scripts/gen-postgres-repo.sh`
  (run by `make gen`) copies them. Files without that header (opening, the dialect, backup, statistics) are written by hand per engine.
- A new store method gets a `storetest` case, so both engines are checked the same way.
- Migrations are numbered and forward-only, tested from the previous release's schema.

## Commands

```sh
make gen                                   # sqlc, the Postgres copies, wiring
go test ./internal/infrastructure/...      # SQLite and fakes only
make test-postgres CADENZA_TEST_POSTGRES='postgres://postgres:cadenza@localhost:5432/cadenza?sslmode=disable'
```
