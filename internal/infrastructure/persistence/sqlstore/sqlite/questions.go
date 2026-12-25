package sqlite

// This file is the source of postgres/questions.go: `make gen` copies it with
// the package name and import path changed. Edit it here only.

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func toQuestion(q db.Question) (*library.Question, error) {
	choices, err := fromJSON[[]string](q.Choices)
	if err != nil {
		return nil, kernel.Internal(err, "decode choices")
	}
	detail, err := fromJSON[library.QuestionDetail](q.Details)
	if err != nil {
		return nil, kernel.Internal(err, "decode question details")
	}
	return &library.Question{Ordinal: int(q.Ordinal), Detail: detail, ID: q.ID, Owner: kernel.OwnerID(q.OwnerID), ThreadID: q.ThreadID, PostID: q.PostID, SessionID: q.SessionID,
		Text: q.Text, TextHTML: q.TextHtml, Choices: choices, Waiting: q.Waiting, NotifyTitle: q.NotifyTitle, Status: q.Status,
		ReplacedBy: q.ReplacedBy, RetryID: q.RetryID, Review: q.Review, ByGrant: q.ByGrant, CreatedAt: tm(q.CreatedAt),
		ClosedAt: nullTime(q.ClosedAt)}, nil
}

func (r *repo) CreateQuestion(ctx context.Context, q *library.Question) error {
	err := r.q.CreateQuestion(ctx, db.CreateQuestionParams{ID: q.ID, OwnerID: string(q.Owner), ThreadID: q.ThreadID, PostID: q.PostID,
		SessionID: q.SessionID, Text: q.Text, TextHtml: q.TextHTML, Choices: toJSON(q.Choices), Waiting: q.Waiting,
		NotifyTitle: q.NotifyTitle, Status: q.Status, ReplacedBy: q.ReplacedBy, RetryID: q.RetryID, CreatedAt: ms(q.CreatedAt),
		ClosedAt: nullMS(q.ClosedAt), Review: q.Review, Ordinal: int64(q.Ordinal), Details: detailJSON(q.Detail),
		ByGrant: q.ByGrant})
	if sqlstore.IsUniqueViolation(err) {
		return kernel.Conflict("a question with retry id %s exists", q.RetryID).WithFix("retry: the existing question is returned")
	}
	return wrap(err, "create question")
}

func (r *repo) GetQuestion(ctx context.Context, owner kernel.OwnerID, id string) (*library.Question, error) {
	q, err := r.q.GetQuestion(ctx, db.GetQuestionParams{OwnerID: string(owner), ID: id})
	if err := notFound(err, "question"); err != nil {
		return nil, err
	}
	return toQuestion(q)
}

func (r *repo) GetQuestionByRetry(ctx context.Context, owner kernel.OwnerID, sessionID, retryID string) (*library.Question, error) {
	q, err := r.q.GetQuestionByRetry(ctx, db.GetQuestionByRetryParams{OwnerID: string(owner), SessionID: sessionID, RetryID: retryID})
	if err := notFound(err, "question"); err != nil {
		return nil, err
	}
	return toQuestion(q)
}

func (r *repo) CountOpenQuestions(ctx context.Context, owner kernel.OwnerID, sessionID string) (int, error) {
	n, err := r.q.CountOpenQuestionsOfSession(ctx, db.CountOpenQuestionsOfSessionParams{OwnerID: string(owner), SessionID: sessionID})
	return int(n), wrap(err, "count open questions")
}

// UpdateQuestion locks the question's thread before the question, the order
// every other change to both takes (see LockQuestionThread).
func (r *repo) UpdateQuestion(ctx context.Context, q *library.Question) error {
	if err := r.q.LockQuestionThread(ctx, db.LockQuestionThreadParams{OwnerID: string(q.Owner), QuestionID: q.ID}); err != nil {
		return wrap(err, "lock thread")
	}
	n, err := r.q.UpdateQuestion(ctx, db.UpdateQuestionParams{OwnerID: string(q.Owner), ID: q.ID, Status: q.Status,
		ReplacedBy: q.ReplacedBy, ClosedAt: nullMS(q.ClosedAt)})
	return updated(n, err, "question", q.ID)
}

