package sqlstore

import "github.com/mutex-solutions/cadenza/internal/kernel"

// RestoreUnfinishedError is what opening or backing up a database answers
// while a restore into it is not finished: rows or stored files may be
// missing. Each engine's Restore leaves a mark with the database from its
// first change until everything is in place.
func RestoreUnfinishedError() error {
	return kernel.Conflict("a restore into this server is not finished, so its database and files may not be complete").
		WithFix("if no restore is running, run it again: cadenza-server restore <backup file> --force")
}
