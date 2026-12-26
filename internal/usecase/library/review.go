package library

import (
	"cmp"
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
	if in.Skip {
		return q.Skip(in, now)
	}
	if in.Decision != "" && !q.Review && in.Verdict == "" {
		return q.Resolve(in, now)
	}
	if in.Decision != "" {
		return kernel.Invalid("a review takes a verdict, not a decision on a proposal")
	}
	if in.Note != "" {
		return kernel.Invalid("a note goes with a decision on a proposal").WithFix("send the words as the text")
	}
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
// its question again, and a correction leaves the answer it corrected. Once
// the agent has it, it stays: the owner sends a new reply instead. A verdict
// changed the thread's status, so the owner changes the status instead.
func (s *Service) TakeBack(ctx context.Context, owner kernel.OwnerID, id string) error {
	return s.TakeBackAs(ctx, own(owner, ""), id)
}

// TakeBackAs is TakeBack for who may edit the artifact; an invited person
// takes back their own replies only.
func (s *Service) TakeBackAs(ctx context.Context, x Reach, id string) error {
	owner := x.owner
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		rep, w, err := replyForUpdate(ctx, r, x, id)
		if err != nil {
			return err
		}
		if err := mayChange(w.by, rep); err != nil {
			return err
		}
		t, now := w.t, s.clock.Now()
		switch {
		case rep.Kind == librarydomain.ReplyVerdict:
			return kernel.Conflict("a verdict can't be taken back").WithFix("set the artifact's status instead")
		case rep.DeliveredAt != nil:
			return pickedUp()
		}
		if err := s.reopen(ctx, r, rec, w, rep, now); err != nil {
			return err
		}
		if err := s.undoVerdict(ctx, r, rec, t, rep, now); err != nil {
			return err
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
		if err := rec.revoked(ctx, grants, ByPerson(x.caller), now); err != nil {
			return err
		}
		if _, err = rec.add(ctx, ownerEvent(owner, eventlogdomain.EventReplyTakenBack, t, rep.ID, now)); err != nil {
			return err
		}
		if err := rec.trace(ctx, t.did(ByPerson(x.caller), librarydomain.TraceTookBack, now).About(librarydomain.SubjectReply, rep.ID)); err != nil {
			return err
		}
		return w.wrote(ctx, r, now)
	})
}

// replyForUpdate is a reply and its artifact, both read under the artifact's
// locks. The reply is read first only to learn which artifact that is.
func replyForUpdate(ctx context.Context, r Repo, x Reach, id string) (*Reply, held, error) {
	owner := x.owner
	rep, err := r.GetReply(ctx, owner, id)
	if err != nil {
		return nil, held{}, err
	}
	w, err := holdFor(ctx, r, x, holding{id: rep.ThreadID})
	if err != nil {
		return nil, held{}, err
	}
	rep, err = r.GetReply(ctx, owner, id)
	return rep, w, err
}

// reopen opens the question an answer answered, if rep is one, or dismisses
// it when the agent's machine was removed: nobody could pick up another
// answer. A correction reopens nothing: the answer it corrected stands again.
func (s *Service) reopen(ctx context.Context, r Repo, rec *recorder, w held, rep *Reply, now time.Time) error {
	if rep.Kind != librarydomain.ReplyAnswer || rep.QuestionID == "" {
		return nil
	}
	if _, err := r.AnswerBefore(ctx, rep); !kernel.Is(err, kernel.KindNotFound) {
		return err
	}
	q, err := r.GetQuestion(ctx, rep.Owner, rep.QuestionID)
	if err != nil {
		return err
	}
	if err := q.Reopen(); err != nil {
		return err
	}
	if !w.makerLive() {
		if err := q.Dismiss(now); err != nil {
			return err
		}
	}
	if err := r.UpdateQuestion(ctx, q); err != nil {
		return err
	}
	_, err = rec.add(ctx, ownerEvent(rep.Owner, eventlogdomain.EventQuestionChanged, w.t, q.ID, now))
	return err
}

// reviewed is the owner's verdict on the version a review asked about.
type reviewed struct {
	q       *Question
	postID  string
	verdict string
}

