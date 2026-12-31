package library

import (
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/textform"
)

// Thread is one task. Its status:
//
//	active ──(owner requests changes)──► changes_requested ──(agent posts)──► active
//	active ──(agent: done)──► ready ──(owner approves)──► approved
//	any ──(owner or agent archives)──► archived ──(owner brings back)──► active, or as it was
type Thread struct {
	ID        string
	Owner     kernel.OwnerID
	SessionID string // the agent session that made it: only it edits without the owner's yes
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
		Kind: librarydomain.KindPost, Title: textform.Title(title), Status: librarydomain.ThreadActive, NextSeq: 1, CreatedAt: now, UpdatedAt: now,
	}
}

// Open reports whether agents may still post to the thread.
func (t *Thread) Open() bool { return t.Status != librarydomain.ThreadArchived }

// archivedThread refuses an agent's change to an archived artifact.
func archivedThread(id string) error {
	return kernel.Conflict("artifact %s is archived", id).WithFix("post without --artifact, which starts a new artifact")
}

// AddPost reserves the next post number. A new post answers a change request
// and reopens a ready or approved thread.
func (t *Thread) AddPost(now time.Time) (int, error) {
	if !t.Open() {
		return 0, archivedThread(t.ID)
	}
	seq := t.NextSeq
	t.NextSeq++
	t.Status = librarydomain.ThreadActive
	t.Summary = ""
	t.UpdatedAt = now
	return seq, nil
}

// MarkRead records that the owner has seen the thread as it is now.
func (t *Thread) MarkRead(now time.Time) { t.ReadAt = t.seenAt(now) }

// seenAt is the read mark of somebody who sees the thread at now: a change in
// the same millisecond as another mark is kept as a moment later (wrote).
func (t *Thread) seenAt(now time.Time) time.Time {
	if t.UpdatedAt.After(now) {
		return t.UpdatedAt
	}
	return now
}

// Unread reports whether the thread changed since the owner last looked.
func (t *Thread) Unread() bool { return t.UpdatedAt.After(t.ReadAt) }

// Touch marks the thread changed, e.g. when a question is asked.
func (t *Thread) Touch(now time.Time) {
	t.Summary = ""
	t.UpdatedAt = now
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
