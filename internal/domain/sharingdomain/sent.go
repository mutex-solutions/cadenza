package sharingdomain

import (
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Sent is what the original's server keeps of a copy it sent out: a
// reference, never the copy (R27). The copy is on a host (HostID and
// RemoteID) or held here for a person (CopyID).
type Sent struct {
	ID         string
	Owner      kernel.OwnerID
	ArtifactID string
	Title      string
	Audience   string
	HostID     string
	RemoteID   string
	CopyID     string
	Link       string
	// To is the person as the sender typed them: @handle or email.
	To string
	// Recipient is the person's account here, once known.
	Recipient kernel.OwnerID
	Version   int
	Sync      string
	SentBy    string
	CreatedAt time.Time
	UpdatedAt time.Time
	RemovedAt *time.Time
}

// Original is the version of an owner's artifact a copy was made from.
type Original struct {
	Owner      kernel.OwnerID
	ArtifactID string
	Title      string
	Version    int
}

// NewSent records a copy of o just sent to audience.
func NewSent(o Original, audience string, sync bool, now time.Time) *Sent {
	s := &Sent{ID: kernel.NewID("sc"), Owner: o.Owner, ArtifactID: o.ArtifactID, Title: o.Title, Audience: audience, Version: o.Version,
		Sync: SyncManual, CreatedAt: now, UpdatedAt: now}
	s.SetSync(sync)
	return s
}

// SetSync turns Keep in sync on or off (R28).
func (s *Sent) SetSync(on bool) {
	s.Sync = SyncManual
	if on {
		s.Sync = SyncAuto
	}
}

// Updated records that the copy now holds version v.
func (s *Sent) Updated(v int, title string, now time.Time) {
	s.Version, s.Title, s.UpdatedAt = v, title, now
}

// Remove records that the copy was removed or taken back.
func (s *Sent) Remove(now time.Time) {
	if s.RemovedAt == nil {
		s.RemovedAt = &now
		s.UpdatedAt = now
	}
}

// Removed reports whether the copy was removed.
func (s *Sent) Removed() bool { return s.RemovedAt != nil }

// Due reports whether Keep in sync must push a newer version.
func (s *Sent) Due(latest int) bool {
	return !s.Removed() && s.Sync == SyncAuto && latest > s.Version
}

// Behind is how many versions the copy is behind latest.
func (s *Sent) Behind(latest int) int {
	if latest > s.Version && !s.Removed() {
		return latest - s.Version
	}
	return 0
}

// Seen is what a sender may learn of a copy sent to a person here (R72).
type Seen struct {
	Invited bool // an invite is open: the person has no account yet
	Opened  bool // they opened it
	Contact bool // they always accept from the sender
	// Pending is a copy held here for someone who doesn't always accept
	// from the sender: it arrived as a request. It stays set whether they
	// accept this once, decline or block, so the sender never learns which.
	Pending bool
}

// State is what the sender sees: never a decline or a block, "Opened" only
// from someone who always accepts from them, and "Pending" for anyone else
// (R72).
func (s *Sent) State(seen Seen) string {
	switch {
	case s.Removed():
		return CopyRemoved
	case s.Audience == AudiencePublic:
		return CopyPublic
	case seen.Invited:
		return CopyInvited
	case seen.Opened && seen.Contact:
		return CopyOpened
	case seen.Pending:
		return CopyPending
	}
	return CopySent
}
