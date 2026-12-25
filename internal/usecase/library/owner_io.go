package library

import (
	"encoding/json"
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
}

// PostView is one post as the owner sees it.
type PostView struct {
	QuestionOnly bool             `json:"question_only,omitempty"`
	ID           string           `json:"id"`
	Seq          int              `json:"seq"`
	Title        string           `json:"title"`
	Summary      string           `json:"summary,omitempty"` // the Markdown source: a canvas body, for editing
	SummaryHTML  string           `json:"summary_html,omitempty"`
	Attachments  []AttachmentView `json:"attachments"`
	CreatedAt    int64            `json:"created_at"`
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
	// asking agent's machine get access to each.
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
}

// ReplyOutput is the reply the owner just added.
type ReplyOutput struct {
	ReplyID string `json:"reply"`
}

// ThreadStatusInput sets a thread's status.
type ThreadStatusInput struct {
	Status string `json:"status"`
	// PostID is the round being approved: required when approving, and must
	// still be the thread's latest post.
	PostID string `json:"post_id,omitempty"`
}
