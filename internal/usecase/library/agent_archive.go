package library

// Agents put work away. An agent archives what it made; other agents' work
// only when the owner allows it, and the owner's own never. The owner sees
// who did it and brings it back as it was.

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// UnsentFor is how long a device's word that it holds unsent text counts. The
// app says so again whenever the artifact is opened, so a browser that was
// thrown away doesn't hold an artifact for ever.
const UnsentFor = 30 * 24 * time.Hour

// maxSeen is how many archived artifacts one call marks seen.
const maxSeen = 200

// AgentArchive is one archiving of an artifact: who did it, and what bringing
// it back restores.
type AgentArchive struct {
	Agent string // "" when the owner did it
	At    time.Time
	// Was is the status the artifact had.
	Was string
	// WasUpdated and WasRead are when it had last changed and been read; zero
	// for an archiving from before they were kept.
	WasUpdated, WasRead time.Time
	// SeenAt is when the owner first saw it in Archived; zero before.
	SeenAt time.Time
}

// SeenArchive names one archiving the owner saw: the same artifact archived
// again later is another one.
type SeenArchive struct {
	ID         string
	ArchivedAt time.Time
}

// AgentArchives stores who archived what, and what stops an agent.
type AgentArchives interface {
	SaveAgentArchive(ctx context.Context, owner kernel.OwnerID, id string, a AgentArchive) error
	// GetAgentArchive is nil when nothing is known of the artifact's archiving.
	GetAgentArchive(ctx context.Context, owner kernel.OwnerID, id string) (*AgentArchive, error)
	EndAgentArchive(ctx context.Context, owner kernel.OwnerID, id string) error
	// SeeAgentArchive keeps the first time the owner saw this archiving;
	// one that has ended meanwhile changes nothing.
	SeeAgentArchive(ctx context.Context, owner kernel.OwnerID, seen SeenArchive, at time.Time) error
	// AgentsArchiveOthers is the owner's setting; false when never set.
	AgentsArchiveOthers(ctx context.Context, owner kernel.OwnerID) (bool, error)
	SetAgentsArchiveOthers(ctx context.Context, owner kernel.OwnerID, on bool, at time.Time) error
	// MarkUnsent records that a phone or browser holds unsent words for the
	// artifact, ClearUnsent that it doesn't any more.
	MarkUnsent(ctx context.Context, owner kernel.OwnerID, id, clientID string, at time.Time) error
	ClearUnsent(ctx context.Context, owner kernel.OwnerID, id, clientID string) error
	// UnsentSince reports whether any device marked the artifact after since.
	UnsentSince(ctx context.Context, owner kernel.OwnerID, id string, since time.Time) (bool, error)
	// ShareRequestWaits reports whether an agent's request to publish or send
	// the artifact waits for the owner, or was denied after deniedAfter.
	ShareRequestWaits(ctx context.Context, owner kernel.OwnerID, id string, deniedAfter time.Time) (bool, error)
}

// ArchiveByAgent puts the thread away for an agent. What the owner had seen
// doesn't become news, and what they hadn't stays unread.
func (t *Thread) ArchiveByAgent(now time.Time) {
	t.Status = librarydomain.ThreadArchived
	t.changeQuietly(now)
}

// BringBack undoes an archiving: the thread is as it was, at its old place in
// the library. What changed while it was archived stays changed.
func (t *Thread) BringBack(by AgentArchive, now time.Time) {
	was := t.before(&by)
	switch was.Was {
	case librarydomain.ThreadChangesRequested, librarydomain.ThreadReady, librarydomain.ThreadApproved:
		t.Status = was.Was
	default:
		t.Status = librarydomain.ThreadActive
	}
	if by.WasUpdated.IsZero() {
		t.changeQuietly(now)
		return
	}
	t.UpdatedAt, t.ReadAt = was.WasUpdated, was.WasRead
}

// before is what bringing t back restores: how it is now, or, archived
// already by by, how it was before that. by is nil when nothing is known of it.
func (t *Thread) before(by *AgentArchive) AgentArchive {
	was := AgentArchive{Was: t.Status, WasUpdated: t.UpdatedAt, WasRead: t.ReadAt}
	if !t.Archived() {
		return was
	}
	if by == nil {
		was.Was = librarydomain.ThreadActive
		return was
	}
	was.Was = by.Was
	if by.WasUpdated.IsZero() || t.UpdatedAt.After(by.At) {
		return was
	}
	was.WasUpdated = by.WasUpdated
	// Not after the archiving itself, which can mark it read too.
	if !t.ReadAt.After(by.At) {
		was.WasRead = by.WasRead
	}
	return was
}

