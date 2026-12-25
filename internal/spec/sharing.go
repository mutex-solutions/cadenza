package spec

// Copies: a frozen version of an artifact
// sent somewhere else. A public copy lives on a share host at /p/<slug>; a
// copy sent to a person opens only for them, signed in, at /s/<slug>.

// Who a copy is for.
const (
	AudiencePublic = "public" // anyone with the link
	AudiencePerson = "person" // one person, who can be taken back from
)

// How a copy follows its original.
const (
	SyncManual = "manual" // changes only when you press Update copy
	SyncAuto   = "auto"   // your server pushes each new version itself
)

// What the sender sees of a copy: never a decline or a block.
const (
	CopyPublic  = "public"  // a public copy on a host
	CopySent    = "sent"    // sent to someone who always accepts from you, or through a share host
	CopyPending = "pending" // sent to someone who hasn't accepted you: it shows only once they accept; a decline looks the same
	CopyOpened  = "opened"  // a contact opened it
	CopyInvited = "invited" // no account yet: an invite went out
	CopyRemoved = "removed" // removed from the host, or taken back
	// CopyUnconfirmed is a copy sent to another source whose answer never
	// arrived: it may be there or not. Sending it again or removing it settles it.
	CopyUnconfirmed = "unconfirmed"
	// CopyTakenDown is a copy an admin of its server took down after
	// a report; it comes back if the admin restores it.
	CopyTakenDown = "taken_down"
)

// Where a copy sent to you stands.
const (
	ShareRequest  = "request"  // from someone you haven't accepted: no content, no title
	ShareAccepted = "accepted" // in Shared with you
	ShareDeclined = "declined" // removed; the sender isn't told
	ShareBlocked  = "blocked"  // the sender is blocked; removed and stopped
)

// Answers to a share request.
const (
	ShareAcceptOnce   = "once"    // Accept this time
	ShareAcceptAlways = "always"  // Always accept from this person: they become a contact
	ShareDecline      = "decline" // Decline
	ShareBlock        = "block"   // Block and report
)

// Who can send to you.
const (
	SendersApprove  = "approve"  // anyone, after you accept (the default)
	SendersContacts = "contacts" // only people you always accept
	SendersNobody   = "nobody"   // nobody
)

// What an agent's share answers.
const (
	SharePublished = "published" // it is out: the host lets agents publish, or the owner said yes
	ShareWaiting   = "waiting"   // the owner must OK it in the app first
	ShareDenied    = "denied"    // the owner said no to the request
)

// PublishRequestPrefix starts the id of an agent's publish or send request,
// which is how wait tells one from a question.
const PublishRequestPrefix = "pr_"

// Answers to an agent's publish or send request.
const (
	PublishAllow = "allow"
	PublishDeny  = "deny"
)

// Destinations of an agent's publish or send request.
const (
	DestHost   = "host"
	DestPerson = "person"
)

// Limits on sending.
const (
	// SendsPerHour is how many copies one account may send to people in an hour.
	SendsPerHour = 60
	// InvitesPerDay is how many invites one account may send in a day.
	InvitesPerDay = 20
	// InviteDays is how long an invite stays open.
	InviteDays = 14
	// AgentLinksPerHour is how many public links the agents of one computer
	// may make in an hour without asking.
	AgentLinksPerHour = 30
)

// Events of the sharing context.
const (
	EventCopyChanged      = "copy.changed"      // a copy you sent was published, updated or removed, or its Keep up to date changed
	EventCopyShared       = "copy.shared"       // a contact sent you something: it notifies
	EventShareRequested   = "share.requested"   // someone new sent you something: it never pushes
	EventShareDecided     = "share.decided"     // you answered a share request, removed a copy sent to you, or undid either
	EventPublishRequested = "publish.requested" // an agent asks to publish or send
	EventPublishDecided   = "publish.decided"   // you answered it
	EventPublishChanged   = "publish.changed"   // you took back a no, or the agent gave another reason
	EventCopyTakenBack    = "copy.taken_back"   // the sender took back something in your Shared with you
	EventSharedChanged    = "shared.changed"    // an admin hid or brought back something in your Shared with you: read it again
	EventCopyTakenDown    = "copy.taken_down"   // an admin took a copy of yours down after a report: it notifies
)

