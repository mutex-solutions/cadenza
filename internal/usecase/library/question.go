package library

import (
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Question is an agent asking the owner. Lifecycle:
//
//	open ──(owner answers)──► answered
//	open ──(agent asks a newer one or posts a new round)──► replaced
//	open ──(owner dismisses)──► dismissed
//	answered ──(owner corrects the answer)──► answered
type Question struct {
	ID          string
	Owner       kernel.OwnerID
	ThreadID    string
	PostID      string
	SessionID   string
	Text        string
	TextHTML    string
	Choices     []string
	Waiting     bool
	NotifyTitle string
	Status      string
	ReplacedBy  string
	RetryID     string
	// Review asks for the owner's OK: it is answered with a verdict,
	// never a choice.
	Review    bool
	CreatedAt time.Time
	ClosedAt  *time.Time
}

// Open reports whether the question still waits for an answer.
func (q *Question) Open() bool { return q.Status == librarydomain.QuestionOpen }

// closedStatus is how the question ended, or "" while it is open.
func (q *Question) closedStatus() string {
	if q.Open() {
		return ""
	}
	return q.Status
}

func (q *Question) mustBeOpen() error {
	if !q.Open() {
		return kernel.Conflict("question %s is already %s", q.ID, q.Status)
	}
	return nil
}

func (q *Question) close(status string, now time.Time) error {
	if err := q.mustBeOpen(); err != nil {
		return err
	}
	q.Status = status
	q.ClosedAt = &now
	return nil
}

// Answer closes the question with an answer. A choice, when given, must be
// one of the question's choices. A review takes a verdict instead (Decide).
func (q *Question) Answer(choice, text string, now time.Time) error {
	if q.Review {
		return kernel.Invalid("question %s asks for your OK", q.ID).
			WithFix("answer it with verdict %q or %q", librarydomain.VerdictApprove, librarydomain.VerdictRequestChanges)
	}
	if choice != "" {
		found := false
		for _, c := range q.Choices {
			if c == choice {
				found = true
				break
			}
		}
		if !found {
			return kernel.Invalid("%q is not one of the choices", choice)
		}
	}
	if choice == "" && text == "" {
		return kernel.Invalid("an answer needs a choice or some text")
	}
	return q.close(librarydomain.QuestionAnswered, now)
}

// Decide closes a review with the owner's verdict: approve, or request
// changes (the text says which).
func (q *Question) Decide(verdict string, now time.Time) error {
	if !q.Review {
		return kernel.Invalid("question %s is not a review", q.ID).WithFix("answer it with a choice or text")
	}
	if verdict != librarydomain.VerdictApprove && verdict != librarydomain.VerdictRequestChanges {
		return kernel.Invalid("unknown verdict %q", verdict).WithFix("use %q or %q", librarydomain.VerdictApprove, librarydomain.VerdictRequestChanges)
	}
	return q.close(librarydomain.QuestionAnswered, now)
}

// Correct checks a second answer to an answered question by the rules of the
// first. The question stays answered, closed when it was.
func (q *Question) Correct(in AnswerInput, now time.Time) error {
	as := *q
	as.Status = librarydomain.QuestionOpen
	return answerQuestion(&as, in, now)
}

// Reopen opens an answered question again, after the owner took the answer
// back before the agent picked it up.
func (q *Question) Reopen() error {
	if q.Status != librarydomain.QuestionAnswered {
		return kernel.Conflict("question %s is %s", q.ID, q.Status)
	}
	q.Status, q.ClosedAt = librarydomain.QuestionOpen, nil
	return nil
}

// Dismiss closes the question without an answer.
func (q *Question) Dismiss(now time.Time) error { return q.close(librarydomain.QuestionDismissed, now) }

// ReplaceWith closes the question because the agent asked a newer one.
func (q *Question) ReplaceWith(newID string, now time.Time) error {
	if err := q.close(librarydomain.QuestionReplaced, now); err != nil {
		return err
	}
	q.ReplacedBy = newID
	return nil
}
