package sharing

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Reports about an artifact itself by the people it is shared with, and what an
// admin's answer does to it: taken down, it opens for its owner only.

// originalRef is what a report about an artifact names: the artifact, the
// version and who reported it, so the reports of two people stay apart. No copy
// has a slash in its id.
func originalRef(artifactID string, version int, by kernel.OwnerID) string {
	return fmt.Sprintf("%s/%d/%s", artifactID, version, by)
}

// reportedOriginal is the artifact a report names, false when it is about a copy.
func reportedOriginal(ref string) (artifactID string, ok bool) {
	artifactID, _, ok = strings.Cut(ref, "/")
	return artifactID, ok
}

// ReportOriginal tells the admins about somebody else's artifact, with the
// caller's reason and the version they had open; 0 is the latest. The caller
// stays in, and nobody is blocked.
func (s *Service) ReportOriginal(ctx context.Context, x library.Reach, why string, seen int) error {
	if x.Agent() {
		return missingShare()
	}
	if x.Owned() {
		return kernel.Invalid("this artifact is yours").WithFix("delete it instead")
	}
	if err := checkReason(why); err != nil {
		return err
	}
	if seen <= 0 {
		// By its number: asking for the latest keeps what the owner is writing.
		latest, err := s.d.Artifacts.LatestVersion(ctx, x.Owner(), x.ArtifactID())
		if err != nil {
			return err
		}
		seen = latest
	}
	snap, err := s.d.Artifacts.Snapshot(ctx, x.Owner(), x.ArtifactID(), seen)
	if err != nil {
		return err
	}
	why = strings.TrimSpace(why)
	reason := "Reported by a person it is shared with"
	if why != "" {
		reason += ": " + why
	}
	return s.fileReport(ctx, account.NewReport{Kind: account.ReportCopy, AccountID: x.Owner(), TargetRef: originalRef(x.ArtifactID(), snap.Version, x.Caller()),
		Title: "An artifact shared with people", Reason: reason, NoWords: why == "", By: x.Caller(), Snapshot: snapshotOf(contentOf(snap)),
		ShownAt: time.UnixMilli(snap.Post.CreatedAt).UTC()})
}

// originalNow is what became of a reported artifact. A version never changes,
// so what was reported is there as it was, or the artifact is closed or gone.
func (t *Takedowns) originalNow(ctx context.Context, r account.Report, id string) (string, time.Time, error) {
	down, err := t.store.ArtifactDown(ctx, r.AccountID, id)
	if err != nil {
		return "", time.Time{}, err
	}
	if down {
		return "", time.Time{}, kernel.NotFound("artifact %s was taken down", id)
	}
	return r.Snapshot, r.ShownAt, nil
}

// takeDownOriginal closes a reported artifact to everybody but its owner, with
// its line; once. It takes the locks of whatever lets somebody in, so nobody
// comes in beside it. What an address on this server opens of it, a public page
// or a copy by link, is removed too. A copy sent to a person stays with them.
func takeDownOriginal(ctx context.Context, r account.Repo, owner kernel.OwnerID, id string, now time.Time, batch *eventlog.Batch) error {
	if err := r.LockOwner(ctx, owner); err != nil {
		return err
	}
	if err := r.HoldArtifact(ctx, owner, id); err != nil && !kernel.Is(err, kernel.KindNotFound) {
		return err // a deleted one is closed too
	}
	first, err := r.TakeDownArtifact(ctx, owner, id, now)
	if err != nil || !first {
		return err
	}
	members := library.MemberAccess{Owner: owner, ArtifactID: id}
	if err := members.EndRequests(ctx, r, batch, now); err != nil {
		return err
	}
	if err := closePages(ctx, r, owner, id, now); err != nil {
		return err
	}
	return library.WriteTrace(ctx, r, library.TraceLine{Owner: owner, ArtifactID: id, By: librarydomain.ByServer(), Action: librarydomain.TraceTakenDown, At: now})
}

// closePages removes the artifact's public pages and copies by link on this
// server, each with its line.
func closePages(ctx context.Context, r account.Repo, owner kernel.OwnerID, id string, now time.Time) error {
	sent, err := r.ListActiveSent(ctx, owner, id)
	if err != nil {
		return err
	}
	closed, err := r.CloseHeldPages(ctx, owner, id, now)
	if err != nil {
		return err
	}
	for i := range sent {
		if !slices.Contains(closed, sent[i].RemoteID) {
			continue
		}
		if err := r.RemoveSent(ctx, owner, sent[i].ID, now); err != nil {
			return err
		}
		if err := traceDown(ctx, r, sent[i:i+1], sent[i].RemoteID, librarydomain.TraceTakenDown, now); err != nil {
			return err
		}
	}
	return nil
}

