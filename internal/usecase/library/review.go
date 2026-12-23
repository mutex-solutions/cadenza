package library

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Reviews and taking answers back. A review is a question
// answered with a verdict. The owner can take back a reply until the agent
// picks it up: acknowledges it (responses-ack, which `cadenza wait` and
// `cadenza inbox` send once files are saved). Both sides change the reply
// only while it is undelivered, so exactly one of them wins; an agent whose
// acknowledgement loses is told the reply is gone, and the CLI never shows it.

// answerQuestion closes q with the owner's answer: a verdict for a review, a
// choice or text otherwise.
func answerQuestion(q *Question, in AnswerInput, now time.Time) error {
	if q.Review && in.Choice != "" {
		return kernel.Invalid("question %s asks for your OK, not a choice", q.ID).
			WithFix("answer it with verdict %q or %q", librarydomain.VerdictApprove, librarydomain.VerdictRequestChanges)
	}
	if q.Review || in.Verdict != "" {
		return q.Decide(in.Verdict, now)
	}
	return q.Answer(in.Choice, in.Text, now)
}

// TakeBack removes a reply the agent has not picked up yet; an answer opens
// its question again. Once the agent has it, it stays: the owner sends a new
// reply instead. A verdict changed the thread's status, so the owner changes
// the status instead.
func (s *Service) TakeBack(ctx context.Context, owner kernel.OwnerID, id string) error {
	now := s.clock.Now()
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		rep, t, err := replyForUpdate(ctx, r, owner, id)
		if err != nil {
			return err
		}
		switch {
		case rep.Kind == librarydomain.ReplyVerdict:
			return kernel.Conflict("a verdict can't be taken back").WithFix("set the artifact's status instead")
		case rep.DeliveredAt != nil:
			return pickedUp()
		}
		if err := s.reopen(ctx, r, rec, t, rep, now); err != nil {
			return err
		}
		if rep.Verdict != "" && t.UndoVerdict(now) {
			if err := s.saveStatus(ctx, r, rec, t, now); err != nil {
				return err
			}
		}
		taken, err := r.TakeBackReply(ctx, owner, id)
		if err != nil {
			return err
		}
		if !taken {
			return pickedUp()
		}
		grants, err := r.DeleteReplyGrants(ctx, owner, id)
		if err != nil {
			return err
		}
		for i := range grants {
			g := &grants[i]
			e := eventlogdomain.Event{Owner: g.Owner, Kind: eventlogdomain.EventAccessRevoked, ThreadID: g.ArtifactID, RefID: g.ID, At: now}
			if _, err := rec.add(ctx, e); err != nil {
				return err
			}
		}
		_, err = rec.add(ctx, ownerEvent(owner, eventlogdomain.EventReplyTakenBack, t, rep.ID, now))
		return err
	})
}

// replyForUpdate is a reply and its thread, both read under the thread's
// row lock. The reply is read first only to learn which thread that is.
func replyForUpdate(ctx context.Context, r Repo, owner kernel.OwnerID, id string) (*Reply, *Thread, error) {
	rep, err := r.GetReply(ctx, owner, id)
	if err != nil {
		return nil, nil, err
	}
	t, err := r.GetThreadForUpdate(ctx, owner, rep.ThreadID)
	if err != nil {
		return nil, nil, err
	}
	rep, err = r.GetReply(ctx, owner, id)
	return rep, t, err
}

// reopen opens the question an answer answered, if rep is one.
func (s *Service) reopen(ctx context.Context, r Repo, rec *recorder, t *Thread, rep *Reply, now time.Time) error {
	if rep.Kind != librarydomain.ReplyAnswer || rep.QuestionID == "" {
		return nil
	}
	q, err := r.GetQuestion(ctx, rep.Owner, rep.QuestionID)
	if err != nil {
		return err
	}
	if err := q.Reopen(); err != nil {
		return err
	}
	if err := r.UpdateQuestion(ctx, q); err != nil {
		return err
	}
	_, err = rec.add(ctx, ownerEvent(rep.Owner, eventlogdomain.EventQuestionChanged, t, q.ID, now))
	return err
}

