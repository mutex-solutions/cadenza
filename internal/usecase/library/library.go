package library

import (
	"encoding/json"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// Limits on what agents send.
const (
	MaxTitle      = 200
	MaxRetryID    = 128
	MaxQuestion   = 4000
	MaxChoices    = 10
	MaxChoice     = 200
	MaxReplyText  = 20000
	MaxReplyFiles = 20
)

// Actor is an agent session acting through its key.
type Actor struct {
	// Originals is set by clients that understand shared files and notices.
	Originals   bool
	Owner       kernel.OwnerID
	SessionID   string
	MachineID   string
	MachineName string
	Agent       string
}

// Post is something an agent showed. It never changes after it is made.
type Post struct {
	draftSeq    int64 // only while keeping a draft, for mentions; or noMentions
	lines       bool  // the text is a note's; set by renewNotes
	Lang        string
	ID          string
	Owner       kernel.OwnerID
	ThreadID    string
	Seq         int
	Title       string
	Summary     string
	SummaryHTML string
	SessionID   string
	RetryID     string
	CreatedAt   time.Time
	// Question: the post is only a question (questionPost); its thread counts them.
	Question bool
	// BaseSeq is the version the post was made from, 0 when it didn't say.
	BaseSeq int
	// ByGrant: made by a session the owner let edit, not by the one that
	// held the artifact. ByAgent and ByMachine are the names of who made it,
	// as they were then; empty for the owner's and for posts from before.
	ByGrant     bool
	ByAgent     string
	ByMachine   string
	Attachments []Attachment
	// RestoredFrom is the number of the version this one puts back, 0 when
	// it is a new one.
	RestoredFrom int
	// Author is the invited person who made it, "" for the owner or an agent.
	Author      kernel.OwnerID
	AuthorAgent string // label of the invited person’s agent; never its session key
	// Files are the hashes of every file the post refers to, previews
	// included; storage records them so the file check can find the thread.
	Files []string
}

// Attachment is a checked, filled template or a single file.
type Attachment struct {
	Index    int
	Template string
	Version  int
	Data     json.RawMessage // template data as sent (with file refs); of a drawing with a text beside it, the words inside
	View     json.RawMessage // template data with markdown rendered, for the apps
	File     *media.FileRef
}

// Reply is something the owner sent, delivered to the thread's agent session.
type Reply struct {
	mentions   []string // new words on this save, not account matches
	ID         string
	Owner      kernel.OwnerID
	ThreadID   string
	PostID     string
	QuestionID string
	SessionID  string // the session it is delivered to
	Kind       string
	Choice     string
	Text       string
	Verdict    string
	// Decision is the owner's word on a proposal: approve, change or reject.
	Decision string
	// Note is the owner's remark on that decision.
	Note string
	// Skipped: the owner left the question out; the agent stops waiting.
	Skipped bool
	// SendID names the send this reply was part of, when sent with others.
	SendID string
	Spot   *Spot
	Files  []media.FileRef
	Extra  json.RawMessage
	// Artifacts are the owner's artifacts attached to the reply; the
	// agents on the thread's machine were given access to each.
	Artifacts []string
	// Seq orders delivery; it is the number of the reply.added event.
	Seq          int64
	CreatedAt    time.Time
	DeliveredAt  *time.Time
	AgentReply   string
	AgentReplyAt *time.Time
	// Author is the invited person who wrote it, "" for the owner.
	Author kernel.OwnerID
	// AuthorAgent is the label of the agent that wrote it, the invited person's
	// or without Author the owner's; never its session key.
	AuthorAgent string
	inbox       *InboxQuestion
}

// ThreadRow is a thread with what lists show next to it.
type ThreadRow struct {
	Thread
	MachineName string
	Agent       string
	Posts       int
	// LatestVersion is the number `cadenza open` gives: the last post that is
	// not only a question, 0 without one. Only what agents read fills it
	// (AgentList, Continuable, ArtifactUpdates).
	LatestVersion int
}

// Summary converts a row to its wire form.
func (r ThreadRow) Summary() ThreadSummary {
	return ThreadSummary{
		ID: r.ID, Title: r.Title, Status: r.Status, Machine: r.MachineName, Agent: r.Agent,
		Posts: r.Posts, Open: r.OpenQuestions, UpdatedAt: kernel.Millis(r.UpdatedAt), Unread: r.Unread(),
		Kind: r.Kind, Unpublished: r.Unpublished, Summary: r.Thread.Summary,
	}
}
