package library

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// answering is one answer on its way into storage.
type answering struct {
	in       AnswerInput
	attached []string
	// sendID names the send the answer is part of, when sent with others.
	sendID string
	now    time.Time
}

// answerIn stores the owner's answer to q, in a transaction that holds q's
// artifact t: a single answer and each answer of a send go through here, so
// both follow the same rules and reach the same agent session.
func (s *Service) answerIn(ctx context.Context, r Repo, rec *recorder, t *Thread, q *Question, a answering) (*Reply, error) {
	in, now, owner := settled(a.in), a.now, q.Owner
	if err := checkText("note", in.Note, false, MaxReplyText); err != nil {
		return nil, err
	}
	prev, err := correctable(ctx, r, t, q, in, now)
	if err != nil {
		return nil, err
	}
	postID := q.PostID
	if q.Review {
		selected, err := s.checkReviewRound(ctx, r, t, q, prev, in)
		if err != nil {
			return nil, err
		}
		postID = selected
	}
	if err := checkAnswerSpot(ctx, r, owner, postID, in); err != nil {
		return nil, err
	}
	if prev != nil {
		err = q.Correct(in, now)
	} else if err = answerQuestion(q, in, now); err == nil {
		err = r.CloseQuestion(ctx, q)
	}
	if err != nil {
		return nil, err
	}
	if err := s.applyReview(ctx, r, rec, t, reviewed{q, postID, in.Verdict}, now); err != nil {
		return nil, err
	}
	rep := &Reply{ID: kernel.NewID("r"), Owner: owner, ThreadID: q.ThreadID, PostID: postID, QuestionID: q.ID,
		SessionID: t.SessionID, Kind: librarydomain.ReplyAnswer, Choice: in.Choice, Text: in.Text, Verdict: in.Verdict,
		Decision: in.Decision, Note: in.Note, Skipped: in.Skip, SendID: a.sendID, Spot: in.Spot, Files: in.Files, Artifacts: a.attached, CreatedAt: now}
	if err := s.saveReply(ctx, r, rec, t, rep, now); err != nil {
		return nil, err
	}
	if _, err := rec.add(ctx, ownerEvent(owner, eventlogdomain.EventQuestionChanged, t, q.ID, now)); err != nil {
		return nil, err
	}
	return rep, nil
}

// settled is an answer as it is stored. The words that come with an approval
// or a rejection are its note: only a change carries a new wording.
func settled(in AnswerInput) AnswerInput {
	if (in.Decision == librarydomain.DecisionApprove || in.Decision == librarydomain.DecisionReject) && in.Note == "" {
		in.Note, in.Text = in.Text, ""
	}
	return in
}

// questionView is a question as the owner's apps read it.
func questionView(q *Question) QuestionView {
	d := q.Detail
	v := QuestionView{ID: q.ID, PostID: q.PostID, TextHTML: q.TextHTML, Choices: q.Choices,
		Waiting: q.Waiting, Status: q.Status, ReplacedBy: q.ReplacedBy, Review: q.Review, CreatedAt: kernel.Millis(q.CreatedAt),
		N: q.Ordinal, Key: d.Key, Group: d.Group, Recommend: d.Recommend, Reason: d.Reason, AskHTML: d.AskHTML, ProposalHTML: d.ProposalHTML}
	if d.Placed {
		v.At = &Place{Attachment: d.Attachment, Page: d.Page, Block: d.Block}
	}
	if q.ClosedAt != nil {
		v.ClosedAt = kernel.Millis(*q.ClosedAt)
	}
	return v
}
