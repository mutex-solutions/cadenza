package sharing

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// sentAct is what was done with a public page or a sent copy, and by whom.
type sentAct struct {
	action string
	by     library.TraceActor
}

// madeOf is the making of sent, by the owner or by an agent: a copy keeps the
// agent's name (SentBy) and not its session.
func madeOf(sent *sharingdomain.Sent) sentAct {
	by := library.ByPerson(sent.Owner)
	if sent.SentBy != "" {
		by = librarydomain.ByAgent("", sent.Owner)
	}
	if sent.Audience == sharingdomain.AudiencePublic {
		return sentAct{librarydomain.TracePageMade, by}
	}
	return sentAct{librarydomain.TraceCopySent, by}
}

// changedOf is what the trace calls what became of was, "" for nothing.
func changedOf(was, sent *sharingdomain.Sent) string {
	action := librarydomain.TraceCopyChanged
	if sent.Audience == sharingdomain.AudiencePublic {
		action = librarydomain.TracePageChanged
	}
	return changedHow(action, was.Page, sent.Page, was.Name != sent.Name, was.Link != sent.Link)
}

// changedHow is action with how a page or link changed, or "" when it is as it
// was. One call writes one line: the switch goes first, since a trace is asked
// when something was closed, and other changes together have no word.
func changedHow(action string, was, now sharingdomain.Page, renamed, reset bool) string {
	var hows []string
	if renamed {
		hows = append(hows, librarydomain.HowRenamed)
	}
	if reset {
		hows = append(hows, librarydomain.HowReset)
	}
	if !was.EndsAt.Equal(now.EndsAt) {
		hows = append(hows, librarydomain.HowEnds)
	}
	switch {
	case was.OffAt.IsZero() && !now.OffAt.IsZero():
		return librarydomain.Traced(action, librarydomain.HowOff)
	case !was.OffAt.IsZero() && now.OffAt.IsZero():
		return librarydomain.Traced(action, librarydomain.HowOn)
	case len(hows) == 0:
		return ""
	case len(hows) == 1:
		return librarydomain.Traced(action, hows[0])
	}
	return action
}

// removedOf is what the trace calls the removal of sent.
func removedOf(sent *sharingdomain.Sent) string {
	if sent.Audience == sharingdomain.AudiencePublic {
		return librarydomain.TracePageRemoved
	}
	return librarydomain.TraceCopyRemoved
}

// updatedOf is what the trace calls sent showing another version.
func updatedOf(sent *sharingdomain.Sent) string {
	if sent.Audience == sharingdomain.AudiencePublic {
		return librarydomain.TracePageUpdated
	}
	return librarydomain.TraceCopyUpdated
}

// syncOf is what the trace calls the setting Keep up to date sent has now.
func syncOf(sent *sharingdomain.Sent) string {
	if sent.Sync == sharingdomain.SyncAuto {
		return librarydomain.TraceSyncOn
	}
	return librarydomain.TraceSyncOff
}

// traceSent writes a line about sent into its artifact's trace, in the
// transaction of what it records.
func traceSent(ctx context.Context, r Repo, sent *sharingdomain.Sent, act sentAct, at time.Time) error {
	return library.WriteTrace(ctx, r, library.TraceLine{Owner: sent.Owner, ArtifactID: sent.ArtifactID, By: act.by, Action: act.action,
		SubjectKind: librarydomain.SubjectCopy, SubjectID: sent.ID, Version: sent.Version, At: at})
}

// traceTold writes that the owner told somebody about a page. Its host told
// them already, so an artifact deleted meanwhile is no error. The line names a
// person only when the owner named them by handle on this server: whose an
// email address is, the owner must not learn here either.
func (s *Service) traceTold(ctx context.Context, sent *sharingdomain.Sent, told PageTold) error {
	l := library.TraceLine{Owner: sent.Owner, ArtifactID: sent.ArtifactID, By: library.ByPerson(sent.Owner), Action: librarydomain.TracePageTold, At: s.d.Clock.Now()}
	switch {
	case told.person != "":
		l.LinkID = sent.ID
		l = l.About(librarydomain.SubjectPerson, string(told.person))
	case sharingdomain.ByEmail(told.To):
		l.Action = librarydomain.Traced(l.Action, librarydomain.HowEmail)
		fallthrough
	default:
		l = l.About(librarydomain.SubjectCopy, sent.ID)
	}
	return s.tx(ctx, func(r Repo, _ *recorder) error {
		err := r.HoldArtifact(ctx, sent.Owner, sent.ArtifactID)
		if kernel.Is(err, kernel.KindNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		return library.WriteTrace(ctx, r, l)
	})
}

// removePageSent closes the local sent record when viewer removes a page
// on the page itself. The trace names the server instead of an admin.
func (s *Service) removePageSent(ctx context.Context, r Repo, rec *recorder, c *Copy, viewer kernel.OwnerID, at time.Time) error {
	artifact := s.artifactHere(c)
	if artifact == "" {
		return nil
	}
	by := librarydomain.ByServer()
	if viewer == c.Owner {
		by = library.ByPerson(viewer)
	}
	sent, err := r.ListActiveSent(ctx, c.Owner, artifact)
	if err != nil {
		return err
	}
	for i := range sent {
		if sent[i].RemoteID == c.ID {
			return removeSent(ctx, r, rec, &sent[i], by, at)
		}
	}
	return nil
}
