package library

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/permission"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Ask creates a question and returns at once (plan D12).
func (s *Service) Ask(ctx context.Context, a Actor, in spec.AskInput) (spec.AskOutput, error) {
	if err := checkAsk(in); err != nil {
		return spec.AskOutput{}, err
	}
	if prev, err := s.store.GetQuestionByRetry(ctx, a.Owner, a.SessionID, in.RetryID); err == nil {
		return spec.AskOutput{QuestionID: prev.ID, ThreadID: prev.ThreadID, URL: s.threadURL(prev.ThreadID)}, nil
	} else if !kernel.Is(err, kernel.KindNotFound) {
		return spec.AskOutput{}, err
	}
	p, err := s.askPolicy(ctx, a, in)
	if err != nil {
		return spec.AskOutput{}, err
	}
	var out spec.AskOutput
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		out, err = s.askIn(ctx, r, rec, a, p, in)
		return err
	})
	return out, err
}

// askPolicy loads the policy an ask needs. The question or post it names
// decides the thread, which may then be any, so that loads them all.
func (s *Service) askPolicy(ctx context.Context, a Actor, in spec.AskInput) (*permission.Policy, error) {
	if in.Replaces != "" || in.PostID != "" {
		return s.policy(ctx, a, "")
	}
	return s.policyFor(ctx, a, in.ThreadID)
}

// askIn asks the question inside the transaction.
func (s *Service) askIn(ctx context.Context, r Repo, rec *recorder, a Actor, p *permission.Policy, in spec.AskInput) (spec.AskOutput, error) {
	now := s.clock.Now()
	threadID, replaced, err := s.askTarget(ctx, r, a, p, in)
	if err != nil {
		return spec.AskOutput{}, err
	}
	title := in.Title
	if title == "" {
		title = firstLine(in.Text, MaxTitle)
	}
	t, created, err := s.resolveThread(ctx, r, a, target{id: threadID, forceNew: in.NewThread, title: title, policy: p})
	if err != nil {
		return spec.AskOutput{}, err
	}
	if !created {
		if err := s.adopt(ctx, r, a, t); err != nil {
			return spec.AskOutput{}, err
		}
	}
	t.Touch(now)
	if err := s.saveThread(ctx, r, rec, a, t, created); err != nil {
		return spec.AskOutput{}, err
	}
	q, err := s.newQuestion(ctx, r, rec, a, t, questionSpec{postID: in.PostID, text: in.Text, choices: in.Choices,
		waiting: in.Waiting, notify: in.Notify, retryID: in.RetryID, at: now})
	if err != nil {
		return spec.AskOutput{}, err
	}
	if err := s.replace(ctx, r, rec, a, replaced, q); err != nil {
		return spec.AskOutput{}, err
	}
	return spec.AskOutput{QuestionID: q.ID, ThreadID: t.ID, URL: s.threadURL(t.ID)}, nil
}

// checkAsk checks a question's fields before anything is looked up.
func checkAsk(in spec.AskInput) error {
	if err := checkText("text", in.Text, true, MaxQuestion); err != nil {
		return err
	}
	if err := checkText("retry_id", in.RetryID, true, MaxRetryID); err != nil {
		return err
	}
	if len(in.Choices) > MaxChoices {
		return kernel.Invalid("at most %d choices, got %d", MaxChoices, len(in.Choices))
	}
	seen := map[string]bool{}
	for _, c := range in.Choices {
		if err := checkText("choice", c, true, MaxChoice); err != nil {
			return err
		}
		if seen[c] {
			return kernel.Invalid("choice %q is listed twice", c)
		}
		seen[c] = true
	}
	return nil
}

