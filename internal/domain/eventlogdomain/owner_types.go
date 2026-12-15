package eventlogdomain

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
	EventMachineChanged  = "machine.changed"
	// Who can read what. The event's thread is the artifact, when there is one.
	EventAccessLevel     = "access.level"     // the access level changed
	EventAccessChanged   = "access.changed"   // an artifact's rule or Hidden changed, or a mute
	EventAccessGranted   = "access.granted"   // a grant was given
	EventAccessRevoked   = "access.revoked"   // a grant was removed
	EventAccessRequested = "access.requested" // an agent asked to read an artifact
	EventAccessDecided   = "access.decided"   // the owner answered a request
)
