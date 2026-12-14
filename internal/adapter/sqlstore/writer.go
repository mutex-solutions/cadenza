package sqlstore

import "github.com/mutex-solutions/cadenza/internal/kernel"

// OtherWriterError is returned by ClaimWriter when another server already
// writes to the database. Live events are ordered in one process (see
// eventlog.Bus), so two servers on one database would deliver changes out of
// order or skip them.
func OtherWriterError() error {
	return kernel.Conflict("another Cadenza server is using this database; only one may run at a time").
		WithFix("stop the other server first; when deploying a new version, stop the old process before starting the new one")
}
