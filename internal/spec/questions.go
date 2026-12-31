package spec

import "github.com/mutex-solutions/cadenza/internal/media"

// Limits on questions sent with a post, which the CLI checks before sending.
const (
	// MaxPostQuestions is the most questions one post can ask.
	MaxPostQuestions = 100
)

// QuestionWithdrawn is the status of a question the agent that asked took back.
const QuestionWithdrawn = "withdrawn"

// WithdrawSince is the first release whose CLI knows the withdrawn status.
const WithdrawSince = "0.3.5"

// Decisions on a proposal.
const (
	DecisionApprove = "approve"
	DecisionChange  = "change"
	DecisionReject  = "reject"
)

// FeatureQuestions names what this page adds: questions sent with a post, proposals, skip, withdraw,
// post-answers and send-answers.
const FeatureQuestions = "questions"

// PostQuestion is one question sent with a post, or what `ask` says about a
// question besides its text.
type PostQuestion struct {
	Key       string   `json:"key,omitempty"`
	Group     string   `json:"group,omitempty"`
	Text      string   `json:"text"`
	Choices   []string `json:"choices,omitempty"`
	Recommend string   `json:"recommend,omitempty"`
	Reason    string   `json:"reason,omitempty"`
	Proposal  string   `json:"proposal,omitempty"`
	At        string   `json:"at,omitempty"`
}

// Place is where a question shows in its version.
type Place struct {
	Attachment int `json:"attachment"`
	// Page is set in a post with pages; with no Block the place is the page.
	Page  string `json:"page,omitempty"`
	Block string `json:"block,omitempty"`
}

// WithdrawInput names the agent's own questions to take back: question ids,
// or post ids for every open question the session asked on that version.
type WithdrawInput struct {
	IDs []string `json:"ids"`
}

// WithdrawOutput lists the questions withdrawn now and those that were already.
type WithdrawOutput struct {
	Withdrawn []string `json:"withdrawn"`
	Already   []string `json:"already,omitempty"`
}

// PostAnswers is the state of the questions a session asked on one version.
type PostAnswers struct {
	PostID   string       `json:"post"`
	ThreadID string       `json:"thread"`
	Status   string       `json:"status"` // open while a question waits, else closed
	Open     int          `json:"open"`
	Items    []PostAnswer `json:"items"`
	// NextStep is set when comments came with an answer: how to get them, and
	// when one has files: what they are for.
	NextStep string `json:"next_step,omitempty"`
}

// PostAnswer is one question of a version and its answer, if it has one.
type PostAnswer struct {
	QuestionID string    `json:"question"`
	Key        string    `json:"key,omitempty"`
	N          int       `json:"n,omitempty"`
	Status     string    `json:"status"`
	Answer     *Response `json:"answer,omitempty"`
	// History: the answer went to another session, which has it. There is
	// nothing to acknowledge.
	History bool `json:"history,omitempty"`
	// PickedUp: this session already got the answer from an earlier call.
	PickedUp bool `json:"picked_up,omitempty"`
}

// SendAnswersInput is everything the owner collected and sends at once.
type SendAnswersInput struct {
	SendID   string          `json:"send_id"`
	Answers  []QueuedAnswer  `json:"answers,omitempty"`
	Comments []QueuedComment `json:"comments,omitempty"`
	Review   *QueuedReview   `json:"review,omitempty"`
}

// QueuedAnswer answers one question: a choice, text, a decision on a
// proposal, or a skip.
type QueuedAnswer struct {
	QuestionID string `json:"question_id"`
	Choice     string `json:"choice,omitempty"`
	Text       string `json:"text,omitempty"`
	Decision   string `json:"decision,omitempty"`
	Note       string `json:"note,omitempty"`
	Skip       bool   `json:"skip,omitempty"`
	// SessionID sends it to this agent session instead of the one that
	// asked: one that can edit the artifact.
	SessionID string `json:"session_id,omitempty"`
	// Files go with it, as in AnswerInput.
	Files []media.FileRef `json:"files,omitempty"`
}

// QueuedComment is a note or pinned comment on a version.
type QueuedComment struct {
	PostID string `json:"post_id"`
	Kind   string `json:"kind"`
	Text   string `json:"text"`
	Spot   *Spot  `json:"spot,omitempty"`
	// SessionID sends it to this agent session instead of the one that made
	// the version.
	SessionID string `json:"session_id,omitempty"`
	// SendID names this comment, made by the app when it was queued: the same
	// comment again with it, also in another send, is stored once.
	SendID string `json:"send_id,omitempty"`
	// Files go with it, as in ReplyInput.
	Files []media.FileRef `json:"files,omitempty"`
}

// QueuedReview is the verdict that goes with the collected comments.
type QueuedReview struct {
	QuestionID string `json:"question_id"`
	Verdict    string `json:"verdict"`
	Text       string `json:"text,omitempty"`
	PostID     string `json:"post_id,omitempty"`
	Spot       *Spot  `json:"spot,omitempty"`
	SessionID  string `json:"session_id,omitempty"`
	// Files go with it, as in AnswerInput.
	Files []media.FileRef `json:"files,omitempty"`
}

// SendAnswersOutput is the receipt of a send: the same send id gives it again.
type SendAnswersOutput struct {
	SendID  string      `json:"send_id"`
	Replies []SentReply `json:"replies"`
	// Open is how many questions of the artifact still wait.
	Open int `json:"open"`
	// Replayed: this send was stored by an earlier call; nothing was added.
	Replayed bool `json:"replayed,omitempty"`
}

// SentReply is one reply a send stored.
type SentReply struct {
	ReplyID    string `json:"reply"`
	QuestionID string `json:"question_id,omitempty"`
	// To is the agent session that gets it; absent when nobody does.
	To *AgentRef `json:"to,omitempty"`
}

// PostAnswers statuses.
const (
	AnswersOpen   = "open"
	AnswersClosed = "closed"
)
