package spec

import (
	"encoding/json"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// Values the CLI checks or sends before the server sees them, so the CLI and
// the server agree without the CLI importing the server's packages.
const (
	// LatestThread stands for the session's most recent open thread wherever
	// an agent command takes a thread id.
	LatestThread = "latest"
	// MaxSummary is the longest post summary, in characters.
	MaxSummary = 4000
	// MaxAttachments counts templates and files together on one post.
	MaxAttachments = 20
)

// ShowInput posts work. With neither ThreadID nor NewThread, the post goes to
// the session's most recent open thread, or a new thread named Title.
type ShowInput struct {
	Lang        string       `json:"lang,omitempty" jsonschema:"artifact language (BCP 47 e.g. vi or en-GB); omit to keep it"`
	ThreadID    string       `json:"thread_id,omitempty" jsonschema:"post to this thread"`
	NewThread   bool         `json:"new_thread,omitempty" jsonschema:"always start a new thread"`
	Title       string       `json:"title" jsonschema:"thread title when starting one; also the post title"`
	Summary     string       `json:"summary,omitempty" jsonschema:"one or two sentences, markdown"`
	Notify      string       `json:"notify_title,omitempty" jsonschema:"short title for the notification; defaults to the thread title"`
	RetryID     string       `json:"retry_id" jsonschema:"repeat the same retry id to retry without creating a duplicate"`
	Attachments []Attachment `json:"attachments" jsonschema:"one or more filled templates or files"`
	// Review asks the owner to approve the post: it adds a review
	// question, returned as QuestionID. Templates such as plan set it by default.
	Review bool `json:"review,omitempty" jsonschema:"ask your human to approve this post; wait on the returned question"`
	// Questions are asked with the post: one notification for all of them.
	Questions []PostQuestion `json:"questions,omitempty" jsonschema:"questions asked with this post, each with choices, a recommendation or a proposal, and the part it comes after"`
	// BaseVersion is the version of the artifact this post was made from:
	// the one `open` returned. Any other than the latest refuses it.
	BaseVersion int `json:"base_version,omitempty" jsonschema:"with thread_id: the version you opened and built on"`
}

// ReviewQuestion is the text of the review question a post with Review asks.
const ReviewQuestion = "Approve this?"

// Attachment is a filled template or a single file.
type Attachment struct {
	Template string          `json:"template,omitempty"`
	Version  int             `json:"version,omitempty"` // 0 = latest
	Data     json.RawMessage `json:"data,omitempty"`
	File     *media.FileRef  `json:"file,omitempty"`
}

// HeaderMCPRetry carries the old remote retry id alongside a local post.
// Older servers ignore the header and still see the usual CLI retry id.
const HeaderMCPRetry = "Cadenza-Mcp-Retry"

// PostRetryID keeps the CLI’s original two steps: hash the built post before
// adding questions, then include that id when hashing the post with questions.
// The version the agent saw is a precondition, not part of the content.
func PostRetryID(session string, in ShowInput) string {
	hash := func() string {
		data, _ := json.Marshal([]any{session, "post", in})
		return "cli-" + kernel.HashSecret(string(data))[:24]
	}
	questions := in.Questions
	in.RetryID, in.BaseVersion, in.Questions = "", 0, nil
	id := hash()
	if len(questions) == 0 {
		return id
	}
	in.RetryID, in.Questions = id, questions
	return hash()
}

// ShowOutput is where a post landed: its thread and post.
type ShowOutput struct {
	Mentions []MentionResult `json:"mentions,omitempty"`
	ThreadID string          `json:"thread"`
	PostID   string          `json:"post"`
	URL      string          `json:"url"`
	// QuestionID is set when the post also asked a question (the options template).
	QuestionID string `json:"question,omitempty"`
	// QuestionStatus is set when this is an earlier post returned again and
	// its question is no longer open: nothing waits for an answer.
	QuestionStatus string `json:"question_status,omitempty"`
	// QuestionIDs are the questions sent with the post, in the order sent.
	QuestionIDs []string `json:"questions,omitempty"`
	// Warnings say what was accepted but not as asked: a part that doesn't
	// exist, or questions still open on an earlier version.
	Warnings []string `json:"warnings,omitempty"`
	// Version is the number of the version the post became; left out for a
	// post that is only a question, which is no version to build on.
	Version int `json:"version,omitempty"`
}

// DoneOutput says which artifact done marked ready: without an id it is the
// session's latest, which the agent can't know.
type DoneOutput struct {
	OK       bool   `json:"ok"`
	ThreadID string `json:"thread,omitempty"`
	Title    string `json:"title,omitempty"`
	// OpenQuestions is how many questions of this session on it still wait
	// for the owner; NextStep then says how to get or take back the answers.
	OpenQuestions int    `json:"open_questions,omitempty"`
	NextStep      string `json:"next_step,omitempty"`
}

// AskInput asks the owner a question.
type AskInput struct {
	ThreadID  string   `json:"thread_id,omitempty" jsonschema:"thread to ask in; defaults to the session's most recent open thread"`
	PostID    string   `json:"post_id,omitempty" jsonschema:"the post the question is about"`
	Text      string   `json:"text" jsonschema:"the question, markdown"`
	Choices   []string `json:"choices,omitempty" jsonschema:"optional answers to pick from"`
	Waiting   bool     `json:"waiting,omitempty" jsonschema:"the agent is blocked on this answer"`
	Replaces  string   `json:"replaces,omitempty" jsonschema:"id of an older open question this one replaces"`
	Notify    string   `json:"notify_title,omitempty"`
	RetryID   string   `json:"retry_id"`
	NewThread bool     `json:"new_thread,omitempty"`
	Title     string   `json:"title,omitempty" jsonschema:"thread title if a new thread is started"`
	// Review makes the question a review: the owner answers with a verdict
	// (approve or request changes), never a choice.
	Review bool `json:"review,omitempty" jsonschema:"ask your human to approve; they answer approve or request changes"`
	// Why, IfYes and IfNo give a standalone question (no post_id) its
	// context: it is posted as a decision version of its own.
	Why   string `json:"why,omitempty" jsonschema:"why you ask: the reason and facts that matter; required without post_id"`
	IfYes string `json:"if_yes,omitempty" jsonschema:"what you do if your human approves or says yes"`
	IfNo  string `json:"if_no,omitempty" jsonschema:"what you do if your human asks for changes or says no"`
	// What the question says besides its text, as for one sent with a post.
	At        string `json:"at,omitempty" jsonschema:"the part of the post the question comes after; needs post_id"`
	Recommend string `json:"recommend,omitempty" jsonschema:"the choice you recommend; it is marked, never picked"`
	Reason    string `json:"reason,omitempty" jsonschema:"one sentence on why you recommend or propose it"`
	Proposal  string `json:"proposal,omitempty" jsonschema:"what you propose, markdown; your human approves, changes or rejects it"`
	Key       string `json:"key,omitempty" jsonschema:"your own id for this item; it comes back with the answer"`
	Group     string `json:"group,omitempty" jsonschema:"a heading questions that belong together share"`
}

// AskOutput is the question an agent just asked.
type AskOutput struct {
	QuestionID string `json:"question"`
	ThreadID   string `json:"thread"`
	URL        string `json:"url"`
	// Warnings: the part named with at doesn't exist, so the question shows at the top.
	Warnings []string `json:"warnings,omitempty"`
}

// Question statuses.
const (
	QuestionOpen      = "open"
	QuestionAnswered  = "answered"
	QuestionReplaced  = "replaced"
	QuestionDismissed = "dismissed"
)

// WaitOutput is the state of a question after waiting.
type WaitOutput struct {
	QuestionID string `json:"question"`
	Status     string `json:"status"`
	// Answer is set when Status is answered.
	Answer *Response `json:"answer,omitempty"`
	// ReplacedBy is the newer question or post that replaced this one.
	ReplacedBy string `json:"replaced_by,omitempty"`
	// NextStep is set when comments came with the answer: how to get them, and
	// when it has files: what they are for.
	NextStep string `json:"next_step,omitempty"`
}

// Reply kinds.
const (
	ReplyAnswer  = "answer"
	ReplyNote    = "note"
	ReplyVerdict = "verdict"
	ReplyComment = "comment"
	ReplySketch  = "sketch"
)

// Verdicts.
const (
	VerdictApprove        = "approve"
	VerdictRequestChanges = "request_changes"
)

// Response is one thing the owner sent, as the agent receives it.
type Response struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	ThreadID   string `json:"thread"`
	PostID     string `json:"post,omitempty"`
	QuestionID string `json:"question,omitempty"`
	Question   string `json:"question_text,omitempty"`
	// Correction: this answer replaces one you already got to the same question.
	Correction bool `json:"correction,omitempty"`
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
	// Skipped: the owner left this question out. Don't wait for it.
	Skipped bool `json:"skipped,omitempty"`
	// Key is the id the agent gave the question.
	Key string `json:"key,omitempty"`
	// SendID is the same on everything your human sent together.
	SendID string          `json:"send_id,omitempty"`
	Spot   *Spot           `json:"spot,omitempty"`
	Files  []ResponseFile  `json:"files,omitempty"`
	Extra  json.RawMessage `json:"extra,omitempty"`
	// Artifacts are the owner's artifacts attached to the reply. Your
	// machine can read them now: open each one by its id.
	Artifacts []string `json:"artifacts,omitempty"`
	CreatedAt int64    `json:"created_at"`
}

