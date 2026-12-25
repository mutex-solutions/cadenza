package library

import (
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Thread is one task. Its status:
//
//	active ──(owner requests changes)──► changes_requested ──(agent posts)──► active
//	active ──(agent: done)──► ready ──(owner approves)──► approved
//	any ──(owner or agent archives)──► archived ──(owner brings back)──► active, or as it was
type Thread struct {
	ID        string
	Owner     kernel.OwnerID
	SessionID string // the agent session that receives replies
	MachineID string
	// ClientID and ClientName are the phone or browser the owner added it
	// from and the name it had then; "" for an agent's work and when it
	// isn't known.
	ClientID   string
	ClientName string
	Author     string // spec.AuthorAgent, or spec.AuthorOwner for the owner's uploads and canvases
	Kind       string // spec.KindPost for an agent's, spec.KindUpload or spec.KindCanvas for the owner's
	// Unpublished: the owner took it back; agents see nothing of it.
	Unpublished bool
	Title       string
	Status      string
	NextSeq     int
	// OpenQuestions is the count kept by the storage triggers, for quick checks.
	OpenQuestions int
	CreatedAt     time.Time
	UpdatedAt     time.Time
	// ReadAt is when the owner last looked; a thread updated after it is unread.
	ReadAt time.Time
	// Summary is the agent's sentence on what it finished (cadenza done).
	Summary string
}

// NewThread starts a thread for an agent session.
func NewThread(a Actor, title string, now time.Time) *Thread {
	return &Thread{
		ID: kernel.NewID("t"), Owner: a.Owner, SessionID: a.SessionID, MachineID: a.MachineID, Author: permissiondomain.AuthorAgent,
		Kind: librarydomain.KindPost, Title: title, Status: librarydomain.ThreadActive, NextSeq: 1, CreatedAt: now, UpdatedAt: now,
	}
}

// Open reports whether agents may still post to the thread.
func (t *Thread) Open() bool { return t.Status != librarydomain.ThreadArchived }

// AdoptAfterIdle is how long a session must be unused before another session
// of the same agent on the same machine may continue its threads: the agent
// after /clear, not a neighbour taking over live work.
const AdoptAfterIdle = 10 * time.Minute

// Holder is what continuing a thread needs to know about the session that
// holds it (the access context's agent session).
type Holder struct {
	Found    bool
	Agent    string
	Revoked  bool
	LastUsed time.Time
}

// ContinuableBy reports whether a may write to the thread (post, ask, done,
// answer a comment, wait). Reading never implies writing: levels and grants
// give reading only. The session that holds the thread may; so may another
// session of the same agent on the same machine once the holder is revoked
// or unused for AdoptAfterIdle (the /clear case), which then adopts it.
func (t *Thread) ContinuableBy(a Actor, h Holder, now time.Time) bool {
	if t.Owner != a.Owner || t.Author != permissiondomain.AuthorAgent {
		return false
	}
	if t.SessionID == a.SessionID {
		return true
	}
	if t.MachineID != a.MachineID || !h.Found || h.Agent != a.Agent {
		return false
	}
	return h.Revoked || now.Sub(h.LastUsed) >= AdoptAfterIdle
}

// AddPost reserves the next post number. A new post answers a change request
// and reopens a ready or approved thread.
func (t *Thread) AddPost(now time.Time) (int, error) {
	if !t.Open() {
		return 0, kernel.Conflict("artifact %s is archived", t.ID).WithFix("post without --artifact, which starts a new artifact")
	}
	seq := t.NextSeq
	t.NextSeq++
	t.Status = librarydomain.ThreadActive
	t.Summary = ""
	t.UpdatedAt = now
	return seq, nil
}

// MarkRead records that the owner has seen the thread as it is now.
func (t *Thread) MarkRead(now time.Time) { t.ReadAt = now }

// Unread reports whether the thread changed since the owner last looked.
func (t *Thread) Unread() bool { return t.UpdatedAt.After(t.ReadAt) }

// Touch marks the thread changed, e.g. when a question is asked.
func (t *Thread) Touch(now time.Time) {
	t.Summary = ""
	t.UpdatedAt = now
}

// Adopt moves the thread to another agent session on the same machine, e.g.
// after /clear or in tomorrow's session. Returns true if it changed hands.
func (t *Thread) Adopt(a Actor) bool {
	if t.SessionID == a.SessionID {
		return false
	}
	t.SessionID = a.SessionID
	return true
}

// MarkReady is the agent saying the work is finished.
func (t *Thread) MarkReady(now time.Time) error {
	if !t.Open() {
		return kernel.Conflict("artifact %s is archived", t.ID)
	}
	t.Status = librarydomain.ThreadReady
	t.UpdatedAt = now
	return nil
}

// UndoVerdict is the owner taking back the OK or change request on a review
// before the agent saw it: the thread is active again, as the review post
// left it.
func (t *Thread) UndoVerdict(now time.Time) {
	t.Status = librarydomain.ThreadActive
	t.Summary = ""
	t.UpdatedAt = now
}

// verdictStatus is the thread status a verdict gives.
func verdictStatus(verdict string) string {
	if verdict == librarydomain.VerdictApprove {
		return librarydomain.ThreadApproved
	}
	return librarydomain.ThreadChangesRequested
}

// ApplyVerdict applies the owner's approve or request-changes.
func (t *Thread) ApplyVerdict(verdict string, now time.Time) error {
	if !t.Open() {
		return kernel.Conflict("this artifact is archived").WithFix("restore it first")
	}
	switch verdict {
	case librarydomain.VerdictApprove:
		t.Status = librarydomain.ThreadApproved
	case librarydomain.VerdictRequestChanges:
		t.Status = librarydomain.ThreadChangesRequested
		t.Summary = ""
	default:
		return kernel.Invalid("unknown verdict %q", verdict).WithFix("use %q or %q", librarydomain.VerdictApprove, librarydomain.VerdictRequestChanges)
	}
	t.UpdatedAt = now
	t.ReadAt = now
	return nil
}

// SetStatus is the owner approving, archiving or reopening a thread.
func (t *Thread) SetStatus(status string, now time.Time) error {
	switch status {
	case librarydomain.ThreadApproved, librarydomain.ThreadArchived, librarydomain.ThreadActive:
	default:
		return kernel.Invalid("cannot set status %q", status).
			WithFix("use %q, %q or %q", librarydomain.ThreadApproved, librarydomain.ThreadArchived, librarydomain.ThreadActive)
	}
	t.Status = status
	if status == librarydomain.ThreadActive {
		t.Summary = ""
	}
	t.UpdatedAt = now
	t.ReadAt = now // the owner's own change is not news to them
	return nil
}
