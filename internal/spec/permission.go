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
	DecisionAllowSession    = "allow-session"     // that session only; View only for a request to edit
	DecisionAllowEdit       = "allow-edit"        // that session may edit (only for a request to edit)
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
	OpenEditable = "editable" // it may add versions: it made the artifact, or the owner allowed it
	OpenWaiting  = "waiting"  // the request waits for the owner
	OpenDenied   = "denied"   // the owner said no
	OpenExpired  = "expired"  // nobody answered within 24 hours, or the session ended
)

// What an access request asks for.
const (
	WantsRead = "read"
	WantsEdit = "edit"
)

// AccessSettings is the source's access level.
type AccessSettings struct {
	Level int `json:"level"`
	// NewReaders is how many agent sessions could read a new canvas of
	// yours at this level, counted as ArtifactAccess.Readers.
	NewReaders int `json:"new_readers"`
	// AgentsEdit is what your agents may edit without asking: AgentsEditOwn
	// or AgentsEditEachOther. A server before 0.3.5 leaves it out.
	AgentsEdit string `json:"agents_edit"`
}

// What your agents may edit without asking. Your own canvases always need
// Allow editing, and a View only or Don't allow you gave stays.
const (
	AgentsEditOwn       = "own"        // only what each agent session made itself
	AgentsEditEachOther = "each_other" // also any agent's work the session can read
)

// AgentsEditInput sets what your agents may edit without asking.
type AgentsEditInput struct {
	AgentsEdit string `json:"agents_edit"`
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
	// AllAgents includes agents that have not started a session yet.
	AllAgents bool `json:"all_agents,omitempty"`
	// Unpublished: no agent reads it or sees its title now. The rest is what counts once it is published again.
	Unpublished bool `json:"unpublished,omitempty"`
	// Maker is the agent session that made an agent's artifact: it can edit
	// without asking. No other session takes its place. Absent on your own
	// work.
	Maker *AgentRef `json:"maker,omitempty"`
	// Editors are the agent sessions that can add versions to it now, the
	// maker first: the ones an answer or a comment can be sent to.
	Editors []Editor `json:"editors"`
}

// How a session comes to edit an artifact.
const (
	EditorMaker   = "maker"   // it made the artifact
	EditorGrant   = "grant"   // you allowed this session (Can edit)
	EditorSetting = "setting" // your agents may edit each other's work
)

// Editor is one agent session that can edit an artifact, and why.
type Editor struct {
	SessionID string `json:"session_id"`
	Agent     string `json:"agent,omitempty"`
	Machine   string `json:"machine,omitempty"`
	Ended     bool   `json:"ended,omitempty"`
	By        string `json:"by"`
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
	// CanEdit: the session may add versions too (Can edit, else Can view).
	CanEdit bool `json:"can_edit"`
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
	// CanEdit also lets the session edit; only with scope session.
	CanEdit bool `json:"can_edit,omitempty"`
}

// GrantEditInput switches a session's grant between Can edit and Can view.
type GrantEditInput struct {
	CanEdit bool `json:"can_edit"`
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
	Reason string `json:"reason,omitempty"`
	// Wants is read, or edit when the agent asks to add versions too.
	Wants     string `json:"wants"`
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
	// Notice comes before any words supplied by another account.
	Notice    string `json:"notice,omitempty"`
	SharedBy  string `json:"shared_by,omitempty"`
	ID        string `json:"id"`
	Title     string `json:"title"`
	Author    string `json:"author"`
	Agent     string `json:"agent,omitempty"`
	Machine   string `json:"machine,omitempty"`
	UpdatedAt int64  `json:"updated_at"`
	Access    string `json:"access"`
	// Kind is post, upload or canvas.
	Kind string `json:"kind"`
	// Version is the number of the latest version (an agent's post, or the
	// owner's publish), as reading it gives; 0 when it holds only questions.
	Version int `json:"version"`
}