// ResponseFile is a file the owner attached. The server gives a signed URL;
// the CLI downloads it and sets Path.
type ResponseFile struct {
	media.FileRef
	URL  string `json:"url,omitempty"`
	Path string `json:"path,omitempty"`
}

// ReplyFiles are the files of one reply, fetched again.
type ReplyFiles struct {
	ReplyID string `json:"reply"`
	// NextStep says what the files are for.
	NextStep string         `json:"next_step,omitempty"`
	Files    []ResponseFile `json:"files"`
}

// Spot is where a pinned comment points.
type Spot struct {
	Attachment int     `json:"attachment"`        // index in the post
	Block      string  `json:"block,omitempty"`   // block or slot name
	Line       int     `json:"line,omitempty"`    // code, diff: 1-based line
	Side       string  `json:"side,omitempty"`    // diff: "old" or "new"
	File       string  `json:"file,omitempty"`    // diff of several files: the one the line is in, by its new name
	X          float64 `json:"x,omitempty"`       // image, webpage: 0..1 of width
	Y          float64 `json:"y,omitempty"`       // image, webpage: 0..1 of height
	W          float64 `json:"w,omitempty"`       // optional area width, 0..1
	H          float64 `json:"h,omitempty"`       // optional area height, 0..1
	TimeMS     int64   `json:"time_ms,omitempty"` // video
	Quote      string  `json:"quote,omitempty"`   // the text at that spot
	Version    int     `json:"version,omitempty"` // to agents: the artifact's version all of this is of
}