// checkReviewRound rejects a review verdict for a round that is no longer
// the thread's latest, inside the transaction that locked the thread. It
// returns the post id the verdict reviewed.
func (s *Service) checkReviewRound(ctx context.Context, r Repo, owner kernel.OwnerID, t *Thread, q *Question, in AnswerInput) (string, error) {
	if in.PostID != "" && q.PostID != "" && in.PostID != q.PostID {
		return "", kernel.Conflict("this review is for a different version").WithFix("review the latest version and answer its review")
	}
	selected := in.PostID
	if selected == "" {
		selected = q.PostID
	}
	return selected, s.requireLatestPost(ctx, r, owner, t, selected)
}

// requireLatestPost checks that postID is still the thread's latest round;
// a verdict on an older round could approve work the owner has not seen.
func (s *Service) requireLatestPost(ctx context.Context, r Repo, owner kernel.OwnerID, t *Thread, postID string) error {
	return s.checkLatestPost(ctx, r, owner, t, postID, latestPostRule{
		stale: "a newer version arrived; review it before approving or asking for changes",
		fix:   "open the latest version and review its card, or ask the agent to post a new review",
	})
}

// requireAskPost rejects a review asked about an earlier round: its verdict
// could never be accepted, leaving a review card the owner can only dismiss.
func (s *Service) requireAskPost(ctx context.Context, r Repo, owner kernel.OwnerID, t *Thread, postID string) error {
	return s.checkLatestPost(ctx, r, owner, t, postID, latestPostRule{
		stale: "a newer version arrived; ask for review of the latest version",
		fix:   "ask on the latest post",
	})
}

type latestPostRule struct {
	stale, fix string
}

func (s *Service) checkLatestPost(ctx context.Context, r Repo, owner kernel.OwnerID, t *Thread, postID string, rule latestPostRule) error {
	if postID == "" {
		return nil
	}
	p, err := r.GetPost(ctx, owner, postID)
	if err != nil {
		return err
	}
	if p.ThreadID != t.ID {
		return kernel.Invalid("post %s is not in artifact %s", postID, t.ID)
	}
	if p.Seq != t.NextSeq-1 {
		return kernel.Conflict("%s", rule.stale).WithFix("%s", rule.fix)
	}
	return nil
}

// setVerdict applies the owner's approve or request-changes to the thread.
func (s *Service) setVerdict(ctx context.Context, r Repo, rec *recorder, t *Thread, verdict string, now time.Time) error {
	if err := t.ApplyVerdict(verdict, now); err != nil {
		return err
	}
	return s.saveStatus(ctx, r, rec, t, now)
}

// saveStatus stores a thread whose status changed, and says so to the apps.
func (s *Service) saveStatus(ctx context.Context, r Repo, rec *recorder, t *Thread, now time.Time) error {
	if err := r.UpdateThread(ctx, t); err != nil {
		return err
	}
	_, err := rec.add(ctx, ownerEvent(t.Owner, eventlogdomain.EventThreadStatus, t, t.ID, now))
	return err
}

// pickedUp is the error for taking back a reply the agent already has. It is
// said to the person who sent it, so it names no internal id.
func pickedUp() error {
	return kernel.Conflict("the agent already has your reply, so it can't be taken back").WithFix("send a new reply instead")
}

// orTakenBack says a reply that is gone was taken back; any other error
// passes through.
func orTakenBack(err error, id string) error {
	if kernel.Is(err, kernel.KindNotFound) {
		return kernel.NotFound("reply %s was taken back", id).WithFix("wait again or check your inbox: the owner may send another")
	}
	return err
}

// isLatestPost reports whether postID is the artifact's newest version; a
// question about no post counts as the latest.
func (s *Service) isLatestPost(ctx context.Context, r Repo, owner kernel.OwnerID, t *Thread, postID string) (bool, error) {
	if postID == "" {
		return true, nil
	}
	p, err := r.GetPost(ctx, owner, postID)
	if err != nil {
		return false, err
	}
	return p.Seq == t.NextSeq-1, nil
}
