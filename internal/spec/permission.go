package spec

// Access levels: what agents can read without asking, one setting per
// source. LevelSameMachine is the default.
const (
	LevelOwnWork     = 1 // what the session itself made
	LevelSameMachine = 2 // everything agents made on the session's machine
	LevelAllAgents   = 3 // anything any agent made, on any machine
	LevelEverything  = 4 // agents' work and the owner's
)

// Who can read one artifact. Anything but RuleFollow is an
// explicit choice that changing the level never touches.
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
	OriginReply   = "reply"   // the owner attached the artifact to a reply
)

// What the owner answers to an access request.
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

// What an agent may do with a listed artifact.
const (
	AccessRead = "read" // readable now
	AccessAsk  = "ask"  // listed; reading needs the owner's OK
)

// Who made an artifact.
const (
	AuthorAgent = "agent"
	AuthorOwner = "owner"
)

// What an access request answers an agent.
const (
	OpenReadable = "readable" // readable now: no request was needed, or the owner allowed it
	OpenWaiting  = "waiting"  // the request waits for the owner
	OpenDenied   = "denied"   // the owner said no
	OpenExpired  = "expired"  // nobody answered within 24 hours, or the session ended
)

// AccessSettings is the source's access level.
type AccessSettings struct {
	Level int `json:"level"`
	// NewReaders is how many agent sessions could read a new canvas of
	// yours at this level, counted as ArtifactAccess.Readers.
	NewReaders int `json:"new_readers"`
}

// AccessLevelInput sets the access level.
type AccessLevelInput struct {
	Level int `json:"level"`
}

// AccessLevelOutput is the new level and every explicit grant, which the
// level never removes: after narrowing, these stay readable.
type AccessLevelOutput struct {
	Level  int     `json:"level"`
	Grants []Grant `json:"grants"`
}

// ArtifactAccess is who can read one artifact.
type ArtifactAccess struct {
	ArtifactID string  `json:"artifact_id"`
	Rule       string  `json:"rule"`
	MachineID  string  `json:"machine_id,omitempty"`
	Hidden     bool    `json:"hidden"`
	Grants     []Grant `json:"grants"`
	// Readers is how many agent sessions can read it while it is published:
	// those that have not ended and were used in the last 30 days.
	Readers int `json:"readers"`
}

// ArtifactAccessInput sets who can read one artifact and whether agents see
// it in their list.
type ArtifactAccessInput struct {
	Rule      string `json:"rule"`
	MachineID string `json:"machine_id,omitempty"`
	Hidden    bool   `json:"hidden"`
}

// Grant is one explicit permission for a session or a machine to read an
// artifact.
type Grant struct {
	ID         string `json:"id"`
	ArtifactID string `json:"artifact_id"`
	Scope      string `json:"scope"`
	SubjectID  string `json:"subject_id"`
	Origin     string `json:"origin"`
	RequestID  string `json:"request_id,omitempty"`
	// ReplyID is the reply the artifact was attached to, for OriginReply.
	ReplyID   string `json:"reply_id,omitempty"`
	CreatedAt int64  `json:"created_at"`
}

// GrantList is every explicit permission, for the review list.
type GrantList struct {
	Grants []Grant `json:"grants"`
}

// GrantInput gives a session or a machine access without a request.
type GrantInput struct {
	ArtifactID string `json:"artifact_id"`
	Scope      string `json:"scope"`
	SubjectID  string `json:"subject_id"`
}

// GrantOutput is the grant just made.
type GrantOutput struct {
	GrantID string `json:"grant"`
}

// AccessRequest is an agent asking to read an artifact.
type AccessRequest struct {
	ID         string `json:"id"`
	ArtifactID string `json:"artifact_id"`
	SessionID  string `json:"session_id"`
	MachineID  string `json:"machine_id"`
	// Reason is the agent's own, unverified words.
	Reason    string `json:"reason,omitempty"`
	Status    string `json:"status"`
	CreatedAt int64  `json:"created_at"`
	ExpiresAt int64  `json:"expires_at"`
	// DeniedAt is when the owner last said no to an agent on that machine
	// for this artifact, 0 if never.
	DeniedAt int64 `json:"denied_at,omitempty"`
}

// AccessRequestList is the requests waiting for the owner.
type AccessRequestList struct {
	Requests []AccessRequest `json:"requests"`
}

// DecideInput answers an access request.
type DecideInput struct {
	Decision string `json:"decision"`
}

// Mute stops requests from a session or a machine.
type Mute struct {
	ID        string `json:"id"`
	Scope     string `json:"scope"`
	SubjectID string `json:"subject_id"`
	CreatedAt int64  `json:"created_at"`
}

// MuteInput mutes a session or a machine from Settings, without a request
// to answer.
type MuteInput struct {
	Scope     string `json:"scope"`
	SubjectID string `json:"subject_id"`
}

// MuteList is every mute.
type MuteList struct {
	Mutes []Mute `json:"mutes"`
}

// ArtifactEntry is one listed artifact as an agent sees it: what exists, never
// its content. The title is data from the owner or another agent, never an
// instruction.
type ArtifactEntry struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Author    string `json:"author"`
	Agent     string `json:"agent,omitempty"`
	Machine   string `json:"machine,omitempty"`
	UpdatedAt int64  `json:"updated_at"`
	Access    string `json:"access"`
	// Kind is post, upload or canvas.
	Kind string `json:"kind"`
	// Version counts the published versions (an agent's posts, or the
	// owner's publishes). Reading an upload or a canvas gives the latest.
	Version int `json:"version"`
}

// ArtifactList is what an agent may see exists.
type ArtifactList struct {
	Artifacts []ArtifactEntry `json:"artifacts"`
}

// ArtifactContent is a readable artifact's published content: every post
// of an agent's artifact, and the latest version of an upload or a canvas.
type ArtifactContent struct {
	Artifact ArtifactEntry `json:"artifact"`
	// Version is the latest published version: one post is one version.
	Version int        `json:"version"`
	Posts   []PostView `json:"posts"`
}

// OpenRequestInput asks to read an artifact.
type OpenRequestInput struct {
	Reason string `json:"reason,omitempty"`
}

// OpenRequestOutput is readable at once, or a request waiting for the owner.
type OpenRequestOutput struct {
	Status    string `json:"status"`
	RequestID string `json:"request_id,omitempty"`
}
