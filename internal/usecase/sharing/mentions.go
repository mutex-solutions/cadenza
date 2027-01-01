package sharing

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

const (
	mentionAsked   = "asked"
	mentionShared  = "shared"
	mentionRefused = "refused"
	maxAsks        = 3
	agentInvites   = 5
	mentionLife    = 7 * 24 * time.Hour
)

type mentionCounts struct {
	asked, invited int
	previous       bool
}

func (w *mentionWork) check(rows []Mention, now time.Time) (mentionCounts, bool) {
	var counts mentionCounts
	found := false
	for _, row := range rows {
		if row.Person == w.m.Person {
			found = true
			if !w.deciding {
				counts.previous = true
				return counts, row.Place != w.m.Place
			}
			if row.State != mentionAsked {
				return counts, false
			}
			w.m = row
		}
		if row.State == mentionAsked {
			counts.asked++
		}
		if row.By.Kind == librarydomain.ActorAgent && row.InvitedAt.After(now.Add(-24*time.Hour)) {
			counts.invited++
		}
	}
	return counts, found == w.deciding
}

func (s *Service) applyMention(ctx context.Context, r Repo, rec *recorder, w *mentionWork) error {
	m := &w.m
	if w.deciding && m.PromptSeq != 0 {
		return s.confirmOwnerPrompt(ctx, r, rec, w)
	}
	rows, err := r.ListMentions(ctx, m.Owner, m.ArtifactID)
	if err != nil {
		return err
	}
	now := s.d.Clock.Now()
	counts, ok := w.check(rows, now)
	if !ok {
		if w.deciding {
			return missingShare()
		}
		return nil
	}
	if w.deciding && !w.allow {
		return w.record(ctx, r, rec, mentionRefused, now)
	}
	allowed, err := s.mentionAllowed(ctx, r, w)
	if err != nil {
		return err
	}
	if !allowed {
		if w.deciding {
			return w.record(ctx, r, rec, mentionRefused, now)
		}
		return nil
	}
	had, err := w.stands(ctx, s, r, now)
	if err != nil {
		return err
	}
	if had.State == librarydomain.ShareIn {
		return w.notifyMember(ctx, r, rec, counts.previous, now)
	}
	return s.mentionOutsider(ctx, r, rec, w, mentionPast{rows: rows, counts: counts, share: had.State}, now)
}

// mentionPast is what a mention finds: the artifact's earlier mentions and
// where the person's share stands.
type mentionPast struct {
	rows   []Mention
	counts mentionCounts
	share  string
}

// mentionOutsider handles a mention of somebody who may be named but isn't in.
func (s *Service) mentionOutsider(ctx context.Context, r Repo, rec *recorder, w *mentionWork, past mentionPast, now time.Time) error {
	previous := past.counts.previous
	// A new word by the owner can ask again, but never silently reverse
	// a decision or turn an editor's request into a grant.
	if w.m.byOwner() && (past.share == librarydomain.ShareRemoved || previous && past.share == "") {
		return w.askOwner(ctx, r, rec, past.rows, now)
	}
	if previous {
		return nil
	}
	// No mention revives an invitation, changes a role or undoes a removal.
	if past.share != "" {
		return w.record(ctx, r, rec, mentionRefused, now)
	}
	return s.newMention(ctx, r, rec, w, past.counts, now)
}

// stands is where the person stands as the owner knows it by @name. w.previous
// has the whole of it: an invitation still respects an earlier decline.
func (w *mentionWork) stands(ctx context.Context, s *Service, r Repo, now time.Time) (had SharePerson, err error) {
	if w.previous, err = s.personOn(ctx, r, w.m.ArtifactID, w.m.Person, now); err != nil {
		return had, err
	}
	return byName(ctx, r, w.m.ArtifactID, w.m.Person)
}

// A fresh message to a member never replaces the first decision.
func (w *mentionWork) notifyMember(ctx context.Context, r Repo, rec *recorder, previous bool, now time.Time) error {
	m := w.m
	if w.blocked {
		return nil
	}
	if err := rec.add(ctx, m.Person, sharingdomain.EventSharedChanged, m.ArtifactID, library.MentionRef, now); err != nil {
		return err
	}
	if !previous {
		return w.record(ctx, r, rec, "in", now)
	}
	if m.By.Kind == librarydomain.ActorAgent {
		return r.MarkMentionMember(ctx, w.job.Seq)
	}
	return nil
}

func (s *Service) newMention(ctx context.Context, r Repo, rec *recorder, w *mentionWork, counts mentionCounts, now time.Time) error {
	m := w.m
	role, err := w.role(ctx, r)
	if err != nil {
		return err
	}
	switch role {
	case mentionAsked:
		if counts.asked >= maxAsks {
			available, err := s.makeQuestionRoom(ctx, r, m)
			if err != nil {
				return err
			}
			if !available {
				return w.dropped(ctx, r, now)
			}
		}
		return w.record(ctx, r, rec, mentionAsked, now)
	case librarydomain.RoleView, librarydomain.RoleEdit:
		if m.By.Kind == librarydomain.ActorAgent && counts.invited >= agentInvites {
			if w.deciding {
				return kernel.Conflict("this agent has reached the daily invitation limit for this artifact")
			}
			return w.dropped(ctx, r, now)
		}
		return s.inviteMention(ctx, r, rec, w, role, now)
	default:
		return nil
	}
}

