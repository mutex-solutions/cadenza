package sqlstore

import (
	"errors"
	"fmt"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// ErrOtherWriter is the cause inside OtherWriterError, so a caller can tell a
// held writer lock from other conflicts and wait for it.
var ErrOtherWriter = errors.New("the database writer lock is held by another session")

// OtherWriterError is returned by ClaimWriter when another server already
// writes to the database. Live events are ordered in one process (see
// eventlog.Bus), so two servers on one database would deliver changes out of
// order or skip them.
func OtherWriterError() error {
	return otherWriter("", ErrOtherWriter)
}

// OtherWriterHeldBy is OtherWriterError naming the session that holds the
// lock (holder describes it) and, when pid is not 0, the last-resort command
// that ends it.
func OtherWriterHeldBy(holder string, pid int32) error {
	fix := ""
	if pid != 0 {
		fix = fmt.Sprintf("; if no other server runs, the holder is a dead server's session that Postgres ends within about"+
			" two minutes; as a last resort end it with: SELECT pg_terminate_backend(%d)", pid)
	}
	return otherWriter(fix, fmt.Errorf("%w: %s", ErrOtherWriter, holder))
}

func otherWriter(fix string, cause error) error {
	e := kernel.Conflict("another Cadenza server is using this database; only one may run at a time").
		WithFix("stop the other server first; when deploying a new version, stop the old process before starting the new one%s", fix)
	e.Err = cause
	return e
}