// askTarget is the thread a question goes to, from the question it replaces
// or the post it is about, and the question it replaces. Both must be in a
// thread the agent may continue; anything else is "not found".
func (s *Service) askTarget(ctx context.Context, r Repo, a Actor, p *permission.Policy, in spec.AskInput) (string, *Question, error) {
	threadID := in.ThreadID
	var replaced *Question
	if in.Replaces != "" {
		q, err := r.GetQuestion(ctx, a.Owner, in.Replaces)
		if err := s.inThread(ctx, r, a, p, named{"question", in.Replaces, q.threadOf(), err}); err != nil {
			return "", nil, err
		}
		if threadID == "" {
			threadID = q.ThreadID
		} else if threadID != q.ThreadID {
			return "", nil, kernel.Invalid("question %s is in another thread", in.Replaces)
		}
		replaced = q
	}
	if in.PostID != "" {
		post, err := r.GetPost(ctx, a.Owner, in.PostID)
		if err := s.inThread(ctx, r, a, p, named{"post", in.PostID, post.threadOf(), err}); err != nil {
			return "", nil, err
		}
		if threadID == "" {
			threadID = post.ThreadID
		} else if threadID != post.ThreadID {
			return "", nil, kernel.Invalid("post %s is in another thread", in.PostID)
		}
	}
	return threadID, replaced, nil
}

// named is a question, reply or post an agent named, as loading it went.
type named struct {
	what, id string
	threadID string
	loadErr  error
}

// inThread checks that what the agent named is in a thread it may continue.
func (s *Service) inThread(ctx context.Context, r Repo, a Actor, p *permission.Policy, n named) error {
	if n.loadErr != nil && !kernel.Is(n.loadErr, kernel.KindNotFound) {
		return n.loadErr
	}
	var t *Thread
	if n.loadErr == nil {
		var err error
		if t, err = getThread(ctx, r, a, n.threadID); err != nil {
			return err
		}
	}
	return within(p, a, t, n.what, n.id)
}

// replace marks old as replaced by q.
func (s *Service) replace(ctx context.Context, r Repo, rec *recorder, a Actor, old, q *Question) error {
	now := q.CreatedAt
	if old == nil {
		return nil
	}
	if err := old.ReplaceWith(q.ID, now); err != nil {
		return err
	}
	if err := r.UpdateQuestion(ctx, old); err != nil {
		return err
	}
	_, err := rec.add(ctx, s.event(a, spec.EventQuestionChanged, q.ThreadID, old.ID, now))
	return err
}

// questionSpec is what a new question says.
type questionSpec struct {
	postID, text    string
	choices         []string
	waiting         bool
	notify, retryID string
	at              time.Time
}

func (s *Service) newQuestion(ctx context.Context, r Repo, rec *recorder, a Actor, t *Thread, in questionSpec) (*Question, error) {
	q := &Question{ID: kernel.NewID("q"), Owner: a.Owner, ThreadID: t.ID, PostID: in.postID, SessionID: a.SessionID,
		Text: in.text, TextHTML: s.render.Render(in.text), Choices: in.choices, Waiting: in.waiting, NotifyTitle: in.notify,
		Status: spec.QuestionOpen, RetryID: in.retryID, CreatedAt: in.at}
	if err := r.CreateQuestion(ctx, q); err != nil {
		return nil, err
	}
	if _, err := rec.add(ctx, s.event(a, spec.EventQuestionAsked, t.ID, q.ID, in.at)); err != nil {
		return nil, err
	}
	return q, nil
}

// QuestionState is what `cadenza wait` reports. It does not block; the HTTP
// layer waits for events and calls it again.
func (s *Service) QuestionState(ctx context.Context, a Actor, questionID string) (spec.WaitOutput, *Question, error) {
	q, err := s.store.GetQuestion(ctx, a.Owner, questionID)
	if err != nil && !kernel.Is(err, kernel.KindNotFound) {
		return spec.WaitOutput{}, nil, err
	}
	p, perr := s.policy(ctx, a, q.threadOf())
	if perr != nil {
		return spec.WaitOutput{}, nil, perr
	}
	if err := s.inThread(ctx, s.store, a, p, named{"question", questionID, q.threadOf(), err}); err != nil {
		return spec.WaitOutput{}, nil, err
	}
	out := spec.WaitOutput{QuestionID: q.ID, Status: q.Status, ReplacedBy: q.ReplacedBy}
	if q.Status == spec.QuestionAnswered {
		rep, err := s.store.AnswerFor(ctx, a.Owner, q.ID)
		if err != nil {
			return out, q, err
		}
		resp, err := s.toResponse(ctx, a.Owner, rep, q)
		if err != nil {
			return out, q, err
		}
		out.Answer = &resp
	}
	return out, q, nil
}