// mentionAllowed is whether nothing the owner may know of stands against the
// mention. That the person blocked them is in w.blocked: the owner is asked as
// about anybody, and an invitation is stored as Give stores one, declined
// without a word to either.
func (s *Service) mentionAllowed(ctx context.Context, r Repo, w *mentionWork) (bool, error) {
	m := w.m
	if !s.publicMode() || s.suspended(m.Owner) || s.suspended(m.Person) {
		return false, nil
	}
	if down, err := r.ArtifactDown(ctx, m.Owner, m.ArtifactID); err != nil || down {
		return false, err
	}
	if blocked, err := r.IsBlocked(ctx, m.Owner, m.Person); err != nil || blocked {
		return false, err
	}
	var err error
	if w.blocked, err = r.IsBlocked(ctx, m.Person, m.Owner); err != nil {
		return false, err
	}
	p, err := r.GetProfile(ctx, m.Person)
	w.to.person = p
	return p.Handle != "" && p.Handle == m.Handle, err
}

func (w *mentionWork) role(ctx context.Context, r Repo) (string, error) {
	m := w.m
	if w.deciding {
		return librarydomain.RoleView, nil
	}
	switch m.By.Kind {
	case librarydomain.ActorPerson:
		if m.By.ID == string(m.Owner) {
			return librarydomain.RoleView, nil
		}
		return mentionAsked, nil
	case librarydomain.ActorAgent:
		if m.By.ForPerson != m.Owner {
			return "", nil
		}
		standing, err := r.MentionStanding(ctx, m.Owner, m.Person, w.job.NameSeq)
		if standing.Settled {
			return "", err
		}
		if err != nil || !standing.Known {
			return mentionAsked, err
		}
		return w.agentRole(ctx, r)
	default:
		return "", nil
	}
}

// A setting can narrow a pending invitation, never widen it.
func (w *mentionWork) agentRole(ctx context.Context, r Repo) (string, error) {
	now, err := r.MentionLevel(ctx, w.m.Owner)
	if err != nil || now == "off" || w.job.Level == "off" {
		return mentionAsked, err
	}
	if now == librarydomain.RoleEdit && w.job.Level == librarydomain.RoleEdit {
		return librarydomain.RoleEdit, nil
	}
	return librarydomain.RoleView, nil
}

func (w *mentionWork) record(ctx context.Context, r Repo, rec *recorder, state string, now time.Time) error {
	m := w.m
	m.State = state
	if state != mentionAsked {
		m.Excerpt = ""
	}
	if err := r.StoreMention(ctx, m); err != nil {
		return err
	}
	if state == mentionAsked {
		return rec.add(ctx, m.Owner, sharingdomain.EventSharingChanged, m.ArtifactID, mentionAskRef+string(m.Person), now)
	}
	if w.deciding {
		return rec.add(ctx, m.Owner, sharingdomain.EventSharingChanged, m.ArtifactID, m.ArtifactID, now)
	}
	return nil
}

func (w *mentionWork) dropped(ctx context.Context, r Repo, now time.Time) error {
	m := w.m
	// No target or word in the trace. One line per omitted invitation.
	return library.WriteTrace(ctx, r, library.TraceLine{Owner: m.Owner, ArtifactID: m.ArtifactID, By: m.By, Action: librarydomain.TraceMentionDropped, At: now})
}

func (s *Service) inviteMention(ctx context.Context, r Repo, rec *recorder, w *mentionWork, role string, now time.Time) error {
	m := w.m
	from, err := r.GetProfile(ctx, m.Owner)
	if err != nil {
		return err
	}
	if from.Handle == "" {
		if w.deciding {
			return kernel.Conflict("choose your @name before sharing")
		}
		return nil
	}
	g := giving{owner: m.Owner, artifactID: m.ArtifactID, to: w.to, role: role, now: now, ends: now.Add(sharingdomain.InviteTTL)}
	if err := s.room(ctx, r, g); err != nil {
		if !w.deciding && (kernel.Is(err, kernel.KindInvalid) || kernel.Is(err, kernel.KindForbidden)) {
			return w.dropped(ctx, r, now)
		}
		return err
	}
	line := g.line(librarydomain.TraceMentionShared).About(librarydomain.SubjectPerson, string(m.Person))
	line.By = m.By
	if err := s.gave(ctx, r, rec, g, line); err != nil {
		return err
	}
	row := w.asGiven(g)
	shown, err := s.ask(ctx, r, rec, &row, w.previous, g)
	if err != nil {
		return err
	}
	if shown && !w.previous.CreatedAt.After(now.Add(-mailAgain)) {
		w.sent.mail, err = s.givenMail(ctx, r, from, g, standsAs(&row, w.previous.asLink(), now))
		if err != nil {
			return err
		}
	}
	if m.PromptSeq != 0 {
		return nil
	}
	w.m.InvitedAt = now
	return w.shared(ctx, r, rec, now)
}

// shared records the invitation, and the person for later mentions when the
// owner was asked about that too.
func (w *mentionWork) shared(ctx context.Context, r Repo, rec *recorder, now time.Time) error {
	if err := w.record(ctx, r, rec, mentionShared, now); err != nil || !w.remember || !w.m.Remember {
		return err
	}
	return r.AllowMentions(ctx, w.m.Owner, w.m.Person)
}

// asGiven is the row of an invitation by @name. Of somebody with one by email
// too, one answer is for both, as in giveHandle.
func (w *mentionWork) asGiven(g giving) SharePerson {
	row := g.row(CameByHandle)
	if w.previous.open(g.now) {
		row.LinkID, row.SentToSealed = w.previous.LinkID, w.previous.SentToSealed
	}
	return row
}
