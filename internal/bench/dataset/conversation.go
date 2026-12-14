package dataset

import (
	"context"
	"fmt"
	"time"

	"github.com/mutex-solutions/cadenza/internal/review"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Shares of threads that get each kind of conversation.
const (
	askShare     = 0.25 // the agent asks a question
	answerShare  = 0.60 // of questions: answered (then 15% dismissed, the rest stay open)
	dismissShare = 0.75
	noteShare    = 0.20 // the owner leaves a note
	replyShare   = 0.50 // of notes: the agent replies
	verdictShare = 0.10 // the owner requests changes
)

// converse adds questions, answers, notes, agent replies and verdicts.
func (b *builder) converse(ctx context.Context, i, sess int, threadID string, posts []string) error {
	a := b.actors[sess]
	last := posts[len(posts)-1]
	if b.c.chance(askShare) {
		if err := b.question(ctx, i, a, threadID, last); err != nil {
			return err
		}
	}
	if b.c.chance(noteShare) {
		if err := b.note(ctx, a, sess, posts[b.c.rng.IntN(len(posts))]); err != nil {
			return err
		}
	}
	if b.c.chance(verdictShare) {
		b.m.Counts.Replies++
		_, err := b.s.review.AddReply(ctx, b.owner, spec.ReplyInput{PostID: last, Kind: spec.ReplyVerdict,
			Verdict: spec.VerdictRequestChanges, Text: "Close, but the empty state is missing."})
		return err
	}
	return nil
}

func (b *builder) question(ctx context.Context, i int, a review.Actor, threadID, postID string) error {
	q, err := b.s.review.Ask(ctx, a, spec.AskInput{ThreadID: threadID, PostID: postID, Text: "Which approach should I take?",
		Choices: []string{"keep it simple", "do it properly", "skip it"}, Waiting: b.c.chance(0.5), RetryID: fmt.Sprintf("a%d-q", i)})
	if err != nil {
		return err
	}
	b.m.Counts.Questions++
	b.s.clock.Advance(time.Duration(1+b.c.rng.IntN(30)) * time.Minute)
	switch r := b.c.rng.Float64(); {
	case r < answerShare:
		b.m.Counts.Answers++
		_, err = b.s.review.Answer(ctx, b.owner, q.QuestionID, spec.AnswerInput{Choice: "do it properly", Text: "and add a test"})
	case r < dismissShare:
		err = b.s.review.Dismiss(ctx, b.owner, q.QuestionID)
	}
	return err
}

func (b *builder) note(ctx context.Context, a review.Actor, sess int, postID string) error {
	out, err := b.s.review.AddReply(ctx, b.owner, spec.ReplyInput{PostID: postID, Kind: spec.ReplyNote,
		Text: "The spacing on mobile looks off; can you check?"})
	if err != nil {
		return err
	}
	b.m.Counts.Replies++
	if b.c.chance(replyShare) {
		return b.s.review.AgentReply(ctx, a, out.ReplyID, "Fixed in the next round.")
	}
	if len(b.m.Notes) < sampleNotes {
		b.m.Notes = append(b.m.Notes, NoteRef{ReplyID: out.ReplyID, Session: sess})
	}
	return nil
}

// finish ends the thread the way threads end: archived, approved, marked
// done by the agent, or still active; about half are read.
func (b *builder) finish(ctx context.Context, a review.Actor, threadID string) error {
	var err error
	switch r := b.c.rng.Float64(); {
	case r < 0.20:
		err = b.s.review.SetThreadStatus(ctx, b.owner, threadID, spec.ThreadArchived)
	case r < 0.45:
		err = b.s.review.SetThreadStatus(ctx, b.owner, threadID, spec.ThreadApproved)
	case r < 0.60:
		err = b.s.review.Done(ctx, a, threadID, "All done.")
	}
	if err != nil || !b.c.chance(0.5) {
		return err
	}
	return b.s.review.MarkRead(ctx, b.owner, threadID)
}
