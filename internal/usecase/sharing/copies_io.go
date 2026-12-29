package sharing

import (
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// SentCopy is a copy the owner sent, as the apps show it.
type SentCopy struct {
	ID         string `json:"id"`
	ArtifactID string `json:"artifact_id"`
	Title      string `json:"title"`
	Audience   string `json:"audience"`
	HostID     string `json:"host_id,omitempty"`
	Host       string `json:"host,omitempty"`
	Link       string `json:"link,omitempty"`
	To         string `json:"to,omitempty"`
	Version    int    `json:"version"`
	Behind     int    `json:"behind"`
	Sync       string `json:"sync"`
	State      string `json:"state"`
	SentBy     string `json:"sent_by,omitempty"`
	MachineID  string `json:"machine_id,omitempty"`
	CreatedAt  int64  `json:"created_at"`
	UpdatedAt  int64  `json:"updated_at"`
	// WaitsUntil is when a copy of a canvas that keeps up to date takes the
	// latest text, unless the canvas changes again before; 0 when it doesn't wait.
	WaitsUntil int64 `json:"waits_until,omitempty"`
	// Name, EndsAt, Ended and Off are what the owner set on a public page.
	Name   string `json:"name,omitempty"`
	EndsAt int64  `json:"ends_at,omitempty"`
	Ended  bool   `json:"ended,omitempty"`
	Off    bool   `json:"off,omitempty"`
	// SyncPaused says that other people could edit the original since, so Keep
	// up to date is off until the owner turns it on again; Sync is "manual" then.
	SyncPaused bool `json:"sync_paused,omitempty"`
	// NoMail says, in the answer to a send, that its server sends no email.
	NoMail bool `json:"no_mail,omitempty"`
}

// SentCopyList is the copies of one artifact. Left is nil where nothing is
// sent to people here.
type SentCopyList struct {
	Copies []SentCopy `json:"copies"`
	Left   *SendsLeft `json:"left,omitempty"`
}

// SendsLeft is what an account may still send to people here: copies this
// hour, and invites today.
type SendsLeft struct {
	Copies  int `json:"copies"`
	Invites int `json:"invites"`
}

// PublishInput publishes a copy to a share host. Version is the published
// version (post seq) to freeze; 0 means the latest.
type PublishInput struct {
	HostID  string `json:"host_id"`
	Sync    bool   `json:"sync,omitempty"`
	Version int    `json:"version,omitempty"`
	// Name is only for the owner; EndsAt (Unix milliseconds) is 0 for never.
	Name   string `json:"name,omitempty"`
	EndsAt int64  `json:"ends_at,omitempty"`
	// EndsInDays goes before EndsAt: days from now, 0 for never.
	EndsInDays *int `json:"ends_in_days,omitempty"`
	// SendID names this publish: the same again returns the page it made.
	SendID string `json:"send_id,omitempty"`
}

// CopySetInput sets a public page; nil fields stay as they are.
type CopySetInput struct {
	On     *bool  `json:"on,omitempty"`
	EndsAt *int64 `json:"ends_at,omitempty"`
	// EndsInDays goes before EndsAt: days from now, 0 for never.
	EndsInDays *int    `json:"ends_in_days,omitempty"`
	Name       *string `json:"name,omitempty"`
}

// PageTellInput is who to tell about a public page.
type PageTellInput struct {
	To string `json:"to"`
	// As is SendInput.As.
	As string `json:"as,omitempty"`
}

// PageTold is what became of telling one person about a public page.
type PageTold struct {
	To     string `json:"to"`
	State  string `json:"state"`
	NoMail bool   `json:"no_mail,omitempty"`
	// person is who has the handle To, on this server only.
	person kernel.OwnerID
}

// SendInput sends a copy to a person, here or through a share host. Version
// is the published version (post seq) to freeze; 0 means the latest. The
// same send again with its SendID returns the copy the first one made.
type SendInput struct {
	To      string `json:"to"`
	HostID  string `json:"host_id,omitempty"`
	Sync    bool   `json:"sync,omitempty"`
	Version int    `json:"version,omitempty"`
	// As is the handle the app showed the sender.
	As     string `json:"as,omitempty"`
	SendID string `json:"send_id,omitempty"`
}

// CopyContent is the frozen version a copy holds: never who made it, a person
// or an agent. Its JSON is what servers send each other, so the tags are the
// contract's.
type CopyContent struct {
	Title   string           `json:"title"`
	Kind    string           `json:"kind"`
	Version int              `json:"version"`
	Summary string           `json:"summary,omitempty"`
	Post    library.PostView `json:"post"`
}

// CopyOrigin is where a copy came from.
type CopyOrigin struct {
	Source     string `json:"source"`
	ArtifactID string `json:"artifact_id"`
	Version    int    `json:"version"`
	At         int64  `json:"at"`
	// ByHandle is this server's note that another server sent the copy to a
	// person's handle, not to their email. It is stored, never sent.
	ByHandle bool `json:"by_handle,omitempty"`
}

// IncomingCopy is a copy another server sends with a host key.
type IncomingCopy struct {
	// ID is the sender's own id for the copy; a repeated one is answered
	// with the copy already held. Empty from a server that sends none.
	ID       string      `json:"id,omitempty"`
	Audience string      `json:"audience"`
	To       string      `json:"to,omitempty"`
	Content  CopyContent `json:"content"`
	Origin   CopyOrigin  `json:"origin"`
	// EndsAt is a public copy's end, only for a host that sets pages.
	EndsAt int64 `json:"ends_at,omitempty"`
	// EndsInDays goes before EndsAt: the host counts the days by its own clock.
	EndsInDays *int `json:"ends_in_days,omitempty"`
	// OnePerson: a copy by link that only the first who accepts it gets.
	OnePerson bool `json:"one_person,omitempty"`
	// As is SendInput.As, for the account of the host key.
	As string `json:"as,omitempty"`
}

// byHandle reports whether the copy is for a person named by their handle.
func (in IncomingCopy) byHandle() bool {
	return in.Audience == sharingdomain.AudiencePerson && !sharingdomain.ByEmail(in.To)
}

// IncomingCopySet sets a public copy on its host; nil fields stay.
type IncomingCopySet struct {
	On     *bool  `json:"on,omitempty"`
	EndsAt *int64 `json:"ends_at,omitempty"`
	// EndsInDays is IncomingCopy's.
	EndsInDays *int   `json:"ends_in_days,omitempty"`
	Renew      string `json:"renew,omitempty"`
}

// IncomingCopyOutput is the host's answer: the copy's id, link and state.
type IncomingCopyOutput struct {
	ID    string `json:"id"`
	Link  string `json:"link"`
	State string `json:"state"`
	// To is the @handle the person has now, of a copy sent by handle.
	To     string `json:"to,omitempty"`
	EndsAt int64  `json:"ends_at,omitempty"`
	OffAt  int64  `json:"off_at,omitempty"`
	NoMail bool   `json:"no_mail,omitempty"`
}