// ShareHost is a server you publish copies to, as Settings → Sources shows it.
type ShareHost struct {
	Here bool   `json:"here,omitempty"`
	ID   string `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
	// AgentsMayPublish lets agents make public links there to anything they
	// can open, without asking.
	AgentsMayPublish bool `json:"agents_may_publish"`
	// Publishes is "<your server> publishes copies here": it signs in to
	// the host itself, so Update copy works while the app is closed.
	Publishes bool `json:"publishes"`
	// Disconnected is true once the host refused this server's key: it was
	// disconnected there, so nothing can be published, updated or removed
	// through it until it is connected again.
	Disconnected bool       `json:"disconnected,omitempty"`
	Copies       []SentCopy `json:"copies"`
	CreatedAt    int64      `json:"created_at"`
}

// ShareHostList is every share host.
type ShareHostList struct {
	Hosts []ShareHost `json:"hosts"`
}

// ShareHostInput adds a share host with a key made on it (Settings → host keys there).
type ShareHostInput struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	Key  string `json:"key"`
}

// ShareHostCan is what a share host is able to do, asked from it now. An older
// one does none of it: Unpublish works there.
type ShareHostCan struct {
	// SetPages: end a public page, switch it off and on, give it a new address.
	SetPages bool `json:"set_pages"`
	// Tell: tell people there about a public page.
	Tell bool `json:"tell"`
	// MatchEmail: an invite is for the invited address only.
	MatchEmail bool `json:"match_email"`
}

// ShareHostSettings changes a host's name or switches; unset fields stay.
type ShareHostSettings struct {
	Name             *string `json:"name,omitempty"`
	AgentsMayPublish *bool   `json:"agents_may_publish,omitempty"`
	Publishes        *bool   `json:"publishes,omitempty"`
	Key              *string `json:"key,omitempty"`
}

// AgentHost is a share host as an agent sees it (`cadenza hosts`).
type AgentHost struct {
	Name             string `json:"name"`
	URL              string `json:"url"`
	AgentsMayPublish bool   `json:"agents_may_publish"`
}

// AgentHostList is every share host, for agents.
type AgentHostList struct {
	Hosts []AgentHost `json:"hosts"`
}

// SentCopy is a copy you sent out: your server keeps only this reference.
// The original lists only the copies it sent.
type SentCopy struct {
	ID         string `json:"id"`
	ArtifactID string `json:"artifact_id"`
	Title      string `json:"title"`
	Audience   string `json:"audience"`
	HostID     string `json:"host_id,omitempty"`
	Host       string `json:"host,omitempty"`
	Link       string `json:"link,omitempty"`
	// To is the person it was sent to: @handle or email.
	To      string `json:"to,omitempty"`
	Version int    `json:"version"`
	// Behind is how many versions the original moved on since.
	Behind int    `json:"behind"`
	Sync   string `json:"sync"`
	State  string `json:"state"`
	// SentBy is the agent that made or asked for it, if one did, on the
	// computer MachineID (empty before v0.3.5). Nobody you share with sees it.
	SentBy    string `json:"sent_by,omitempty"`
	MachineID string `json:"machine_id,omitempty"`
	CreatedAt int64  `json:"created_at"`
	UpdatedAt int64  `json:"updated_at"`
	// WaitsUntil is when a copy of a canvas that keeps up to date takes the
	// latest text, unless the canvas changes again before; 0 when it doesn't wait.
	WaitsUntil int64 `json:"waits_until,omitempty"`
	// Name is what you call a public page; nobody else sees it. EndsAt is when
	// it stops opening (0 is never), and Ended says that this has passed. Off
	// says you switched it off. State stays "public" through all of them.
	Name   string `json:"name,omitempty"`
	EndsAt int64  `json:"ends_at,omitempty"`
	Ended  bool   `json:"ended,omitempty"`
	Off    bool   `json:"off,omitempty"`
}

// SentCopyList is the copies of one artifact.
type SentCopyList struct {
	Copies []SentCopy `json:"copies"`
}

// PublishInput sends a public copy to a share host. Version is the
// published version (post seq) to freeze; 0 means the latest.
type PublishInput struct {
	HostID  string `json:"host_id"`
	Sync    bool   `json:"sync,omitempty"`
	Version int    `json:"version,omitempty"`
	// Name and EndsAt are SentCopy's. An end needs a host that knows ends: an
	// older one is a conflict with the reason "old_host", and no page is made.
	Name   string `json:"name,omitempty"`
	EndsAt int64  `json:"ends_at,omitempty"`
	// SendID names this press of Publish, made by the app: 8 to 64 letters,
	// digits, dashes or underscores. The same call again with it makes no
	// second page and returns the first.
	SendID string `json:"send_id,omitempty"`
}

// CopySetInput sets a public page; unset fields stay as they are. With none
// set, the answer is what the host has: ask so after an answer was lost.
type CopySetInput struct {
	On *bool `json:"on,omitempty"`
	// EndsAt is in Unix milliseconds, at most ten years ahead; 0 is never.
	EndsAt *int64 `json:"ends_at,omitempty"`
	// Name is at most 80 characters.
	Name *string `json:"name,omitempty"`
}

// CopyRenewInput names the link to replace. When the page has another by now,
// the answer is the page as it is, so the call can be repeated. Without a link
// the page gets a new address every time.
type CopyRenewInput struct {
	Link string `json:"link,omitempty"`
}

// PageTellInput is who to tell about a public page: @handle or email.
type PageTellInput struct {
	To string `json:"to"`
}

// PageTold is what became of telling one person. State is CopySent,
// CopyPending or CopyInvited, as for a copy sent to them. NoMail is true when
// this server sends no email: they see it in Cadenza only.
type PageTold struct {
	To     string `json:"to"`
	State  string `json:"state"`
	NoMail bool   `json:"no_mail,omitempty"`
}

// SendInput sends a copy to a person: @handle or email. With a
// HostID it goes through that host, where the person has an account.
// Version is the published version to freeze; 0 means the latest.
type SendInput struct {
	To      string `json:"to"`
	HostID  string `json:"host_id,omitempty"`
	Sync    bool   `json:"sync,omitempty"`
	Version int    `json:"version,omitempty"`
}

// CopySyncInput turns Keep up to date on or off.
type CopySyncInput struct {
	Sync bool `json:"sync"`
}

// HostKey lets another server publish copies to your account here, and
// manage only the copies it made.
type HostKey struct {
	ID         string `json:"id"`
	Label      string `json:"label"`
	CreatedAt  int64  `json:"created_at"`
	LastUsedAt int64  `json:"last_used_at,omitempty"`
}

// HostKeyList is every host key.
type HostKeyList struct {
	Keys []HostKey `json:"keys"`
}

// HostKeyInput names a host key, e.g. after the server that uses it.
type HostKeyInput struct {
	Label string `json:"label"`
}

// HostKeyOutput is a new host key, shown once.
type HostKeyOutput struct {
	ID  string `json:"id"`
	Key string `json:"key"`
}

// CopyContent is the frozen version a copy holds. It never says who made it,
// a person or an agent. The receiving server
// renders Summary itself and shows template data as text: content from
// another server is never trusted as HTML.
type CopyContent struct {
	Title   string   `json:"title"`
	Kind    string   `json:"kind"`
	Version int      `json:"version"`
	Summary string   `json:"summary,omitempty"`
	Post    PostView `json:"post"`
}

// CopyOrigin is where a copy came from.
type CopyOrigin struct {
	Source     string `json:"source"`
	ArtifactID string `json:"artifact_id"`
	Version    int    `json:"version"`
	At         int64  `json:"at"`
}

// IncomingCopy is a copy another server sends with a host key: public, or
// to a person with an account here.
type IncomingCopy struct {
	// ID is the sender's own id for the copy (sc_…), made before it asks. A
	// repeated id is answered with the copy already held, so a sender whose
	// answer was lost can ask again or remove the copy by this id.
	ID       string      `json:"id,omitempty"`
	Audience string      `json:"audience"`
	To       string      `json:"to,omitempty"`
	Content  CopyContent `json:"content"`
	Origin   CopyOrigin  `json:"origin"`
	// EndsAt is when a public copy stops opening; 0 is never. Only a server
	// that says SetsPages (incoming-upload) heeds it.
	EndsAt int64 `json:"ends_at,omitempty"`
}

// IncomingCopySet sets a public copy the key made; unset fields stay.
type IncomingCopySet struct {
	On     *bool  `json:"on,omitempty"`
	EndsAt *int64 `json:"ends_at,omitempty"`
	// Renew is the link to replace: the copy gets a new address, which the
	// answer has, and this one stops for good. When the copy has another
	// address by now, nothing changes and the answer has that one, so the call
	// can be repeated.
	Renew string `json:"renew,omitempty"`
}

// IncomingCopyOutput is where the copy now lives.
type IncomingCopyOutput struct {
	ID    string `json:"id"`
	Link  string `json:"link"`
	State string `json:"state"`
	// EndsAt and OffAt are what a public copy is set to, answered to
	// incoming-copy-set: 0 is never, and not switched off.
	EndsAt int64 `json:"ends_at,omitempty"`
	OffAt  int64 `json:"off_at,omitempty"`
}

// Person is someone who can send to you or receive from you, always with
// their handle and server.
type Person struct {
	ID     string `json:"id"`
	Handle string `json:"handle"`
	Name   string `json:"name"`
	Server string `json:"server"`
	// LooksLike is set when the name or handle looks confusingly like a
	// contact's (that contact's handle).
	LooksLike string `json:"looks_like,omitempty"`
}

// What a row of Shared with you is.
const (
	SharedCopyItem = "copy" // a copy sent to you
	SharedPageItem = "page" // a public page somebody told you about
)

// SharedItem is a copy sent to you. A request shows only who sent it and
// what kind of thing it is.
type SharedItem struct {
	ID string `json:"id"`
	// What is SharedCopyItem or SharedPageItem; a server before v0.3.9 leaves
	// it out and has only copies. Every shared-* call takes either's id.
	What  string `json:"what,omitempty"`
	From  Person `json:"from"`
	State string `json:"state"`
	Kind  string `json:"kind"`
	// Title is empty on a request until you ask for it (Show title).
	Title     string `json:"title,omitempty"`
	Version   int    `json:"version,omitempty"`
	Link      string `json:"link,omitempty"`
	CreatedAt int64  `json:"created_at"`
	UpdatedAt int64  `json:"updated_at"`
}

// SharedQuery narrows Shared with you to one sender (Filter → From).
type SharedQuery struct {
	From string `json:"from,omitempty"`
	// Pages also asks for public pages you were told about; without it only
	// copies are listed, as before v0.3.9.
	Pages bool `json:"pages,omitempty"`
}

// SharedList is Shared with you and the share requests.
type SharedList struct {
	Items []SharedItem `json:"items"`
}

// SharedCopy is an accepted copy with its content.
type SharedCopy struct {
	Item    SharedItem  `json:"item"`
	Content CopyContent `json:"content"`
	Origin  CopyOrigin  `json:"origin"`
}

// ShareTitle is a request's title, shown only when you ask (Show title).
type ShareTitle struct {
	Title string `json:"title"`
}

// ShareDecisionInput answers a share request.
type ShareDecisionInput struct {
	Decision string `json:"decision"`
	// Reason is why, for Block and report: the admins read it with the
	// report. Optional; ignored for the other answers.
	Reason string `json:"reason,omitempty"`
}

// ShareReportInput is why a person reports a copy sent to them: the admins
// read it with the report. Optional.
type ShareReportInput struct {
	Reason string `json:"reason,omitempty"`
	// Version is the version of the copy the person had open.
	Version int `json:"version,omitempty"`
}

// PeopleSettings is Settings → People.
type PeopleSettings struct {
	Handle     string   `json:"handle"`
	Name       string   `json:"name"`
	Email      string   `json:"email,omitempty"`
	WhoCanSend string   `json:"who_can_send"`
	Contacts   []Person `json:"contacts"`
	Blocked    []Person `json:"blocked"`
	// SentTo is the people here who hold a copy from you and are in neither
	// list above.
	SentTo []Person `json:"sent_to"`
}

// PeopleInput changes your handle, name, email or who can send to you;
// unset fields stay.
type PeopleInput struct {
	Handle     *string `json:"handle,omitempty"`
	Name       *string `json:"name,omitempty"`
	Email      *string `json:"email,omitempty"`
	WhoCanSend *string `json:"who_can_send,omitempty"`
}

// PersonPage is everything with one person.
type PersonPage struct {
	Person   Person       `json:"person"`
	Sent     []SentCopy   `json:"sent"`
	Received []SharedItem `json:"received"`
	Always   bool         `json:"always"`
	Blocked  bool         `json:"blocked"`
}

// AgentShareInput is `cadenza share`: publish to a host (To) or send to a
// person (ToPerson, optionally through Host).
type AgentShareInput struct {
	To       string `json:"to,omitempty"`
	ToPerson string `json:"to_person,omitempty"`
	Host     string `json:"host,omitempty"`
	Sync     bool   `json:"sync,omitempty"`
	// Reason is why, shown to the owner if they must OK it; at most 500
	// characters.
	Reason string `json:"reason,omitempty"`
}

// AgentShareOutput is published (with the link) or waiting for the owner.
type AgentShareOutput struct {
	Status string `json:"status"`
	Link   string `json:"link,omitempty"`
	// Sync says the link keeps up to date with the original.
	Sync      bool   `json:"sync,omitempty"`
	RequestID string `json:"request_id,omitempty"`
	// Note says what you asked for and didn't get, such as Keep up to date
	// on a link whose setting is the owner's.
	Note string `json:"note,omitempty"`
}

// PublishRequest is an agent asking to publish or send something.
type PublishRequest struct {
	ID         string `json:"id"`
	ArtifactID string `json:"artifact_id"`
	// Title is the artifact's title, so the owner sees what would go out.
	Title     string `json:"title,omitempty"`
	SessionID string `json:"session_id"`
	MachineID string `json:"machine_id"`
	Agent     string `json:"agent"`
	Dest      string `json:"dest"`
	HostID    string `json:"host_id,omitempty"`
	Host      string `json:"host,omitempty"`
	To        string `json:"to,omitempty"`
	// Sync says the copy keeps up to date with the original; without it
	// the copy goes out once.
	Sync bool `json:"sync,omitempty"`
	// Version is the published version Allow sends: the latest when the
	// list was read. Send it back with an allow. A server before v0.3.5
	// leaves it out.
	Version int `json:"version,omitempty"`
	// Number is Version as the apps' tabs count it, without the posts that
	// are only a question. Show this one.
	Number int `json:"number,omitempty"`
	// Pages is how many pages Version has: Allow sends them all. 0 without
	// pages, and from a server that doesn't count them.
	Pages int `json:"pages,omitempty"`
	// Reason is why, in the agent's own words; nothing checks it.
	Reason    string `json:"reason,omitempty"`
	Status    string `json:"status"`
	CreatedAt int64  `json:"created_at"`
}

// PublishRequestList is the publish and send requests waiting for you.
type PublishRequestList struct {
	Requests []PublishRequest `json:"requests"`
}

// PublishDecisionInput answers a publish or send request.
// Version, with an allow, is the version the request showed: the server
// sends exactly that one, and answers 409 when a newer one exists, so the
// app reads the request again. An app that leaves it out may allow only a
// single copy of the version the agent asked about; anything else is a 409.
type PublishDecisionInput struct {
	Decision string `json:"decision"`
	Version  int    `json:"version,omitempty"`
}
