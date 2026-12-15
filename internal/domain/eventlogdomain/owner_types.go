package eventlogdomain

// Event kinds.
const (
	// Who can read what. The event's thread is the artifact, when there is one.
	EventAccessLevel     = "access.level"     // the access level changed
	EventAccessChanged   = "access.changed"   // an artifact's rule or Hidden changed, or a mute
	EventAccessGranted   = "access.granted"   // a grant was given
	EventAccessRevoked   = "access.revoked"   // a grant was removed
	EventAccessRequested = "access.requested" // an agent asked to read an artifact
	EventAccessDecided   = "access.decided"   // the owner answered a request
)
