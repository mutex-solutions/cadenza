package sharingdomain

import "time"

// Who a copy is for. The same values as the contract's.
const (
	AudiencePublic = "public" // anyone with the link (R26)
	AudiencePerson = "person" // one person, who can be taken back from (R37–R38)
)

// How a copy follows its original (R28).
const (
	SyncManual = "manual" // changes only when the sender presses Update copy
	SyncAuto   = "auto"   // the sender's server pushes each new version itself
)

// What the sender sees of a copy (R72): never a decline or a block.
const (
	CopyPublic  = "public"  // a public copy on a host
	CopySent    = "sent"    // sent to someone who always accepts from you, or through a share host
	CopyPending = "pending" // sent to someone who hasn't accepted you: it shows only once they accept; a decline looks the same
	CopyOpened  = "opened"  // a contact opened it
	CopyInvited = "invited" // no account yet: an invite went out (R40)
	CopyRemoved = "removed" // removed from the host, or taken back
)

// Where a copy stands for its recipient (R60–R61).
const (
	ShareRequest  = "request"  // from someone not accepted yet: no content, no title
	ShareAccepted = "accepted" // in Shared with you
	ShareDeclined = "declined" // removed; the sender isn't told
	ShareBlocked  = "blocked"  // the sender is blocked; removed and stopped
)

// A recipient's answers to a share request (R61).
const (
	ShareAcceptOnce   = "once"    // Accept this time
	ShareAcceptAlways = "always"  // Always accept from this person: they become a contact
	ShareDecline      = "decline" // Decline
	ShareBlock        = "block"   // Block and report
)

// Who may send to a person (R63).
const (
	SendersApprove  = "approve"  // anyone, after the person accepts (the default)
	SendersContacts = "contacts" // only people the person always accepts
	SendersNobody   = "nobody"   // nobody
)

// What an agent's share did (R29, R41).
const (
	SharePublished = "published" // its own work, on a host that lets agents publish
	ShareWaiting   = "waiting"   // the owner must OK it in the app first
)

// The owner's answers to an agent's publish request.
const (
	PublishAllow = "allow"
	PublishDeny  = "deny"
)

// Where an agent's publish request goes.
const (
	DestHost   = "host"
	DestPerson = "person"
)

// Statuses of a publish request.
const (
	RequestOpen       = "open"
	RequestPublishing = "publishing" // claimed by an allow; the copy is going out
	RequestAllowed    = "allowed"
	RequestDenied     = "denied"
)

// Limits (R73).
const (
	SendsPerHour  = 60 // copies one account sends to people in an hour
	InvitesPerDay = 20 // invites one account sends in a day
	InviteDays    = 14 // how long an invite stays open
)

// InviteTTL is how long an invite stays open (R40).
const InviteTTL = InviteDays * 24 * time.Hour

// Events sharing appends to the log that never notify. The ones that do
// (copy.shared, copy.published, publish.requested) are in eventlogdomain.
const (
	EventCopyChanged    = "copy.changed"    // a copy the owner sent was published, updated or removed
	EventShareRequested = "share.requested" // someone new sent something: it never pushes (R62)
	EventShareDecided   = "share.decided"   // the owner answered a share request or undid it
	EventPublishDecided = "publish.decided" // the owner answered it
	EventCopyTakenBack  = "copy.taken_back" // the sender took back a copy the person had in Shared with you
)
