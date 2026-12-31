package library

// What an agent may do with a listed artifact.
const (
	AccessRead = "read" // readable now
	AccessAsk  = "ask"  // listed; reading needs the owner's OK
)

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
	// Version counts the published versions (an agent's posts, or the
	// owner's publishes). Reading an upload or a canvas gives the latest.
	Version int `json:"version"`
}

// ArtifactList is what an agent may see exists.
type ArtifactList struct {
	Artifacts []ArtifactEntry `json:"artifacts"`
	// Next is set when there are more than the list holds: that this is only
	// the first part, and how to reach the rest.
	Next string `json:"next,omitempty"`
}

// ArtifactContent is a readable artifact's published content: every post
// of an agent's artifact, and the latest version of an upload or a canvas.
type ArtifactContent struct {
	Artifact ArtifactEntry `json:"artifact"`
	// Version is the latest published version: one post is one version.
	Version int        `json:"version"`
	Posts   []PostView `json:"posts"`
	// CanEdit: this session may add versions: it made the artifact, or the
	// owner allowed it.
	CanEdit bool `json:"can_edit,omitempty"`
	// Archived: nothing can be added to it until the owner brings it back, so
	// CanEdit is false whatever the session was allowed.
	Archived bool `json:"archived,omitempty"`
	// CanSaveNote is set on a note somebody else shared: whether this session
	// may save its text (SharedNoteSave). It never adds versions to one with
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
