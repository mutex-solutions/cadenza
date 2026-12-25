package dataset

import (
	"context"
	"fmt"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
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
		_, err := b.s.library.AddReply(ctx, b.owner, library.ReplyInput{PostID: last, Kind: librarydomain.ReplyVerdict,
			Verdict: librarydomain.VerdictRequestChanges, Text: "Close, but the empty state is missing."})
		return err
	}
	return nil
}

func (b *builder) question(ctx context.Context, i int, a library.Actor, threadID, postID string) error {
	q, err := b.s.library.Ask(ctx, a, library.AskInput{ThreadID: threadID, PostID: postID, Text: "Which approach should I take?",
		Choices: []string{"keep it simple", "do it properly", "skip it"}, Waiting: b.c.chance(0.5), RetryID: fmt.Sprintf("a%d-q", i)})
	if err != nil {
		return err
	}
	b.m.Counts.Questions++
	b.s.clock.Advance(time.Duration(1+b.c.rng.IntN(30)) * time.Minute)
	switch r := b.c.rng.Float64(); {
	case r < answerShare:
		b.m.Counts.Answers++
		_, err = b.s.library.Answer(ctx, b.owner, q.QuestionID, library.AnswerInput{Choice: "do it properly", Text: "and add a test"})
	case r < dismissShare:
		err = b.s.library.Dismiss(ctx, b.owner, q.QuestionID)
	}
	return err
}

func (b *builder) note(ctx context.Context, a library.Actor, sess int, postID string) error {
	out, err := b.s.library.AddReply(ctx, b.owner, library.ReplyInput{PostID: postID, Kind: librarydomain.ReplyNote,
		Text: "The spacing on mobile looks off; can you check?"})
	if err != nil {
		return err
	}
	b.m.Counts.Replies++
	if b.c.chance(replyShare) {
		return b.s.library.AgentReply(ctx, a, out.ReplyID, "Fixed in the next round.")
	}
	if len(b.m.Notes) < sampleNotes {
		b.m.Notes = append(b.m.Notes, NoteRef{ReplyID: out.ReplyID, Session: sess})
	}
	return nil
}

// finish ends the thread the way threads end: archived, approved, marked
// done by the agent, or still active; about half are read.
func (b *builder) finish(ctx context.Context, a library.Actor, threadID, postID string) error {
	var err error
	switch r := b.c.rng.Float64(); {
	case r < 0.20:
		err = b.s.library.SetThreadStatus(ctx, b.owner, threadID, library.ThreadStatusInput{Status: librarydomain.ThreadArchived})
	case r < 0.45:
		err = b.s.library.SetThreadStatus(ctx, b.owner, threadID, library.ThreadStatusInput{
			Status: librarydomain.ThreadApproved, PostID: postID})
	case r < 0.60:
		_, err = b.s.library.Done(ctx, a, threadID, "All done.")
	}
	if err != nil || !b.c.chance(0.5) {
		return err
	}
	return b.s.library.MarkRead(ctx, b.owner, threadID)
}
