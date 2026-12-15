package sharing

import (
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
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

// NewSent records a copy of version v just sent.
func NewSent(owner kernel.OwnerID, artifactID, title, audience string, v int, sync bool, now time.Time) *Sent {
	s := &Sent{ID: kernel.NewID("sc"), Owner: owner, ArtifactID: artifactID, Title: title, Audience: audience, Version: v,
		Sync: spec.SyncManual, CreatedAt: now, UpdatedAt: now}
	s.SetSync(sync)
	return s
}

// SetSync turns Keep in sync on or off (R28).
func (s *Sent) SetSync(on bool) {
	s.Sync = spec.SyncManual
	if on {
		s.Sync = spec.SyncAuto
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
	return !s.Removed() && s.Sync == spec.SyncAuto && latest > s.Version
}

// Seen is what a sender may learn of a copy sent to a person here (R72).
type Seen struct {
	Invited bool // an invite is open: the person has no account yet
	Opened  bool // they opened it
	Contact bool // they always accept from the sender
}

// State is what the sender sees: never a decline or a block, and "Opened"
// only from someone who always accepts from them (R72).
func (s *Sent) State(seen Seen) string {
	switch {
	case s.Removed():
		return spec.CopyRemoved
	case s.Audience == spec.AudiencePublic:
		return spec.CopyPublic
	case seen.Invited:
		return spec.CopyInvited
	case seen.Opened && seen.Contact:
		return spec.CopyOpened
	}
	return spec.CopySent
}

// Wire is the copy as the apps show it, with latest the original's version.
func (s *Sent) Wire(host string, latest int, seen Seen) spec.SentCopy {
	behind := 0
	if latest > s.Version && !s.Removed() {
		behind = latest - s.Version
	}
	return spec.SentCopy{ID: s.ID, ArtifactID: s.ArtifactID, Title: s.Title, Audience: s.Audience, HostID: s.HostID, Host: host,
		Link: s.Link, To: s.To, Version: s.Version, Behind: behind, Sync: s.Sync, State: s.State(seen), SentBy: s.SentBy,
		CreatedAt: kernel.Millis(s.CreatedAt), UpdatedAt: kernel.Millis(s.UpdatedAt)}
}