// changeQuietly moves the thread in the library and leaves it read or unread.
func (t *Thread) changeQuietly(now time.Time) {
	read := !t.Unread()
	t.UpdatedAt = now
	if read {
		t.MarkRead(now)
	}
}

// Archive puts an artifact away for an agent. One that is archived already
// stays as it is.
func (s *Service) Archive(ctx context.Context, a Actor, id string) error {
	now := s.clock.Now()
	return s.checked(ctx, a, func(g *gate) error {
		return s.tx(ctx, func(r Repo, rec *recorder) error {
			if err := holdSession(ctx, r, a, false); err != nil {
				return err
			}
			t, err := getThreadForUpdate(ctx, r, a, id)
			if err != nil {
				return err
			}
			if err := mayArchive(ctx, r, g, a, t, id); err != nil || t.Archived() {
				return err
			}
			if err := nothingWaits(ctx, r, t, now); err != nil {
				return err
			}
			by := t.before(nil)
			by.Agent, by.At = a.Agent, now
			t.ArchiveByAgent(now)
			if err := r.UpdateThread(ctx, t); err != nil {
				return err
			}
			if err := r.SaveAgentArchive(ctx, a.Owner, t.ID, by); err != nil {
				return err
			}
			if _, err = rec.add(ctx, s.event(a, eventlogdomain.EventThreadStatus, t.ID, t.ID, now)); err != nil {
				return err
			}
			return rec.trace(ctx, t.did(byAgent(a), librarydomain.TraceArchived, now))
		})
	})
}

// mayArchive checks that a's own session made t, or that a can read another
// session's while the owner allows it. A session inherits nothing from an
// earlier one, also not after /clear.
func mayArchive(ctx context.Context, r Repo, g *gate, a Actor, t *Thread, id string) error {
	if t != nil && t.owns(a) {
		return nil
	}
	if err := g.need(t); err != nil {
		return err
	}
	d := decide(g.policy, t)
	if d == permissiondomain.Read {
		// Check the grant again while we hold the artifact lock.
		p, err := r.SessionPolicy(ctx, t.Owner, a.SessionID, t.ID, time.Time{})
		if err != nil {
			return err
		}
		d = decide(p, t)
	}
	if d == permissiondomain.Unseen {
		return permission.NotFound(id)
	}
	if t.Author != permissiondomain.AuthorAgent {
		return kernel.Forbidden("%s is your human's own; agents can't archive it", id).WithFix("ask them to archive it")
	}
	if d == permissiondomain.Ask {
		return permission.NotReadable(id)
	}
	on, err := r.AgentsArchiveOthers(ctx, a.Owner)
	if err != nil || on {
		return err
	}
	return kernel.Forbidden("another agent session made artifact %s, and your human doesn't let agents archive each other's work", id).
		WithFix("archive only what this session made")
}

// nothingWaits refuses while a question on t or a request to share it is
// open, whoever asked, while an answer waits for its agent, or while the owner
// has unsent words for t. An answer can wait on a device that is offline,
// which only the open question shows.
func nothingWaits(ctx context.Context, r Repo, t *Thread, now time.Time) error {
	if t.OpenQuestions > 0 {
		return kernel.Conflict("a question on artifact %s waits for your human's answer", t.ID).
			WithFix("archive it once the question is answered, or take the question back with `cadenza withdraw`")
	}
	// Until the owner can't undo a no any more, the agent is told it waits.
	asks, err := r.ShareRequestWaits(ctx, t.Owner, t.ID, now.Add(-sharingdomain.UndoWindow))
	if err != nil {
		return err
	}
	if asks {
		return kernel.Conflict("a request to share artifact %s waits for your human's answer", t.ID).
			WithFix("archive it once the request is answered")
	}
	unread, err := answerUnread(ctx, r, t, now)
	if err != nil {
		return err
	}
	if unread {
		return kernel.Conflict("your human's answer on artifact %s waits for the agent that asked", t.ID).
			WithFix("archive it once that agent has read the answer; if you asked, `cadenza inbox` shows it")
	}
	unsent, err := r.UnsentSince(ctx, t.Owner, t.ID, now.Add(-UnsentFor))
	if err != nil || !unsent {
		return err
	}
	return kernel.Conflict("your human is writing an answer on artifact %s and hasn't sent it", t.ID).
		WithFix("leave it; try again after `cadenza inbox` shows the answer")
}

