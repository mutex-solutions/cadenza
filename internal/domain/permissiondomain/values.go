package permissiondomain

// Access levels (R6): what agents can read without asking, one setting per
// source. LevelSameMachine is the default, which is how v0.1 behaves.
const (
	LevelOwnWork     = 1 // what the session itself made
	LevelSameMachine = 2 // everything agents made on the session's machine
	LevelAllAgents   = 3 // anything any agent made, on any machine
	LevelEverything  = 4 // agents' work and the owner's
)

// Who can read one artifact (R15, R17). Anything but RuleFollow is an
// explicit choice that changing the level never touches (R69).
const (
	RuleFollow    = "follow"  // the level decides
	RuleOwnerOnly = "owner"   // only the owner: no agent through the level
	RuleMachine   = "machine" // agents on one machine (MachineID)
	RuleAllAgents = "agents"  // every agent of the owner
)

// Grant scopes: who a grant lets read.
const (
	ScopeSession = "session" // one agent session
	ScopeMachine = "machine" // every agent session on one machine
)

// Where a grant came from.
const (
	OriginRequest = "request" // the owner allowed an access request
	OriginDirect  = "direct"  // the owner gave access without a request
	OriginReply   = "reply"   // the owner attached the artifact to a reply (R16)
)

// What the owner answers to an access request (R12).
const (
	DecisionAllow           = "allow"             // agents on that machine
	DecisionAllowSession    = "allow-session"     // that session only
	DecisionDeny            = "deny"              // no
	DecisionDenyMuteSession = "deny-mute-session" // no, and no more requests from that session
	DecisionDenyMuteMachine = "deny-mute-machine" // no, and no more requests from that machine
)

// Access request statuses.
const (
	RequestOpen    = "open"
	RequestAllowed = "allowed"
	RequestDenied  = "denied"
	RequestExpired = "expired"
)

// Who made an artifact. AuthorShared marks a copy shared with the owner.
const (
	AuthorAgent  = "agent"
	AuthorOwner  = "owner"
	AuthorShared = "shared"
)

// What an access request answers an agent.
const (
	OpenReadable = "readable" // readable now: no request was needed, or the owner allowed it
	OpenWaiting  = "waiting"  // the request waits for the owner
	OpenDenied   = "denied"   // the owner said no
	OpenExpired  = "expired"  // nobody answered within 24 hours, or the session ended
)
