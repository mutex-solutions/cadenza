package sharingdomain

import (
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Who a copy is for. The same values as the contract's.
const (
	AudiencePublic = "public" // anyone with the link
	AudiencePerson = "person" // one person, who can be taken back from
	AudienceLink   = "link"   // whoever signs in and accepts it at its link
)

// How a copy follows its original.
const (
	SyncManual = "manual" // changes only when the sender presses Update copy
	SyncAuto   = "auto"   // the sender's server pushes each new version itself
)

// What the sender sees of a copy: never a decline or a block.
const (
	CopyPublic  = "public"  // a public copy on a host
	CopySent    = "sent"    // sent to someone who always accepts from you, or through a share host
	CopyPending = "pending" // sent to someone who hasn't accepted you: it shows only once they accept; a decline looks the same
	CopyOpened  = "opened"  // a contact opened it
	CopyInvited = "invited" // sent to an email address, whether or not it has an account
	CopyRemoved = "removed" // removed from the host, or taken back
	// CopyUnconfirmed is a copy sent to another source whose answer never
	// arrived: it may be there or not. Sending it again or removing it settles it.
	CopyUnconfirmed = "unconfirmed"
	// CopyTakenDown is a copy an admin of its server took down after
	// a report; it comes back if the admin restores it.
	CopyTakenDown = "taken_down"
)

// What a row of Shared with you is.
const (
	ItemCopy = "copy" // a copy sent to the person
	ItemPage = "page" // a public page the person was told about
	// ItemOriginal is somebody else's artifact itself.
	ItemOriginal = "original"
)

// Where a copy stands for its recipient.
const (
	ShareRequest  = "request"  // from someone not accepted yet: no content, no title
	ShareAccepted = "accepted" // in Shared with you
	ShareDeclined = "declined" // removed; the sender isn't told
	ShareBlocked  = "blocked"  // the sender is blocked; removed and stopped
	ShareRemoved  = "removed"  // the person took it out of their library; the sender isn't told
	// ShareTakenOut: the sender took a copy by link back from this one person,
	// for good: neither Undo nor the link brings it back.
	ShareTakenOut = "taken_out"
)

// A recipient's answers to a share request.
const (
	ShareAcceptOnce   = "once"    // Accept once
	ShareAcceptAlways = "always"  // Always accept from this person: they become a contact
	ShareDecline      = "decline" // Decline
	ShareBlock        = "block"   // Block and report
)

// Who may send to a person.
const (
	SendersApprove  = "approve"  // anyone, after the person accepts (the default)
	SendersContacts = "contacts" // only people the person always accepts
	SendersNobody   = "nobody"   // nobody
)

// What an agent's share did.
const (
	SharePublished = "published" // it is out: the host lets agents publish, or the owner said yes
	ShareWaiting   = "waiting"   // the owner must OK it in the app first
	ShareDenied    = "denied"    // the owner said no to the request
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
	RequestExpired    = "expired" // closed unanswered: its machine was removed, or the agent asked again for a newer version
	// RequestUnsendable: allowed, but nobody has the handle it names.
	RequestUnsendable = "unsendable"
)

// Limits.
const (
	SendsPerHour = kernel.CopiesPerHour // copies one account sends to people in an hour
	// TellAgainPerHour is how often one account tells people about a page again
	// in an hour, whether or not they still have it.
	TellAgainPerHour = kernel.RepeatSendsPerHour
	InvitesPerDay    = kernel.InvitationsPerDay // invites one account sends in a day
	InviteDays       = 14                       // how long an invite stays open
	MaxPeople        = 50                       // people in one artifact or invited to it at a time
	// AgentLinksPerHour is how many public links the agents of one computer
	// make in an hour without asking.
	AgentLinksPerHour = 30
	// MaxCopyLinks is how many copies by link of one artifact are out at a time.
	MaxCopyLinks = 20
)

// InviteTTL is how long an invite stays open.
const InviteTTL = InviteDays * 24 * time.Hour

// MaxInviteTTL is the longest an invitation to an artifact may wait.
const MaxInviteTTL = 30 * 24 * time.Hour

// PrefixShareLink starts the id of a link to an artifact.
const PrefixShareLink = "sl"

// Events sharing appends to the log that never notify. The ones that do
// (copy.shared, copy.published, publish.requested) are in eventlogdomain.
const (
	EventCopyChanged    = "copy.changed"    // a copy the owner sent was published, updated, removed, taken down or restored, or its Keep up to date changed
	EventShareRequested = "share.requested" // someone new sent something: it never pushes
	EventShareDecided   = "share.decided"   // the owner answered a share request, removed a copy sent to them, or undid either
	EventPublishDecided = "publish.decided" // the owner answered it
	EventPublishChanged = "publish.changed" // the owner took back a no, or the agent gave another reason
	EventCopyTakenBack  = "copy.taken_back" // the sender took back a copy the person had in Shared with you
	EventSharedChanged  = eventlogdomain.EventSharedChanged
	EventSharingChanged = "sharing.changed" // somebody was given one of the owner's artifacts, came in or left, or a link of it changed
)
