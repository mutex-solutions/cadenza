package sharing

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// RunMentions resolves words after the save commits. Only this worker
// looks up names outside the owner’s known people.
func (s *Service) RunMentions(ctx context.Context) {
	for {
		began := time.Now()
		jobs, err := s.nextMentions(ctx)
		rest := mentionRest(time.Since(began))
		if err == nil {
			err = s.processMentions(ctx, jobs)
		}
		if err != nil && ctx.Err() == nil {
			s.log.Error("matching mentions", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(rest):
		}
	}
}

// mentionRest is the time to the next pass. Choosing the next words reads all
// that wait, so a long queue is read less often.
func mentionRest(choosing time.Duration) time.Duration {
	return min(max(10*choosing, time.Second), time.Minute)
}

// ProcessMentions takes a bounded batch, each owner in turn. A failed
// transaction leaves its word for the next pass. A name nobody owns is never
// tried again. A person's words that go over what they may look up by hand, and
// those of an owner's agents over theirs, wait for the next hour and hold up
// nobody else's.
func (s *Service) ProcessMentions(ctx context.Context) error {
	jobs, err := s.nextMentions(ctx)
	if err != nil {
		return err
	}
	return s.processMentions(ctx, jobs)
}

func (s *Service) nextMentions(ctx context.Context) ([]PendingMention, error) {
	turn := MentionTurn{Waiting: s.nobody.spent(), WaitingAgents: s.agentNobody.spent()}
	if last := s.mentionAfter.Load(); last != nil {
		turn.After = *last
	}
	jobs, err := s.d.Store.PendingMentions(ctx, turn)
	if len(jobs) > 0 {
		s.mentionAfter.Store(&jobs[len(jobs)-1].Owner)
	}
	return jobs, err
}

func (s *Service) processMentions(ctx context.Context, jobs []PendingMention) error {
	var failed []error
	for _, j := range jobs {
		if err := s.processMention(ctx, j); err != nil {
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}

func (s *Service) processMention(ctx context.Context, j PendingMention) error {
	if s.mentionOver(j) {
		return s.d.Store.ForgetMention(ctx, j.Seq)
	}
	// What a person writes counts as if they had typed the name to share.
	// The owner's agents have a budget of their own, all of them together.
	budget, writer := s.nobody, kernel.OwnerID(j.By.ID)
	if j.By.Kind != librarydomain.ActorPerson {
		budget, writer = s.agentNobody, j.Owner
	}
	if wait := budget.take(writer) != nil; wait {
		return nil //nolint:nilerr // the word waits for the next hour
	}
	p, err := s.byHandle(ctx, j.Owner, j.Handle)
	nobody := kernel.Is(err, kernel.KindNotFound)
	if !nobody {
		budget.giveBack(writer)
	}
	if err != nil && !nobody {
		return err
	}
	// The same word by somebody who has to wait comes first, or this one could
	// not be settled. Whom it names is known now.
	jobs, err := s.d.Store.EarlierMentions(ctx, j.Seq)
	if err != nil {
		return err
	}
	for _, j := range append(jobs, j) {
		if err := s.settleMention(ctx, j, p, nobody); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) mentionOver(j PendingMention) bool {
	return !s.publicMode() || s.suspended(j.Owner) || !j.At.After(s.d.Clock.Now().Add(-mentionLife))
}

func (s *Service) settleMention(ctx context.Context, j PendingMention, p sharingdomain.Profile, nobody bool) error {
	if s.mentionOver(j) {
		return s.d.Store.ForgetMention(ctx, j.Seq)
	}
	if nobody || p.Owner == j.Owner || s.suspended(p.Owner) {
		_, err := s.d.Store.ClaimMention(ctx, j.Seq)
		return err
	}
	work := mentionWork{m: Mention{Mention: j.Mention, Person: p.Owner}, job: j}
	err := s.matchMention(ctx, &work)
	if kernel.Is(err, kernel.KindNotFound) {
		_, err = s.d.Store.ClaimMention(ctx, j.Seq)
	}
	return err
}

// A decision comes back to the same locks and checks as a first match.
type mentionWork struct {
	m               Mention
	job             PendingMention
	deciding, allow bool
	remember        bool // the owner was told that Allow is for later mentions too
	blocked         bool // the person blocked the owner, which only the person knows
	previous        SharePerson
	to              target
	sent            delivered
}

func (s *Service) matchMention(ctx context.Context, w *mentionWork) error {
	m := w.m
	a, err := s.d.Accounts.Get(ctx, m.Person)
	if err != nil {
		return err
	}
	w.to, err = s.withMail(ctx, target{email: a.Email})
	if err != nil {
		return err
	}
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		w.m = m
		w.sent = delivered{}
		if err := library.LockBoth(ctx, r, m.Owner, m.Person); err != nil {
			return err
		}
		if err := r.HoldArtifact(ctx, m.Owner, m.ArtifactID); err != nil {
			return err
		}
		if !w.deciding {
			ok, err := r.ClaimMention(ctx, w.job.Seq)
			if err != nil || !ok {
				return err
			}
			changed, err := r.MentionNameChanged(ctx, m.Person, w.job.NameSeq)
			if err != nil || changed {
				return err
			}
		}
		if err := s.applyMention(ctx, r, rec, w); err != nil {
			return err
		}
		// Agents need a receipt on retry. Owners keep only an open prompt.
		if !w.deciding && m.By.Kind != librarydomain.ActorAgent && w.m.PromptSeq == 0 {
			return r.ForgetMention(ctx, w.job.Seq)
		}
		return nil
	})
	if err == nil {
		s.mailTo(ctx, w.sent)
	}
	return err
}

// MentionResult is a receipt for a word, never a directory lookup.
type MentionResult struct{ Handle, State string }

// PostMentions runs after commit. Only known recipients can
// take the fast path. A stranger and a nonexistent name stay indistinguishable.
// A delivery failure must not turn a successful post into a failed one.
func (s *Service) PostMentions(ctx context.Context, a library.Actor, post library.ShowOutput) []MentionResult {
	if post.NoNames || !s.publicMode() {
		return nil
	}
	jobs, err := s.postMentions(ctx, a, post)
	if err != nil {
		s.log.ErrorContext(ctx, "reading post mentions", "error", err)
		return nil
	}
	immediate := 0
	for _, j := range jobs {
		if j.Recipient == "" || !j.Pending || !j.At.After(s.d.Clock.Now().Add(-mentionLife)) {
			continue
		}
		// Bound work on the response path. The worker applies the daily limit under lock.
		if immediate >= agentInvites {
			break
		}
		immediate++
		work := mentionWork{m: Mention{Mention: j.Mention, Person: j.Recipient}, job: j.PendingMention}
		if err := s.matchMention(ctx, &work); err != nil {
			s.log.ErrorContext(ctx, "matching post mention", "error", err)
		}
	}
	// A worker may have claimed the same word. Report only committed results.
	if immediate != 0 {
		if latest, err := s.postMentions(ctx, a, post); err == nil {
			jobs = latest
		} else {
			s.log.ErrorContext(ctx, "reading mention receipts", "error", err)
		}
	}
	return mentionReceipts(jobs)
}

// postMentions are the words of an agent's post with whom they reach. Who
// blocked the owner and took the handle since is nobody, as in byHandle.
func (s *Service) postMentions(ctx context.Context, a library.Actor, post library.ShowOutput) ([]PostMention, error) {
	jobs, err := s.d.Store.AgentPostMentions(ctx, a, post)
	if err != nil || !slices.ContainsFunc(jobs, func(j PostMention) bool { return j.Recipient != "" }) {
		return jobs, err
	}
	blockers, err := s.d.Store.Blockers(ctx, a.Owner)
	if err != nil {
		return nil, err
	}
	for i := range jobs {
		if blockers[jobs[i].Recipient].Moved {
			jobs[i].Recipient = ""
		}
	}
	return jobs, nil
}

func mentionReceipts(jobs []PostMention) []MentionResult {
	var out []MentionResult
	for _, j := range jobs {
		state := "needs_owner"
		switch {
		case j.Decision == mentionShared:
			state = "invited"
		case j.AlreadyIn || j.Decision == "in":
			state = "already_in"
		case j.Pending && j.Recipient != "":
			state = "pending"
		}
		out = append(out, MentionResult{Handle: j.Handle, State: state})
	}
	return out
}
