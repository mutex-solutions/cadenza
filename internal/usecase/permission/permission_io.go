package permission

// AccessSettings is the source's access level.
type AccessSettings struct {
	Level int `json:"level"`
	// NewReaders is how many agent sessions could read a new canvas of
	// yours at this level, counted as ArtifactAccess.Readers.
	NewReaders int `json:"new_readers"`
	// AgentsEdit is what your agents may edit without asking: "own" (only
	// what each session made) or "each_other" (each other's work too).
	AgentsEdit string `json:"agents_edit"`
}

// AccessLevelOutput is the new level and every explicit grant, which the
// level never removes: after narrowing, these stay readable.
type AccessLevelOutput struct {
	Level  int         `json:"level"`
	Grants []GrantView `json:"grants"`
}

// ArtifactAccess is who can read one artifact.
type ArtifactAccess struct {
	ArtifactID string      `json:"artifact_id"`
	Rule       string      `json:"rule"`
	MachineID  string      `json:"machine_id,omitempty"`
	Hidden     bool        `json:"hidden"`
	Grants     []GrantView `json:"grants"`
	// Readers is how many agent sessions can read it while it is published:
	// those that have not ended and were used in the last 30 days.
	Readers int `json:"readers"`
	// AllAgents includes agents that have not started a session yet.
	AllAgents bool `json:"all_agents,omitempty"`
	// Unpublished: no agent sees anything of it now.
	Unpublished bool `json:"unpublished,omitempty"`
	// Editors are the live sessions that can edit it without having made it.
	Editors []EditorSession `json:"-"`
	// MadeBy is the agent session that made it; "" for the owner's own work.
	MadeBy string `json:"-"`
	// Maker is that session with its names when it was read on the way: it
	// lives and its key works. Nil says nothing about it.
	Maker *EditorSession `json:"-"`
}

// ArtifactAccessInput sets who can read one artifact and whether agents see
// it in their list.
type ArtifactAccessInput struct {
	Rule      string `json:"rule"`
	MachineID string `json:"machine_id,omitempty"`
	Hidden    bool   `json:"hidden"`
}

// GrantView is one explicit permission for a session or a machine to read an
// artifact.
type GrantView struct {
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
	Grants []GrantView `json:"grants"`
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

// MuteView stops requests from a session or a machine.
type MuteView struct {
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
	Mutes []MuteView `json:"mutes"`
}

// OpenRequestOutput is readable at once, or a request waiting for the owner.
type OpenRequestOutput struct {
	Status    string `json:"status"`
	RequestID string `json:"request_id,omitempty"`
	// Wants is edit when the agent asked to edit: a server that leaves it
	// out didn't understand the question.
	Wants string `json:"wants,omitempty"`
}
