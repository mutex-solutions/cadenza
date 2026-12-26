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

// changedOf is what the trace calls a new name, end, switch or address of sent.
func changedOf(sent *sharingdomain.Sent) string {
	if sent.Audience == sharingdomain.AudiencePublic {
		return librarydomain.TracePageChanged
	}
	return librarydomain.TraceCopyChanged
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

// tracePageGone writes that viewer removed the page c by its own button, when
// the artifact it shows is on this server. An admin who did it is not named to
// the owner: the trace says the server.
func (s *Service) tracePageGone(ctx context.Context, r Repo, c *Copy, viewer kernel.OwnerID, at time.Time) error {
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
			return traceSent(ctx, r, &sent[i], sentAct{removedOf(&sent[i]), by}, at)
		}
	}
	return nil
}