// answerUnread reports whether an answer on t was not picked up yet by a
// session that still can: one that ended never will, so it holds nothing up.
func answerUnread(ctx context.Context, r Repo, t *Thread, now time.Time) (bool, error) {
	reps, err := r.ListReplies(ctx, t.Owner, t.ID)
	if err != nil {
		return false, err
	}
	asked := map[string]bool{}
	for i := range reps {
		rep := &reps[i]
		if rep.Kind != librarydomain.ReplyAnswer || rep.DeliveredAt != nil || asked[rep.SessionID] {
			continue
		}
		asked[rep.SessionID] = true
		if reads, err := writes(ctx, r, t, now, rep.SessionID); err != nil || reads {
			return reads, err
		}
	}
	return false, nil
}

// setStatusByOwner is the owner approving, archiving or reopening t. Reopening
// what is archived brings it back as it was.
func setStatusByOwner(ctx context.Context, r Repo, t *Thread, status string, now time.Time) error {
	by, err := endAgentArchive(ctx, r, t)
	if err != nil {
		return err
	}
	if by != nil && t.Archived() && status == librarydomain.ThreadActive {
		t.BringBack(*by, now)
		return nil
	}
	was := t.before(by)
	if err := t.SetStatus(status, now); err != nil || !t.Archived() {
		return err
	}
	was.At = now
	if err := r.SaveAgentArchive(ctx, t.Owner, t.ID, was); err != nil {
		return err
	}
	// Their own archiving they have seen: its days before deletion count from now.
	return r.SeeAgentArchive(ctx, t.Owner, SeenArchive{ID: t.ID, ArchivedAt: now}, now)
}

// endAgentArchive is the owner deciding about an archived artifact: it
// returns the archiving, nil when none is known, and forgets it.
func endAgentArchive(ctx context.Context, r Repo, t *Thread) (*AgentArchive, error) {
	by, err := r.GetAgentArchive(ctx, t.Owner, t.ID)
	if err != nil || by == nil {
		return nil, err
	}
	return by, r.EndAgentArchive(ctx, t.Owner, t.ID)
}

// SeeArchived records which archived artifacts the owner has seen in
// Archived; ones that no agent archived change nothing. It takes the rows'
// locks in one order, so that two devices can't wait for each other.
func (s *Service) SeeArchived(ctx context.Context, owner kernel.OwnerID, rows []SeenArchive) error {
	if len(rows) == 0 || len(rows) > maxSeen {
		return kernel.Invalid("send 1 to %d archived artifacts", maxSeen)
	}
	rows = slices.Clone(rows)
	slices.SortFunc(rows, func(a, b SeenArchive) int { return cmp.Or(cmp.Compare(a.ID, b.ID), a.ArchivedAt.Compare(b.ArchivedAt)) })
	rows = slices.Compact(rows)
	now := s.clock.Now()
	return s.store.InTx(ctx, func(r Repo) error {
		for _, row := range rows {
			if err := r.SeeAgentArchive(ctx, owner, row, now); err != nil {
				return err
			}
		}
		return nil
	})
}

// SetUnsent records whether the owner's phone or browser holds words for the
// artifact that weren't sent.
func (s *Service) SetUnsent(ctx context.Context, owner kernel.OwnerID, id, clientID string, on bool) error {
	return s.store.InTx(ctx, func(r Repo) error {
		if _, err := r.GetThread(ctx, owner, id); err != nil {
			return err
		}
		if on {
			return r.MarkUnsent(ctx, owner, id, clientID, s.clock.Now())
		}
		return r.ClearUnsent(ctx, owner, id, clientID)
	})
}

// SetAgentsArchiveOthers lets agents archive other agents' work, or stops it.
func (s *Service) SetAgentsArchiveOthers(ctx context.Context, owner kernel.OwnerID, on bool) (RetentionSetting, error) {
	if err := s.store.SetAgentsArchiveOthers(ctx, owner, on, s.clock.Now()); err != nil {
		return RetentionSetting{}, err
	}
	return s.Retention(ctx, owner)
}

// archivedBy is what the owner sees of an agent's archiving of t; nil when
// t isn't archived or the owner did it.
func (s *Service) archivedBy(ctx context.Context, t *Thread) (*ArchivedBy, error) {
	if !t.Archived() {
		return nil, nil
	}
	by, err := s.store.GetAgentArchive(ctx, t.Owner, t.ID)
	if err != nil || by == nil || by.Agent == "" {
		return nil, err
	}
	return &ArchivedBy{Agent: by.Agent, At: kernel.Millis(by.At)}, nil
}