// applyReview makes your OK on a review the artifact's verdict too, when it
// is on the latest version: an answer covers only the version it was given
// on, so an older one is only recorded.
func (s *Service) applyReview(ctx context.Context, r Repo, rec *recorder, t *Thread, v reviewed, now time.Time) error {
	if !v.q.Review {
		return nil
	}
	latest, err := s.isLatestPost(ctx, r, v.q.Owner, t, v.postID)
	if err != nil || !latest {
		return err
	}
	return s.setVerdict(ctx, r, rec, t, v.verdict, now)
}

// undoVerdict undoes what the verdict of rep, a reply taken back, did to the
// thread's status, if that status is still rep's: rep is the newest verdict,
// on the latest version, and the status is the one it set. The verdict before
// it stands again when nothing else changed the status in between; else the
// thread is active, so an OK never comes back by guesswork.
func (s *Service) undoVerdict(ctx context.Context, r Repo, rec *recorder, t *Thread, rep *Reply, now time.Time) error {
	if rep.Verdict == "" || t.Status != verdictStatus(rep.Verdict) {
		return nil
	}
	if latest, err := s.isLatestPost(ctx, r, rep.Owner, t, rep.PostID); err != nil || !latest {
		return err
	}
	reps, err := r.ListReplies(ctx, rep.Owner, t.ID)
	if err != nil {
		return err
	}
	prev := newestVerdict(reps, rep.ID)
	if prev != nil && sentBefore(rep, prev) {
		return nil
	}
	stands, err := s.stoodBefore(ctx, r, t, prev, rep)
	if err != nil {
		return err
	}
	if stands {
		return s.setVerdict(ctx, r, rec, t, prev.Verdict, now)
	}
	t.UndoVerdict(now)
	return s.saveStatus(ctx, r, rec, t, now)
}

// stoodBefore says whether prev's verdict was the thread's status when rep
// changed it: on the same version, with no other change between the two.
func (s *Service) stoodBefore(ctx context.Context, r Repo, t *Thread, prev, rep *Reply) (bool, error) {
	if prev == nil {
		return false, nil
	}
	if latest, err := s.isLatestPost(ctx, r, rep.Owner, t, prev.PostID); err != nil || !latest {
		return false, err
	}
	n, err := r.StatusChangesBetween(ctx, prev, rep)
	return n == 1, err // rep's own
}

// newestVerdict is the last verdict among reps but the reply except.
func newestVerdict(reps []Reply, except string) *Reply {
	var last *Reply
	for i := range reps {
		if rep := &reps[i]; rep.Verdict != "" && rep.ID != except && (last == nil || sentBefore(last, rep)) {
			last = rep
		}
	}
	return last
}

// sentBefore orders two replies by when the owner sent them. Seq alone does
// not: a reply handed to another session gets a new one.
func sentBefore(a, b *Reply) bool {
	return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), cmp.Compare(a.Seq, b.Seq)) < 0
}

// checkReviewRound rejects a review verdict for a round that is no longer
// the thread's latest, inside the transaction that locked the thread. It
// returns the post id the verdict reviewed. A correction (prev is the answer
// it corrects) is for the round that answer was given on, never a later one.
func (s *Service) checkReviewRound(ctx context.Context, r Repo, t *Thread, q *Question, prev *Reply, in AnswerInput) (string, error) {
	if in.PostID != "" && q.PostID != "" && in.PostID != q.PostID {
		return "", kernel.Conflict("this review is for a different version").WithFix("review the latest version and answer its review")
	}
	if prev != nil {
		if in.PostID != "" && prev.PostID != "" && in.PostID != prev.PostID {
			return "", kernel.Conflict("your first answer was for a different version").WithFix("review the latest version and answer its review")
		}
		if in.PostID == "" {
			in.PostID = prev.PostID
		}
	}
	selected := cmp.Or(in.PostID, q.PostID)
	if prev != nil && selected == "" {
		return "", kernel.Invalid("a corrected verdict needs the post_id of the version you reviewed").
			WithFix("send the post_id of the latest version")
	}
	return selected, s.requireLatestPost(ctx, r, q.Owner, t, selected)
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

// closeReview closes an open review because the post by is a newer version; ev
// tells the apps and the agent that waits.
func closeReview(ctx context.Context, r Repo, rec *recorder, q *Question, by string, ev eventlogdomain.Event) error {
	if err := q.ReplaceWith(by, ev.At); err != nil {
		return err
	}
	if err := r.CloseQuestion(ctx, q); err != nil {
		return err
	}
	_, err := rec.add(ctx, ev)
	return err
}
