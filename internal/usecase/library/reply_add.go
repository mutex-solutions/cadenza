package library

import (
	"cmp"
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/kernel/mention"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// AddReply is a note, verdict, pinned comment or sketch on a post.
func (s *Service) AddReply(ctx context.Context, owner kernel.OwnerID, in ReplyInput) (ReplyOutput, error) {
	return s.AddReplyAs(ctx, own(owner, ""), in)
}

// checkReply checks a reply as it was sent, and returns the ids it attaches and
// the fingerprint its send id stands for.
func checkReply(in ReplyInput) (attached []string, mark string, err error) {
	if err := checkReplyKind(in); err != nil {
		return nil, "", err
	}
	if err := checkReplyBody(in.Text, in.Files); err != nil {
		return nil, "", err
	}
	if attached, err = attachedIDs(in.Artifacts); err != nil {
		return nil, "", err
	}
	mark, err = replyMark(in)
	return attached, mark, err
}

// sentBefore fills out in from an earlier call of x with this send id, read
// under the artifact's lock, as in SendAnswers.
func (out *ReplyOutput) sentBefore(ctx context.Context, r Repo, x Reach, threadID string, mark sendMark) (bool, error) {
	sent, found, err := sentEarlier(ctx, r, x, threadID, mark)
	if err != nil || !found {
		return false, err
	}
	out.ReplyID, out.to = sent.Replies[0].ReplyID, sent.Replies[0].SessionID
	rep, err := r.GetReply(ctx, x.owner, out.ReplyID)
	if out.TakenBack = kernel.Is(err, kernel.KindNotFound); out.TakenBack {
		return true, nil
	}
	if err == nil && x.Owned() {
		out.Mentions = mention.Handles(rep.Text)
	}
	return true, err
}

// verdictOn sets the verdict of a reply on its version, the latest one.
func (s *Service) verdictOn(ctx context.Context, r Repo, rec *recorder, t *Thread, in ReplyInput, now time.Time) error {
	if err := s.requireLatestPost(ctx, r, t.Owner, t, in.PostID); err != nil {
		return err
	}
	return s.setVerdict(ctx, r, rec, t, in.Verdict, now)
}

// AddReplyAs is AddReply for who may edit the artifact.
func (s *Service) AddReplyAs(ctx context.Context, x Reach, in ReplyInput) (ReplyOutput, error) {
	owner := x.owner
	attached, mark, err := checkReply(in)
	if err != nil {
		return ReplyOutput{}, err
	}
	var out ReplyOutput
	err = s.txWithFiles(ctx, x, withPreviews(in.Files), func(r Repo, rec *recorder, record files.RecordFiles) error {
		p, err := r.GetPost(ctx, owner, in.PostID)
		if err != nil {
			return err
		}
		if err := checkSpot(in.Spot, p); err != nil {
			return err
		}
		w, err := holdFor(ctx, r, x, holding{id: p.ThreadID, sessions: []string{cmp.Or(in.SessionID, p.SessionID)}, attached: attached})
		if err != nil {
			return err
		}
		t, now := w.t, s.clock.Now()
		if in.SendID != "" {
			if found, err := out.sentBefore(ctx, r, x, t.ID, sendMark{in.SendID, mark}); found || err != nil {
				return err
			}
		}
		if err := record(ctx, r); err != nil {
			return err
		}
		if in.Kind == librarydomain.ReplyVerdict {
			if err := s.verdictOn(ctx, r, rec, t, in, now); err != nil {
				return err
			}
		}
		to, err := recipient(ctx, r, t, now, p.SessionID, in.SessionID)
		if err != nil {
			return err
		}
		rep := &Reply{ID: kernel.NewID("r"), Owner: owner, ThreadID: t.ID, PostID: p.ID, SessionID: to,
			Kind: in.Kind, Text: in.Text, Verdict: in.Verdict, Spot: in.Spot, Files: in.Files, Extra: in.Extra, Artifacts: attached,
			SendID: in.SendID, CreatedAt: now, Author: w.by.author()}
		if err := s.saveReply(ctx, r, rec, w, rep, nil); err != nil {
			return err
		}
		out.Mentions = rep.mentions
		out.ReplyID, out.to = rep.ID, to
		if err := w.wrote(ctx, r, now); err != nil {
			return err
		}
		if in.SendID == "" {
			return nil
		}
		return keepReceipt(ctx, r, AnswerReceipt{Owner: owner, Author: x.author(), SendID: in.SendID, ThreadID: t.ID, Fingerprint: mark, CreatedAt: now},
			sentResult{Replies: []SentReply{{ReplyID: rep.ID, SessionID: to}}})
	})
	return s.sentTo(ctx, x, out, err)
}
