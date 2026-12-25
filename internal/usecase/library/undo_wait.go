package library

import (
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// DeletedRead is how long a held wait looks again while its reads say that
// the artifact is deleted: often enough to see one that came back and went.
const DeletedRead = time.Second

// DeleteWatch follows the reads of one held wait. The owner can undo a delete
// at once, so the wait believes it only after sharingdomain.UndoWindow.
type DeleteWatch struct{ since time.Time }

// Undoable reports whether err, what the read at now said, is that the owner
// deleted the artifact and may still undo it: read again, from scratch.
func (w *DeleteWatch) Undoable(err error, now time.Time) bool {
	if !kernel.HasReason(err, kernel.ReasonDeleted) {
		w.since = time.Time{}
		return false
	}
	if w.since.IsZero() {
		w.since = now
	}
	return now.Sub(w.since) < sharingdomain.UndoWindow
}
