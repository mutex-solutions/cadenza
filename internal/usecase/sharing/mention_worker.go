package sharing

import (
	"context"
	"errors"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// RunMentions resolves words after the save commits. Only this worker
// looks up names outside the owner’s known people.
func (s *Service) RunMentions(ctx context.Context) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		if err := s.ProcessMentions(ctx); err != nil && ctx.Err() == nil {
			s.log.Error("matching mentions", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// ProcessMentions takes a bounded batch, oldest first. A failed transaction
// leaves its word for the next pass. A name nobody owns is never tried again.
func (s *Service) ProcessMentions(ctx context.Context) error {
	jobs, err := s.d.Store.PendingMentions(ctx)
	if err != nil {
		return err
	}
	var failed []error
	for _, j := range jobs {
		if err := s.processMention(ctx, j); err != nil {
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}

func (s *Service) processMention(ctx context.Context, j PendingMention) error {
	if !s.publicMode() || s.suspended(j.Owner) || !j.At.After(s.d.Clock.Now().Add(-mentionLife)) {
		return s.d.Store.ForgetMention(ctx, j.Seq)
	}
	p, err := s.d.Store.ProfileByHandle(ctx, j.Handle)
	if kernel.Is(err, kernel.KindNotFound) {
		_, err = s.d.Store.ClaimMention(ctx, j.Seq)
		return err
	}
	if err != nil {
		return err
	}
	if p.Owner == j.Owner || s.suspended(p.Owner) {
		_, err = s.d.Store.ClaimMention(ctx, j.Seq)
		return err
	}
	work := mentionWork{m: Mention{Mention: j.Mention, Person: p.Owner}, job: j}
	err = s.matchMention(ctx, &work)
	if kernel.Is(err, kernel.KindNotFound) {
		_, err = s.d.Store.ClaimMention(ctx, j.Seq)
		return err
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
	if !s.publicMode() {
		return nil
	}
	jobs, err := s.d.Store.AgentPostMentions(ctx, a, post)
	if err != nil {
		s.log.Error("reading post mentions", "error", err)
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
			s.log.Error("matching post mention", "error", err)
		}
	}
	// A worker may have claimed the same word. Report only committed results.
	if immediate != 0 {
		if latest, err := s.d.Store.AgentPostMentions(ctx, a, post); err == nil {
			jobs = latest
		} else {
			s.log.Error("reading mention receipts", "error", err)
		}
	}
	return mentionReceipts(jobs)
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