// CloseQuestion closes a question only while it is still open; another
// writer that already closed it makes this a conflict.
func (r *repo) CloseQuestion(ctx context.Context, q *library.Question) error {
	if err := r.q.LockQuestionThread(ctx, db.LockQuestionThreadParams{OwnerID: string(q.Owner), QuestionID: q.ID}); err != nil {
		return wrap(err, "lock thread")
	}
	n, err := r.q.CloseQuestion(ctx, db.CloseQuestionParams{OwnerID: string(q.Owner), ID: q.ID, Status: q.Status,
		ReplacedBy: q.ReplacedBy, ClosedAt: nullMS(q.ClosedAt)})
	if err != nil {
		return wrap(err, "close question")
	}
	if n == 0 {
		return kernel.Conflict("question %s is already closed", q.ID)
	}
	return nil
}

func (r *repo) ListOpenReviews(ctx context.Context, owner kernel.OwnerID, threadID string) ([]library.Question, error) {
	qs, err := r.q.OpenReviewQuestions(ctx, db.OpenReviewQuestionsParams{OwnerID: string(owner), ThreadID: threadID})
	if err != nil {
		return nil, wrap(err, "list open reviews")
	}
	return questionsOf(qs)
}

func (r *repo) OpenQuestionsBefore(ctx context.Context, owner kernel.OwnerID, threadID string, seq int) ([]library.Question, error) {
	qs, err := r.q.OpenQuestionsBefore(ctx, db.OpenQuestionsBeforeParams{OwnerID: string(owner), ThreadID: threadID, Seq: int64(seq)})
	if err != nil {
		return nil, wrap(err, "list open questions of earlier versions")
	}
	return questionsOf(qs)
}

func (r *repo) ListQuestions(ctx context.Context, owner kernel.OwnerID, threadID string) ([]library.Question, error) {
	qs, err := r.q.ListQuestions(ctx, db.ListQuestionsParams{OwnerID: string(owner), ThreadID: threadID})
	if err != nil {
		return nil, wrap(err, "list questions")
	}
	return questionsOf(qs)
}

func questionsOf(qs []db.Question) ([]library.Question, error) {
	out := make([]library.Question, 0, len(qs))
	for _, q := range qs {
		qq, err := toQuestion(q)
		if err != nil {
			return nil, err
		}
		out = append(out, *qq)
	}
	return out, nil
}

// detailJSON stores what a question says besides its text; a plain question
// stores nothing.
func detailJSON(d library.QuestionDetail) string {
	if d == (library.QuestionDetail{}) {
		return ""
	}
	return toJSON(d)
}

func (r *repo) ListPostQuestions(ctx context.Context, owner kernel.OwnerID, postID string) ([]library.Question, error) {
	qs, err := r.q.ListPostQuestions(ctx, db.ListPostQuestionsParams{OwnerID: string(owner), PostID: postID})
	if err != nil {
		return nil, wrap(err, "list post questions")
	}
	return questionsOf(qs)
}

func (r *repo) CreateAnswerReceipt(ctx context.Context, x *library.AnswerReceipt) error {
	err := r.q.CreateAnswerReceipt(ctx, db.CreateAnswerReceiptParams{OwnerID: string(x.Owner), SendID: x.SendID, ThreadID: x.ThreadID,
		Fingerprint: x.Fingerprint, Result: x.Result, CreatedAt: ms(x.CreatedAt)})
	if sqlstore.IsUniqueViolation(err) {
		return kernel.Conflict("send id %s was already used", x.SendID)
	}
	return wrap(err, "create answer receipt")
}

func (r *repo) GetAnswerReceipt(ctx context.Context, owner kernel.OwnerID, sendID string) (*library.AnswerReceipt, error) {
	x, err := r.q.GetAnswerReceipt(ctx, db.GetAnswerReceiptParams{OwnerID: string(owner), SendID: sendID})
	if err != nil {
		return nil, notFound(err, "receipt")
	}
	out := library.AnswerReceipt{Owner: owner, SendID: sendID, ThreadID: x.ThreadID,
		Fingerprint: x.Fingerprint, Result: x.Result, CreatedAt: tm(x.CreatedAt)}
	return &out, nil
}

func (r *repo) AskedSince(ctx context.Context, a library.Actor, since time.Time) ([]library.AskingSession, error) {
	rows, err := r.q.AskedSince(ctx, db.AskedSinceParams{OwnerID: string(a.Owner), MachineID: a.MachineID, Agent: a.Agent, Since: ms(since)})
	if err != nil {
		return nil, wrap(err, "look for who asked since")
	}
	out := make([]library.AskingSession, len(rows))
	for i, x := range rows {
		out[i] = library.AskingSession{ID: x.ID, Cwd: x.Cwd, Repo: x.Repo, CreatedAt: tm(x.CreatedAt), AskedAt: tm(x.AskedAt)}
	}
	return out, nil
}
