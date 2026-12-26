package eventlogdomain

// EventSharedChanged says that something in a person's Shared with you came,
// went or changed: read the list again. It never says why.
//
// EventSharingChanged is for the owner: somebody came to their artifact or left
// it (ref: the person). It notifies when they came.
const (
	EventSharedChanged  = "shared.changed"
	EventSharingChanged = "sharing.changed"
)

// deliveredReplies is the ref of a member's EventReplyDelivered: the owner's
// own may name how far an agent session has read.
const deliveredReplies = "replies"

// ForMembers is e, an event of an artifact's owner, as everybody else who can
// open the artifact gets it; false for what they are told nothing of. Only the
// kinds named here reach them, so a new kind stays the owner's until somebody
// decides. Left out are the owner's draft, star, agents' access, computers,
// copies and pages. The row names no agent session, and storage sets who gets it.
func (e Event) ForMembers() (Event, bool) {
	if e.ThreadID == "" {
		return Event{}, false
	}
	m := e
	m.Seq, m.Owner, m.SessionID = 0, "", ""
	switch e.Kind {
	case EventThreadStatus, EventThreadReady, EventPostAdded, EventQuestionAsked, EventQuestionChanged,
		EventReplyAdded, EventReplyTakenBack, EventAgentReplied, EventArtifactRenamed:
		return m, true
	case EventReplyDelivered:
		m.RefID = deliveredReplies
		return m, true
	case EventArtifactPublished:
		// With the artifact as its ref it is not a version: the owner let
		// agents see it again.
		return m, e.RefID != e.ThreadID
	case EventArtifactDeleted:
		// It is gone for them as if they had been removed.
		m.Kind = EventSharedChanged
		return m, true
	}
	return Event{}, false
}
