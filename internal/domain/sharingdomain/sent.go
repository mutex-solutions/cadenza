package sharingdomain

import (
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Sent is what the original's server keeps of a copy it sent out: a
// reference, never the copy. The copy is on a host (HostID and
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
	// SyncSet: the owner chose whether the copy keeps up to date, so no
	// agent changes that.
	SyncSet bool
	// SyncPaused: other people could edit the original since the copy was
	// made, so Keep up to date is off until the owner turns it on.
	SyncPaused bool
	// SentBy is the agent that made or asked for the copy, on the computer
	// MachineID. Only the owner ever sees either.
	SentBy    string
	MachineID string
	// TakenDown is what the source last said of a copy it holds: an
	// admin there took it down after a report.
	TakenDown bool
	// Name is what the owner calls a public page. Nobody else sees it.
	Name string
	// Page is the end and the switch of a public page, as its host has them.
	Page Page
	// Pressed says while the page is made that its id names a press of
	// Publish: asked again it is this page, and no other press goes on with it.
	Pressed   bool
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

// SetSync turns Keep up to date on or off, and ends a pause.
func (s *Sent) SetSync(on bool) {
	s.Sync, s.SyncPaused = SyncManual, false
	if on {
		s.Sync = SyncAuto
	}
}

// PauseSync stops Keep up to date because somebody else can edit the original.
func (s *Sent) PauseSync() { s.Sync, s.SyncPaused = SyncManual, true }

// PublicOn reports whether the copy is a public link on a host.
func (s *Sent) PublicOn(hostID string) bool {
	return s.Audience == AudiencePublic && s.HostID == hostID
}

// ByAgent reports whether an agent made or asked for the copy.
func (s *Sent) ByAgent() bool { return s.SentBy != "" }

// Shows reports whether the copy already is what an agent asks for: it holds
// version, or will soon, and it keeps up to date if that is asked.
func (s *Sent) Shows(version int, sync bool) bool {
	return s.Sync == SyncAuto || !sync && s.Version >= version
}

// Updated records that the copy now holds version v.
func (s *Sent) Updated(v int, title string, now time.Time) {
	s.Version, s.Title, s.UpdatedAt = v, title, now
}

// Renamed records the @handle a source says the person has now, of a copy
// that was sent by handle.
func (s *Sent) Renamed(to string) {
	if h, err := HandleOf(to); err == nil && !ByEmail(s.To) {
		s.To = "@" + h
	}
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

// Unfinished reports whether the copy was sent to a source whose answer
// never arrived: it may be there or not, until it is sent again or removed.
func (s *Sent) Unfinished() bool { return s.HostID != "" && s.RemoteID == "" && !s.Removed() }

// Due reports whether Keep up to date must push a newer version.
func (s *Sent) Due(latest int) bool {
	return !s.Removed() && !s.Unfinished() && s.Sync == SyncAuto && latest > s.Version
}

// Behind is how many versions the copy is behind latest.
func (s *Sent) Behind(latest int) int {
	if latest > s.Version && !s.Removed() {
		return latest - s.Version
	}
	return 0
}

// Seen is what a sender may learn of a copy sent to a person here.
type Seen struct {
	Opened bool // they opened it while they always accepted from the sender
	// Pending is a copy held here that arrived as a request. It stays set
	// whether they accept this once, decline or block, so the sender never
	// learns which; only Always accept ends it, for good.
	Pending bool
}

// State is what the sender sees: never a decline or a block, "Opened" only
// from someone who always accepted from them, and "Pending" for anyone else.
// A copy to an email address is "Invited" until then, whoever has the address.
func (s *Sent) State(seen Seen) string {
	switch {
	case s.Removed():
		return CopyRemoved
	case s.Unfinished():
		return CopyUnconfirmed
	case s.TakenDown:
		return CopyTakenDown
	case s.Audience == AudiencePublic:
		return CopyPublic
	case ByEmail(s.To) && (seen.Pending || !seen.Opened):
		return CopyInvited
	case seen.Pending:
		return CopyPending
	case seen.Opened:
		return CopyOpened
	}
	return CopySent
}