// takeDownCopy removes a reported copy, with its line when the artifact it was
// made of is here.
func takeDownCopy(ctx context.Context, r account.Repo, owner kernel.OwnerID, id string, now time.Time) error {
	sent, err := r.ListActiveSent(ctx, owner, "")
	if err != nil {
		return err
	}
	if err := r.RemoveCopy(ctx, id, now); err != nil {
		return err
	}
	return traceDown(ctx, r, sent, id, librarydomain.TraceTakenDown, now)
}

// traceDown writes what an admin did to the copy id into the trace of its
// original: sent are its owner's.
func traceDown(ctx context.Context, r library.Traces, sent []sharingdomain.Sent, id, action string, now time.Time) error {
	for i := range sent {
		if c := &sent[i]; c.CopyID == id || c.RemoteID == id {
			return library.WriteTrace(ctx, r, library.TraceLine{Owner: c.Owner, ArtifactID: c.ArtifactID, By: librarydomain.ByServer(), Action: action,
				SubjectKind: librarydomain.SubjectCopy, SubjectID: c.ID, Version: c.Version, At: now})
		}
	}
	return nil
}

// TraceTakedown writes that an admin took down what is at path (a page, a copy,
// one of its files or a link), or opened it again, into the trace of the
// artifact it was made of. Of another server's artifact there is none here.
func (s *Service) TraceTakedown(ctx context.Context, path string, down bool) error {
	action, now := librarydomain.TraceTakedownEnded, s.d.Clock.Now()
	if down {
		action = librarydomain.TraceTakenDown
	}
	l, err := s.linkAt(ctx, path)
	if err != nil {
		return err
	}
	if l != nil {
		return s.tx(ctx, func(r Repo, _ *recorder) error {
			line := library.TraceLine{Owner: l.Owner, ArtifactID: l.ArtifactID, By: librarydomain.ByServer(), Action: action, LinkID: l.ID, At: now}
			return library.WriteTrace(ctx, r, line.About(librarydomain.SubjectLink, l.ID))
		})
	}
	c, err := s.copyAt(ctx, path)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(r Repo, _ *recorder) error {
		sent, err := r.ListActiveSent(ctx, c.Owner, "")
		if err != nil {
			return err
		}
		return traceDown(ctx, r, sent, c.ID, action, now)
	})
}

// TellRemoved has the apps read again what an admin removed after a report:
// those of the readers of a copy, or of an artifact's people and its owner. It
// never notifies.
func (s *Service) TellRemoved(ctx context.Context, owner kernel.OwnerID, ref string) error {
	id, original := reportedOriginal(ref)
	if !original {
		return s.TellReadersOfCopy(ctx, ref)
	}
	sent, err := s.d.Store.ListSent(ctx, owner, id)
	if err != nil {
		return err
	}
	for i := range sent {
		if sent[i].Audience == sharingdomain.AudienceLink && sent[i].Removed() {
			err = errors.Join(err, s.TellReadersOfCopy(ctx, sent[i].RemoteID))
		}
	}
	now := s.d.Clock.Now()
	return errors.Join(err, s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := tellMembers(ctx, r, rec, owner, id, now); err != nil {
			return err
		}
		return rec.add(ctx, owner, sharingdomain.EventSharingChanged, id, id, now)
	}))
}

// tellMembers is tellMember for everybody who is in, or invited to, one of the
// owner's artifacts, or with "" to any of them.
func tellMembers(ctx context.Context, r Repo, rec *recorder, owner kernel.OwnerID, artifactID string, now time.Time) error {
	people, err := r.ListSharedByOwner(ctx, owner)
	if err != nil {
		return err
	}
	for _, p := range people {
		if artifactID != "" && p.ArtifactID != artifactID {
			continue
		}
		if err := tellMember(ctx, rec, p, now); err != nil {
			return err
		}
	}
	return nil
}

// notDown refuses to let anybody new into an artifact an admin took down, or to
// send its content out. With the artifact's row held the answer stays true
// until the transaction ends (takeDownOriginal).
func notDown(ctx context.Context, r Repo, owner kernel.OwnerID, artifactID string) error {
	down, err := r.ArtifactDown(ctx, owner, artifactID)
	if err == nil && down {
		err = kernel.Conflict("an admin closed this artifact to other people after a report").WithFix("ask an admin of this server")
	}
	return err
}