// ResponsesOutput is everything new since the last acknowledged check.
type ResponsesOutput struct {
	// NextStep is one sentence saying what to do next.
	NextStep string     `json:"next_step"`
	Items    []Response `json:"items"`
	// Updates are new versions of artifacts the session opened and can
	// still read.
	Updates []ArtifactUpdate `json:"updates,omitempty"`
	// Cursor acknowledges these items when passed to responses-ack.
	Cursor int64 `json:"cursor"`
}

// ArtifactVersion names one version of an artifact.
type ArtifactVersion struct {
	ArtifactID string `json:"artifact"`
	Version    int    `json:"version"`
}

// ArtifactUpdate is a new version of an artifact the session read before.
type ArtifactUpdate struct {
	ArtifactVersion
	Title string `json:"title"`
	// Text tells the agent, e.g. "Checkout copy rules: version 4".
	Text string `json:"text"`
}

// AckInput acknowledges replies once the agent has them (files saved):
// everything up to Cursor from `responses`, and/or specific replies, such as
// the answer `wait` returned; and the updates it was told about, which
// `responses` then stops repeating.
type AckInput struct {
	Cursor   int64             `json:"cursor"`
	ReplyIDs []string          `json:"reply_ids,omitempty"`
	Versions []ArtifactVersion `json:"versions,omitempty"`
}

// AgentReplyInput is an agent's answer to one of the owner's comments.
type AgentReplyInput struct {
	Text string `json:"text" jsonschema:"your answer to the owner's comment, e.g. fixed in round 2"`
}

// DoneInput marks a thread finished, with an optional summary.
type DoneInput struct {
	Summary string `json:"summary,omitempty" jsonschema:"one sentence on what was finished"`
}