// ArtifactList is what an agent may see exists.
type ArtifactList struct {
	Artifacts []ArtifactEntry `json:"artifacts"`
	// Next is set when there are more than the list holds: that this is only
	// the first part, and how to reach the rest.
	Next string `json:"next,omitempty"`
}

// OriginalsQuery opts in to shared artifacts and their separate file route.
type OriginalsQuery struct {
	Originals bool `json:"originals,omitempty"`
}

// ArtifactQuery is the query string of GET /api/v1/artifacts/{id}.
type ArtifactQuery struct {
	Originals bool `json:"originals,omitempty"`
	// DecisionsBefore is an answer's decisions_before: it gives the decisions
	// before those.
	DecisionsBefore string `json:"decisions_before,omitempty"`
}

// ArtifactContent is a readable artifact's published content: every post
// of an agent's artifact, and the latest version of an upload or a canvas.
type ArtifactContent struct {
	Artifact ArtifactEntry `json:"artifact"`
	// Version is the latest published version, the one to build on. A post
	// that is only a question has a number of its own but is no version.
	Version int        `json:"version"`
	Posts   []PostView `json:"posts"`
	// CanEdit: this session may add versions: it made the artifact, or the
	// owner allowed it.
	CanEdit bool `json:"can_edit"`
	// Archived: nothing can be added to it until the owner brings it back, so
	// CanEdit is false whatever the session was allowed.
	Archived bool `json:"archived,omitempty"`
	// CanSaveNote is set on a note somebody else shared: whether this session
	// may save its text (shared-note-save). It never adds versions to one with
	// a post, so CanEdit stays false.
	CanSaveNote *bool `json:"can_save_note,omitempty"`
	// Decisions are what the owner answered and commented on this artifact,
	// once the agent it was for picked it up: history for a session that can
	// edit, not a task, and without the files.
	Decisions []Decision `json:"decisions,omitempty"`
	// DecisionsBefore is set when there are earlier ones: open the artifact
	// again with it to read them.
	DecisionsBefore string `json:"decisions_before,omitempty"`
}

// Decision is one answer or comment of the owner, as agents that can edit
// the artifact read it afterwards.
type Decision struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Question string `json:"question,omitempty"`
	// QuestionID and Key tell questions with the same words apart; Key is the
	// agent's own name for it.
	QuestionID string `json:"question_id,omitempty"`
	Key        string `json:"key,omitempty"`
	// From says whose words these are when an invited person wrote them and
	// not your human. Text and Note start with it too.
	From    string `json:"from,omitempty"`
	Choice  string `json:"choice,omitempty"`
	Text    string `json:"text,omitempty"`
	Verdict string `json:"verdict,omitempty"`
	// Decision is the owner's word on a proposal: approve, change (Text is
	// the new wording) or reject. Note is their remark on it.
	Decision string `json:"decision,omitempty"`
	Note     string `json:"note,omitempty"`
	// Skipped: the owner left this question out.
	Skipped bool   `json:"skipped,omitempty"`
	PostID  string `json:"post_id,omitempty"`
	// Version is the version it is about, 0 when none.
	Version int `json:"version,omitempty"`
	// ForAgent and ForMachine name who it was for; Mine: this session.
	ForAgent   string `json:"for_agent,omitempty"`
	ForMachine string `json:"for_machine,omitempty"`
	Mine       bool   `json:"mine,omitempty"`
	CreatedAt  int64  `json:"created_at"`
}

// OpenRequestInput asks to read an artifact, or with Edit to edit it.
type OpenRequestInput struct {
	Reason string `json:"reason,omitempty"`
	// Edit asks to add versions to the artifact, not only to read it.
	Edit bool `json:"edit,omitempty"`
}

// OpenRequestOutput is readable or editable at once, or a request waiting
// for the owner.
type OpenRequestOutput struct {
	Status    string `json:"status"`
	RequestID string `json:"request_id,omitempty"`
	// Wants is edit when the agent asked to edit: a server that leaves it
	// out didn't understand the question.
	Wants string `json:"wants,omitempty"`
}
