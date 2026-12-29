package sharing

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Sealer hides the address of a link in the database, so its owner can be
// shown it again. use names the row it belongs to.
type Sealer interface {
	Seal(text, use string) string
	Open(hidden, use string) (string, error)
}

// LinkRemote is a Remote that says who accepted a copy by its link, and takes
// it from one of them.
type LinkRemote interface {
	Readers(ctx context.Context, c Conn, id, after string) (CopyReaders, error)
	TakeOut(ctx context.Context, c Conn, id, person string) error
}

// DoorRepo stores the links of copies and who came in by them.
type DoorRepo interface {
	// GetCopyByToken finds a copy by the fingerprint of its link's token.
	GetCopyByToken(ctx context.Context, tokenHash string) (*Copy, error)
	// RenewDoor stores the new link of c in place of the one with the
	// fingerprint oldHash; nobody has used it. A NotFound error if the copy
	// was removed or renewed since it was read.
	RenewDoor(ctx context.Context, c *Copy, oldHash string) error
	// MoveReports has the reports about the page at the path from, and about
	// its files, name the path to.
	MoveReports(ctx context.Context, from, to string) error
	// UseDoor records who used a link for one person; false if somebody was first.
	UseDoor(ctx context.Context, c *Copy, by kernel.OwnerID, at time.Time) (bool, error)
	// AcceptCopy lets person in, again too when they had left; the time of the
	// first stays. False if the sender took them out.
	AcceptCopy(ctx context.Context, copyID string, person kernel.OwnerID, at time.Time) (bool, error)
	// ListCopyReaders lists who accepted a copy by its link and was not taken
	// out, first come first, after the cursor.
	ListCopyReaders(ctx context.Context, copyID string, after ReaderCursor, limit int) ([]AcceptedBy, error)
}

// AcceptedBy is one account that accepted a copy by its link, and when.
type AcceptedBy struct {
	Person sharingdomain.Profile
	At     time.Time
}

// ReaderCursor is the last row of a page of ListCopyReaders.
type ReaderCursor struct {
	AcceptedAt time.Time
	Person     kernel.OwnerID
}
