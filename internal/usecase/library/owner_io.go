package library

import (
	"encoding/json"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// ThreadView is everything the apps need to show one thread.
type ThreadView struct {
	Thread    ThreadSummary  `json:"thread"`
	Posts     []PostView     `json:"posts"`
	Questions []QuestionView `json:"questions"`
	Replies   []ReplyView    `json:"replies"`
	// Origin is set on an artifact opened from a .cadenza file.
	Origin *FileOrigin `json:"origin,omitempty"`
	// ArchivedBy is set while an agent's archiving of it stands.
	ArchivedBy *ArchivedBy `json:"archived_by,omitempty"`
	// Draft is set on a canvas that has a draft.
	Draft *NoteDraft `json:"draft,omitempty"`
	// Titled is told to the owner of a canvas whose latest version is the text
	// now: false when nobody wrote its title and the server took it from the
	// text. Left out when that isn't known, as before 0.3.16.
	Titled *bool `json:"titled,omitempty"`
}

// ArchivedBy is the agent (its id) that archived an artifact, and when (Unix ms).
type ArchivedBy struct {
	Agent string `json:"agent"`
	At    int64  `json:"at"`
}

// NoteDraft is the draft of a canvas as its thread names it: where the
// editor saves to, and whether it holds text that is no version yet.
type NoteDraft struct {
	ID          string `json:"id"`
	Revision    int64  `json:"revision"`
	BaseVersion int    `json:"base_version,omitempty"`
	Live        bool   `json:"live,omitempty"`
	Dirty       bool   `json:"dirty,omitempty"`
	UpdatedAt   int64  `json:"updated_at"`
}

// PostView is one post as the owner sees it.
type PostView struct {
	SaveID       string           `json:"save_id,omitempty"`
	Lang         string           `json:"lang,omitempty"`
	QuestionOnly bool             `json:"question_only,omitempty"`
	ID           string           `json:"id"`
	Seq          int              `json:"seq"`
	Title        string           `json:"title"`
	Summary      string           `json:"summary,omitempty"` // the Markdown source: a canvas body, for editing
	SummaryHTML  string           `json:"summary_html,omitempty"`
	Attachments  []AttachmentView `json:"attachments"`
	CreatedAt    int64            `json:"created_at"`
	// MadeBy is who made this version. Only the owner's own library and
	// agents that can read the artifact see it, never a copy.
	MadeBy *MadeBy `json:"made_by,omitempty"`
	// BaseVersion is the version it was made from, when its maker said.
	BaseVersion int `json:"base_version,omitempty"`
	// RestoredFrom is the seq of the version this one puts back; left out for
	// a new one, and in what agents and copies get.
	RestoredFrom int `json:"restored_from,omitempty"`
	// AuthorID is the invited person who made it, for whoever names them.
	AuthorID    kernel.OwnerID `json:"-"`
	AuthorAgent string         `json:"-"`
}

// MadeByPerson is the MadeBy kind of an invited person's version.
const MadeByPerson = "person"

// MadeBy is who made a version: the owner, or an agent session with the
// names it and its computer had then. A version from before makers were
// recorded has only the kind.
type MadeBy struct {
	Kind      string `json:"kind"` // agent, owner or person
	SessionID string `json:"session_id,omitempty"`
	Agent     string `json:"agent,omitempty"`
	Machine   string `json:"machine,omitempty"`
	// From says who it is when an invited person made it (kind "person").
	From string `json:"from,omitempty"`
	// Ended: that session gets nothing more. Only the owner's apps are told.
	Ended bool `json:"ended,omitempty"`
}

// AttachmentView is a stored attachment. For templates, Data is the filled
// data with markdown slots already rendered to sanitised HTML.
type AttachmentView struct {
	Index    int             `json:"index"`
	Template string          `json:"template,omitempty"`
	Version  int             `json:"version,omitempty"`
	Data     json.RawMessage `json:"data,omitempty"`
	File     *media.FileRef  `json:"file,omitempty"`
}

// QuestionView is one question as the owner sees it.
type QuestionView struct {
	ID         string   `json:"id"`
	PostID     string   `json:"post_id,omitempty"`
	TextHTML   string   `json:"text_html"`
	Choices    []string `json:"choices,omitempty"`
	Waiting    bool     `json:"waiting"`
	Status     string   `json:"status"`
	ReplacedBy string   `json:"replaced_by,omitempty"`
	// Review: the agent asks for the owner's OK, answered with a verdict.
	Review    bool  `json:"review,omitempty"`
	CreatedAt int64 `json:"created_at"`
	// N is the question's place, from 1, among those sent with its post.
	N     int    `json:"n,omitempty"`
	Key   string `json:"key,omitempty"`
	Group string `json:"group,omitempty"`
	// At is the part the question comes after; without it, it shows at the top.
	At        *Place `json:"at,omitempty"`
	Recommend string `json:"recommend,omitempty"`
	Reason    string `json:"reason,omitempty"`
	// AskHTML is the question alone, set when TextHTML also holds the
	// proposal or the recommendation for apps that don't know them.
	AskHTML string `json:"ask_html,omitempty"`
	// ProposalHTML: answered with a decision (approve, change or reject).
	ProposalHTML string `json:"proposal_html,omitempty"`
	ClosedAt     int64  `json:"closed_at,omitempty"`
	// AskedBy is the agent session that asked: its answer goes there.
	AskedBy *AgentRef `json:"asked_by,omitempty"`
}

// ReplyView is one owner reply with the agent's answer and delivery state.
type ReplyView struct {
	Response
	AgentReply   string `json:"agent_reply,omitempty"`
	AgentReplyAt int64  `json:"agent_reply_at,omitempty"`
	Delivered    bool   `json:"delivered"`
	// SessionEnded, on an answer: the agent session it is for has ended, so
	// it can't be corrected. A correction that waits already still reaches an
	// expired session if the agent resumes it.
	SessionEnded bool `json:"session_ended,omitempty"`
	// To is the agent session it is for; absent when nobody gets it.
	To *AgentRef `json:"to,omitempty"`
	// AuthorID is the invited person who wrote it, for whoever names them.
	AuthorID    kernel.OwnerID `json:"-"`
	AuthorAgent string         `json:"-"`
}

// AnswerInput answers a question. A review question takes a Verdict
// (approve, or request_changes, usually with Text) instead of a choice.
type AnswerInput struct {
	Choice  string `json:"choice,omitempty"`
	Text    string `json:"text,omitempty"`
	Verdict string `json:"verdict,omitempty"`
	// PostID names the round the owner reviewed; on a review verdict it must
	// still be the thread's latest post, or the answer is rejected as stale.
	PostID string `json:"post_id,omitempty"`
	// Spot is the part of that round a request for changes is about.
	Spot  *Spot           `json:"spot,omitempty"`
	Files []media.FileRef `json:"files,omitempty"`
	// Artifacts are your uploads and canvases to attach: agents on the
	// machine of the agent that gets the reply get access to each.
	Artifacts []string `json:"artifacts,omitempty"`
	// Again corrects an answer the agent already has: the question stays
	// answered and the agent gets this one as a correction.
	Again bool `json:"again,omitempty"`
	// Decision answers a proposal: approve, change (Text is the new
	// wording) or reject. Note is the remark that goes with it.
	Decision string `json:"decision,omitempty"`
	Note     string `json:"note,omitempty"`
	// Skip leaves the question out: the agent is told not to wait for it.
	Skip bool `json:"skip,omitempty"`
	// SessionID sends it to this agent session instead of the one that
	// asked: one that can edit the artifact.
	SessionID string `json:"session_id,omitempty"`
}

// ReplyInput is a note, verdict, pinned comment or sketch on a post.
type ReplyInput struct {
	PostID  string          `json:"post_id"`
	Kind    string          `json:"kind"`
	Text    string          `json:"text,omitempty"`
	Verdict string          `json:"verdict,omitempty"`
	Spot    *Spot           `json:"spot,omitempty"`
	Files   []media.FileRef `json:"files,omitempty"`
	Extra   json.RawMessage `json:"extra,omitempty"` // sketch: text labels
	// Artifacts are your uploads and canvases to attach, as in AnswerInput.
	Artifacts []string `json:"artifacts,omitempty"`
	// SessionID sends it to this agent session instead of the one that made
	// the version: one that can edit the artifact.
	SessionID string `json:"session_id,omitempty"`
	// SendID names this send: the same reply again with it stores nothing
	// and returns the first one.
	SendID string `json:"send_id,omitempty"`
}

// ReplyOutput is the reply the owner just added.
type ReplyOutput struct {
	Mentions []string `json:"mentions,omitempty"`
	ReplyID  string   `json:"reply"`
	// To is the agent session that gets it; absent when nobody does.
	To *AgentRef `json:"to,omitempty"`
	// TakenBack: the same send stored this reply earlier and the owner took
	// it back since, so nothing is there.
	TakenBack bool `json:"taken_back,omitempty"`
	to        string
}

// ThreadStatusInput sets a thread's status.
type ThreadStatusInput struct {
	Status string `json:"status"`
	// PostID is the round being approved: required when approving, and must
	// still be the thread's latest post.
	PostID string `json:"post_id,omitempty"`
}
