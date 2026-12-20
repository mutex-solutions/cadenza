// Package backup writes and restores a whole Cadenza server: the database
// and, in trial mode, the files on disk, in one .tar.gz with a manifest of
// versions and checksums. `cadenza-server backup` and `restore` drive it
// (https://mutex.solutions/docs/cadenza/self-host/backups-and-restore/).
//
// The database is copied inside one read transaction (SQLite VACUUM INTO,
// Postgres COPY of every table), so a backup of a running server is
// consistent. Files in S3 are not included: they are named by their hash and
// never change, so the bucket is backed up on its own.
package backup
