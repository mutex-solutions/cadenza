package library

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// The words of the trace are the domain's: other contexts write lines too.
type (
	// TraceActor is who did it.
	TraceActor = librarydomain.TraceActor
	// TraceLine is one thing that was done.
	TraceLine = librarydomain.TraceLine
)

// ByPerson is an account as an actor.
func ByPerson(id kernel.OwnerID) TraceActor { return librarydomain.ByPerson(id) }

func byAgent(a Actor) TraceActor { return librarydomain.ByAgent(a.SessionID, a.Owner) }

// Traces stores the trace.
type Traces interface {
	AddTrace(ctx context.Context, l TraceLine) error
}

// WriteTrace adds a line, in the transaction of what it records: it fails with
// it and is gone with it.
func WriteTrace(ctx context.Context, r Traces, l TraceLine) error {
	if err := l.Check(); err != nil {
		return err
	}
	return r.AddTrace(ctx, l)
}

// addAccess records a change of what agents may do: its event, and its line in
// the trace.
func (rc *recorder) addAccess(ctx context.Context, e eventlogdomain.Event, by TraceActor) error {
	if _, err := rc.add(ctx, e); err != nil {
		return err
	}
	l, ok := librarydomain.AccessLine(e)
	if !ok {
		return kernel.Internal(nil, "%s is no change of access", e.Kind)
	}
	l.By = by
	return rc.trace(ctx, l)
}

// revoked records grants that were taken away.
func (rc *recorder) revoked(ctx context.Context, grants []permissiondomain.Grant, by TraceActor, now time.Time) error {
	for i := range grants {
		g := &grants[i]
		e := eventlogdomain.Event{Owner: g.Owner, Kind: eventlogdomain.EventAccessRevoked, ThreadID: g.ArtifactID, RefID: g.ID, At: now}
		if err := rc.addAccess(ctx, e, by); err != nil {
			return err
		}
	}
	return nil
}

func (rc *recorder) trace(ctx context.Context, l TraceLine) error { return WriteTrace(ctx, rc.repo, l) }

// did is a line about t.
func (t *Thread) did(by TraceActor, action string, at time.Time) TraceLine {
	return TraceLine{Owner: t.Owner, ArtifactID: t.ID, By: by, Action: action, At: at}
}

// tracePost records a version; a post that only asks is no version.
func tracePost(ctx context.Context, rec *recorder, t *Thread, by TraceActor, p *Post) error {
	if p.version() == 0 {
		return nil
	}
	l := t.did(by, p.action(), p.CreatedAt).About(librarydomain.SubjectPost, p.ID)
	l.Version = p.version()
	// An upload may be somebody else's words from a .cadenza file.
	if t.Kind != librarydomain.KindUpload {
		if err := postMentions(ctx, rec.repo, p, by); err != nil {
			return err
		}
	}
	return rec.trace(ctx, l)
}

// action is what adding the version was.
func (p *Post) action() string {
	if p.RestoredFrom > 0 {
		return librarydomain.TracePutBack
	}
	return librarydomain.TraceVersion
}

// actor identifies the writer, not the session receiving a comment.
func (x Reach) actor() TraceActor {
	if x.Agent() {
		return librarydomain.ByAgent(x.session, x.caller)
	}
	return ByPerson(x.caller)
}

// by is who wrote the reply.
func (rep *Reply) by() TraceActor {
	if rep.Author != "" {
		return ByPerson(rep.Author)
	}
	return ByPerson(rep.Owner)
}

// traceReply records what somebody answered or wrote.
func traceReply(ctx context.Context, r Repo, rec *recorder, w held, rep *Reply, questionNo int) error {
	l := w.t.did(w.by.actor(), replyAction(rep), rep.CreatedAt).About(librarydomain.SubjectReply, rep.ID)
	if rep.PostID != "" {
		v, ok := w.replyVersions[rep.PostID]
		if !ok {
			p, err := r.GetPost(ctx, rep.Owner, rep.PostID)
			if err != nil {
				return err
			}
			v = p.version()
			if w.replyVersions != nil {
				w.replyVersions[rep.PostID] = v
			}
		}
		l.Version = v
	}
	l.QuestionNo = questionNo
	return rec.trace(ctx, l)
}

func replyAction(rep *Reply) string {
	switch {
	case rep.Skipped:
		return librarydomain.TraceSkipped
	case rep.Verdict == librarydomain.VerdictApprove:
		return librarydomain.TraceApproved
	case rep.Verdict == librarydomain.VerdictRequestChanges:
		return librarydomain.TraceChanges
	case rep.Kind == librarydomain.ReplyAnswer:
		return librarydomain.TraceAnswered
	}
	return librarydomain.TraceCommented
}

// statusAction is what the owner did by setting a status.
func statusAction(status string) string {
	switch status {
	case librarydomain.ThreadApproved:
		return librarydomain.TraceApproved
	case librarydomain.ThreadArchived:
		return librarydomain.TraceArchived
	}
	return librarydomain.TraceReopened
}