// ThreadSummary is one row of a thread list.
type ThreadSummary struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Status    string `json:"status"`
	Machine   string `json:"machine"`
	Agent     string `json:"agent"`
	Posts     int    `json:"posts"`
	Open      int    `json:"open_questions"`
	Unread    bool   `json:"unread,omitempty"`
	UpdatedAt int64  `json:"updated_at"`
	// Kind is post, upload or canvas. For an upload or a canvas, Posts is
	// the number of published versions.
	Kind string `json:"kind"`
	// Unpublished: the owner took the artifact back; agents see nothing of
	// it until it is published again.
	Unpublished bool `json:"unpublished,omitempty"`
	// Summary is the agent's sentence on what it finished (cadenza done).
	Summary string `json:"summary,omitempty"`
}

// ThreadListQuery controls the owner inbox. Agents always receive their usual list.
type ThreadListQuery struct {
	Archived int  `json:"archived,omitempty"` // "1" includes archived artifacts
	IDs      bool `json:"ids,omitempty"`      // only the ids, for app sync
}

// ThreadList is a page of threads.
type ThreadList struct {
	Threads []ThreadSummary `json:"threads"`
	// IDs replaces the summaries when the owner's app asks for ids only.
	IDs []string `json:"ids,omitempty"`
	// Next is set when an agent has more than the list holds: that this is only
	// the first part, and how to reach the rest.
	Next string `json:"next,omitempty"`
}

// Thread statuses.
const (
	ThreadActive           = "active"
	ThreadChangesRequested = "changes_requested"
	ThreadReady            = "ready"
	ThreadApproved         = "approved"
	ThreadArchived         = "archived"
)

// TemplateList and TemplateInfo describe templates to agents.
type TemplateList struct {
	Templates []TemplateSummary `json:"templates"`
}

// TemplateSummary is one template in the catalog listing.
type TemplateSummary struct {
	Kind  string `json:"kind,omitempty"`
	Group string `json:"group,omitempty"`

	Name    string `json:"name"`
	Title   string `json:"title,omitempty"` // what people call it
	Version int    `json:"version"`
	UseFor  string `json:"use_for"`
	Source  string `json:"source"` // builtin, agent, owner
}

// TemplateInfo is the full definition plus guide and example.
type TemplateInfo struct {
	Kind  string `json:"kind,omitempty"`
	Group string `json:"group,omitempty"`

	Name string `json:"name"`
	// Title is what people call it. A definition may set "title"; one that
	// doesn't keeps the title in use, and an empty one takes it away.
	Title      string          `json:"title,omitempty"`
	Version    int             `json:"version"`
	Source     string          `json:"source"`
	Definition json.RawMessage `json:"definition"`
	Guide      string          `json:"guide"`
	Example    json.RawMessage `json:"example"`

	Blocks []TemplateBlock `json:"blocks,omitempty"`
	// Waiting is the version that waits for the owner's choice.
	Waiting int `json:"waiting,omitempty"`
}

// TemplateBlock gives the fields of a block of which the template keeps
// another version than the one in use.
type TemplateBlock struct {
	Name       string          `json:"name"`
	Version    int             `json:"version"`
	Definition json.RawMessage `json:"definition"`
}

// MakeTemplateInput creates a custom template, usable at once.
type MakeTemplateInput struct {
	Definition json.RawMessage `json:"definition" jsonschema:"template definition: name, use_for, guide, slots built from blocks"`
}

// MakeTemplateOutput is the template an agent just added.
type MakeTemplateOutput struct {
	Kind  string `json:"kind,omitempty"`
	Waits bool   `json:"waits"`

	Name    string `json:"name"`
	Version int    `json:"version"`
	Created bool   `json:"created"` // false when this added a version to an existing name
}

// MentionResult reports only names the caller wrote. needs_owner does not
// confirm an account or promise that a question reached the owner.
type MentionResult struct {
	Handle string `json:"handle"`
	State  string `json:"state"` // invited, already_in, needs_owner or pending
}

// ArtifactPeople never includes pending invitations or contact details.
type ArtifactPeople struct {
	People []ArtifactPerson `json:"people"`
}

// ArtifactPerson identifies a participant by handle and role only.
type ArtifactPerson struct {
	Handle string `json:"handle"`
	Role   string `json:"role"`
}
