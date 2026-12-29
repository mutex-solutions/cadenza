package eventlogdomain

// Events about the owner's artifacts. The event's thread is the artifact.
const (
	// EventArtifactPublished is a new version (ref: its post), or an
	// unpublished artifact published again (ref: the artifact).
	EventArtifactPublished   = "artifact.published"
	EventArtifactUnpublished = "artifact.unpublished"
	EventArtifactRenamed     = "artifact.renamed"
	EventArtifactDeleted     = "artifact.deleted"
	// EventArtifactRestored is a delete undone.
	EventArtifactRestored = "artifact.restored"
	// EventDraftChanged is a draft saved, discarded or published (ref: the
	// draft). Its thread is the canvas, or empty for a canvas not published yet.
	EventDraftChanged = "draft.changed"
)

// EventDeviceChanged is sent when a device asked to connect, was approved,
// denied or removed, or signed in or out. The app refreshes its device list
// and pending requests. With an artifact as its ref, its owner read it on
// one of their devices: what changed in it after the event's time is still
// unread.
const EventDeviceChanged = "device.changed"

// EventStarChanged is a star added or removed; its thread is the artifact.
const EventStarChanged = "star.changed"

// Event kinds.
const (
	EventThreadCreated   = "thread.created"
	EventThreadStatus    = "thread.status"
	EventThreadReady     = "thread.ready" // the agent finished (cadenza done)
	EventPostAdded       = "post.added"
	EventQuestionAsked   = "question.asked"
	EventQuestionChanged = "question.changed"
	EventReplyAdded      = "reply.added"
	EventReplyDelivered  = "reply.delivered"
	EventReplyTakenBack  = "reply.taken_back" // the owner took back a reply the agent had not picked up
	EventAgentReplied    = "reply.agent_replied"
	EventMachineChanged  = "machine.changed" // paired, renamed or removed, or one of its sessions revoked
	// Who can read what. The event's thread is the artifact, when there is one.
	EventAccessLevel     = "access.level"     // the access level changed
	EventAccessChanged   = "access.changed"   // an artifact's rule or Hidden changed, or a mute
	EventAccessGranted   = "access.granted"   // a grant was given
	EventAccessRevoked   = "access.revoked"   // a grant was removed
	EventAccessRequested = "access.requested" // an agent asked to read an artifact
	EventAccessDecided   = "access.decided"   // the owner answered a request
)

// EventDeviceSignedIn is appended when a new device signs in, so the apps and
// notifications can tell the person.
const EventDeviceSignedIn = "device.signed_in"

// Sharing events that notify. Share requests from people you
// haven't accepted never notify, so they are not here.
const (
	EventCopyShared       = "copy.shared"       // an accepted contact shared something with you
	EventCopyPublished    = "copy.published"    // an agent published a copy of its own work
	EventPublishRequested = "publish.requested" // an agent asks to publish or send
	EventCopyTakenDown    = "copy.taken_down"   // an admin took a copy of yours down after a report
)
