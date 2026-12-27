package librarydomain

import (
	"slices"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// What an account may do with an artifact.
const (
	RoleOwner = "owner"
	RoleEdit  = "edit"
	RoleView  = "view"
)

// roles are the roles, each with everything the ones before it may do.
var roles = []string{RoleView, RoleEdit, RoleOwner}

// RoleMay reports whether role is least or more. A role nobody knows may
// nothing, and a least nobody knows lets nobody in.
func RoleMay(role, least string) bool {
	has, needs := slices.Index(roles, role), slices.Index(roles, least)
	return needs >= 0 && has >= needs
}

// Where a person stands with somebody else's artifact.
const (
	ShareInvited  = "invited"
	ShareIn       = "in"
	ShareDeclined = "declined"
	ShareRemoved  = "removed"
	ShareLeft     = "left"
)

// Who did something on an artifact.
const (
	ActorPerson = "person"
	ActorAgent  = "agent"
	ActorServer = "server"
)

// What a line of the trace is about, beside the artifact itself.
const (
	SubjectPost     = "post"
	SubjectQuestion = "question"
	SubjectReply    = "reply"
	SubjectCopy     = "copy"
	SubjectPerson   = "person"
	SubjectGrant    = "grant" // what an agent session or a computer may do
	SubjectLink     = "link"  // a link that lets people in
)

var (
	actorKinds   = []string{ActorPerson, ActorAgent, ActorServer}
	subjectKinds = []string{SubjectPost, SubjectQuestion, SubjectReply, SubjectCopy, SubjectPerson, SubjectGrant, SubjectLink}
)

// What the trace records. They are stored: add new ones, never rename one.
const (
	TraceVersion     = "version" // a version was added
	TracePutBack     = "put_back"
	TraceAsked       = "asked"
	TraceWithdrew    = "withdrew" // the agent took its question back
	TraceAnswered    = "answered"
	TraceSkipped     = "skipped"
	TraceApproved    = "approved"
	TraceChanges     = "asked_changes"
	TraceCommented   = "commented"
	TraceReplied     = "replied" // the agent, to a comment
	TraceTookBack    = "took_back"
	TraceDismissed   = "dismissed"
	TraceReady       = "ready"
	TraceArchived    = "archived"
	TraceOpened      = "opened"
	TraceReopened    = "reopened"
	TraceRenamed     = "renamed"
	TraceUnpublished = "unpublished" // hidden from every agent
	TracePublished   = "published"
	TraceDeleted     = "deleted"
	TraceRestored    = "restored"
	TracePageMade    = "page_made"
	TracePageChanged = "page_changed" // its name, end, switch or address
	TracePageRemoved = "page_removed"
	TracePageTold    = "page_told" // about the person, with the page as LinkID; else about the page
	TraceCopySent    = "copy_sent"
	TraceCopyRemoved = "copy_removed"
	TracePageUpdated = "page_updated" // it shows another version
	TraceCopyUpdated = "copy_updated"
	TraceSyncOn      = "sync_on" // the page or copy is kept up to date
	TraceSyncOff     = "sync_off"
	TraceAccessGiven = "access_given" // to an agent session or a computer
	TraceAccess      = "access_changed"
	TraceAccessEnded = "access_removed"
	TraceCopyChanged = "copy_changed" // the name, end, switch or address of its link
	TraceCopyReader  = "copy_reader_removed"
	// About a person, or with the link for an address.
	TraceMentionShared  = "mention_shared"
	TraceMentionDropped = "mention_dropped"
	TracePersonInvited  = "person_invited"
	// They are in, by LinkID if it was a link, or a link gave them a higher role.
	TracePersonJoined = "person_joined"
	TracePersonOut    = "person_removed"
	TracePersonLeft   = "person_left"
	TraceRoleChanged  = "role_changed"
	TraceLinkMade     = "link_made"
	TraceLinkChanged  = "link_changed" // its name, end, switch or address
	TraceLinkDeleted  = "link_deleted"
	// An admin closed, or opened again, the artifact itself or the page, copy
	// or link the line is about.
	TraceTakenDown     = "taken_down"
	TraceTakedownEnded = "takedown_ended"
)

var traceActions = []string{TraceOpened, TraceVersion, TracePutBack, TraceAsked, TraceWithdrew, TraceAnswered, TraceSkipped, TraceApproved,
	TraceChanges, TraceCommented, TraceReplied, TraceTookBack, TraceDismissed, TraceReady, TraceArchived, TraceReopened, TraceRenamed,
	TraceUnpublished, TracePublished, TraceDeleted, TraceRestored, TracePageMade, TracePageChanged, TracePageRemoved, TracePageTold, TraceCopySent,
	TraceCopyRemoved, TracePageUpdated, TraceCopyUpdated, TraceSyncOn, TraceSyncOff, TraceAccessGiven, TraceAccess, TraceAccessEnded,
	TraceMentionShared, TraceMentionDropped, TracePersonInvited, TracePersonJoined, TracePersonOut, TracePersonLeft, TraceCopyChanged, TraceCopyReader, TraceLinkMade, TraceLinkChanged,
	TraceLinkDeleted, TraceRoleChanged, TraceTakenDown, TraceTakedownEnded}

// How something was done, stored behind the action (see Traced). A page, copy
// link or share link that changed in more than one way has none, but a switch
// always says so.
const (
	HowOff     = "off"
	HowOn      = "on"
	HowReset   = "reset" // it got another link
	HowRenamed = "renamed"
	HowEnds    = "ends"  // it ends at another time
	HowEmail   = "email" // told by email: the address and whose it is stay out
)

var traceHows = map[string][]string{
	TracePageChanged: {HowOff, HowOn, HowReset, HowRenamed, HowEnds},
	TraceCopyChanged: {HowOff, HowOn, HowReset, HowRenamed, HowEnds},
	TraceLinkChanged: {HowOff, HowOn, HowReset, HowRenamed, HowEnds},
	TracePageTold:    {HowEmail},
}

// Traced is the word a line stores for action done how, "" for no more than
// the action.
func Traced(action, how string) string {
	if how == "" {
		return action
	}
	return action + "_" + how
}

// ReadTraced takes a stored word apart. Lines from before there was a how, and
// words nobody knows, are the action alone.
func ReadTraced(stored string) (action, how string) {
	for action, hows := range traceHows {
		if how, ok := strings.CutPrefix(stored, action+"_"); ok && slices.Contains(hows, how) {
			return action, how
		}
	}
	return stored, ""
}

func knownAction(stored string) bool {
	action, _ := ReadTraced(stored)
	return slices.Contains(traceActions, action)
}

// TraceActor is who did something: a person, an agent session for its person,
// or the server by itself.
type TraceActor struct {
	Kind string // Actor*
	// ID is the account, or the agent session ("" for an agent whose session
	// isn't known).
	ID string
	// ForPerson is the account an agent works for.
	ForPerson kernel.OwnerID
}

// ByPerson is an account as an actor.
func ByPerson(id kernel.OwnerID) TraceActor { return TraceActor{Kind: ActorPerson, ID: string(id)} }

// ByAgent is an agent session of an account as an actor.
func ByAgent(sessionID string, of kernel.OwnerID) TraceActor {
	return TraceActor{Kind: ActorAgent, ID: sessionID, ForPerson: of}
}

// ByServer is the server as an actor.
func ByServer() TraceActor { return TraceActor{Kind: ActorServer} }

// TraceLine is one thing done on an artifact. It holds ids, numbers and fixed
// words, never a text, an address or an email.
type TraceLine struct {
	Seq         int64 // the store sets it
	Owner       kernel.OwnerID
	ArtifactID  string
	By          TraceActor
	Action      string // Trace*
	SubjectKind string // Subject*, "" for the artifact itself
	SubjectID   string
	// LinkID is the link a person came by, or the page they were told about.
	LinkID     string
	Version    int
	QuestionNo int
	// RoleFrom and RoleTo are a person's role before and after.
	RoleFrom, RoleTo string
	At               time.Time
	// Agent is the name of the agent, when read.
	Agent string
}

// About names what of the artifact the line is about.
func (l TraceLine) About(kind, id string) TraceLine {
	l.SubjectKind, l.SubjectID = kind, id
	return l
}

// Check refuses a line that doesn't say who did what to which artifact, or
// that holds anything but ids, numbers and the words above.
func (l *TraceLine) Check() error {
	switch {
	case !knownAction(l.Action), l.Owner == "", l.ArtifactID == "", !l.By.known(),
		(l.SubjectKind == "") != (l.SubjectID == ""), l.SubjectKind != "" && !slices.Contains(subjectKinds, l.SubjectKind),
		!knownRole(l.RoleFrom), !knownRole(l.RoleTo):
		return kernel.Internal(nil, "a trace line that is not complete: %q by %q about %q", l.Action, l.By.Kind, l.SubjectKind)
	}
	for _, id := range []string{string(l.Owner), l.ArtifactID, l.By.ID, string(l.By.ForPerson), l.SubjectID, l.LinkID} {
		if !idShaped(id) {
			return kernel.Internal(nil, "a trace line of %q with something that is no id", l.Action)
		}
	}
	return nil
}

func (a TraceActor) known() bool {
	switch a.Kind {
	case ActorPerson:
		return a.ID != "" && a.ForPerson == ""
	case ActorAgent:
		return a.ForPerson != ""
	}
	return slices.Contains(actorKinds, a.Kind) && a.ID == "" && a.ForPerson == ""
}

func knownRole(role string) bool { return role == "" || slices.Contains(roles, role) }

// idShaped reports whether s could be an id: no spaces, no @, no address.
func idShaped(s string) bool {
	for _, c := range []byte(s) {
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '_' && c != '-' {
			return false
		}
	}
	return len(s) <= kernel.MaxIDBytes
}

// AccessLine is the line for an event about what the owner's agents may do
// with an artifact; false for any other event. It is the owner who changes it.
func AccessLine(e eventlogdomain.Event) (TraceLine, bool) {
	action := map[string]string{eventlogdomain.EventAccessGranted: TraceAccessGiven, eventlogdomain.EventAccessChanged: TraceAccess,
		eventlogdomain.EventAccessRevoked: TraceAccessEnded}[e.Kind]
	if action == "" || e.ThreadID == "" {
		return TraceLine{}, false
	}
	l := TraceLine{Owner: e.Owner, ArtifactID: e.ThreadID, By: ByPerson(e.Owner), Action: action, At: e.At}
	if e.RefID != e.ThreadID {
		l.SubjectKind, l.SubjectID = SubjectGrant, e.RefID
	}
	return l, true
}
