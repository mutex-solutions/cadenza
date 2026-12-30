package library

import (
	"context"
	"slices"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Taking questions back. Only the session that asked may withdraw a question,
// and only while it is open: the owner's answer and the withdrawal both close
// it under the artifact's lock, so exactly one of them wins. A withdrawn
// question stays in its version's history and never reads as a "no".

// Withdraw takes back the session's own open questions: each q_ id, and for
// each p_ id every question, not the review, the session asked on that
// version that is still open. One id that can't be withdrawn leaves everything as it was.
func (s *Service) Withdraw(ctx context.Context, a Actor, in WithdrawInput) (WithdrawOutput, error) {
	if len(in.IDs) == 0 || len(in.IDs) > MaxWithdraw {
		return WithdrawOutput{}, kernel.Invalid("withdraw takes 1 to %d ids, got %d", MaxWithdraw, len(in.IDs)).
			WithFix("cadenza withdraw <question id or post id>…")
	}
	named, err := s.withdrawable(ctx, a, in.IDs)
	if err != nil {
		return WithdrawOutput{}, err
	}
	threads := make([]string, 0, len(named))
	for id := range named {
		threads = append(threads, id)
	}
	slices.Sort(threads)
	now := s.clock.Now()
	out := WithdrawOutput{Withdrawn: []string{}}
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := holdSession(ctx, r, a, false); err != nil {
			return err
		}
		out = WithdrawOutput{Withdrawn: []string{}}
		for _, threadID := range threads {
			if _, err := r.GetThreadForUpdate(ctx, a.Owner, threadID); err != nil {
				return err
			}
			for _, w := range named[threadID] {
				id, already, err := s.withdrawOne(ctx, r, rec, a, w, now)
				switch {
				case err != nil:
					return err
				case already:
					out.Already = append(out.Already, id)
				case id != "":
					out.Withdrawn = append(out.Withdrawn, id)
				}
			}
		}
		return nil
	})
	if err != nil {
		return WithdrawOutput{}, err
	}
	return out, nil
}

// withdrawOne takes one question back, read again under the lock because the
// owner may have answered since. It returns the id it withdrew, or the id
// and already for one withdrawn before; neither for a closed one of a post.
func (s *Service) withdrawOne(ctx context.Context, r Repo, rec *recorder, a Actor, w withdrawing, now time.Time) (id string, already bool, err error) {
	q, err := r.GetQuestion(ctx, a.Owner, w.id)
	if err != nil {
		return "", false, err
	}
	switch {
	case q.Status == librarydomain.QuestionWithdrawn:
		return q.ID, true, nil
	case !q.Open() && !w.explicit:
		return "", false, nil
	case !q.Open():
		return "", false, kernel.Conflict("question %s is already %s; nothing was withdrawn", q.ID, q.Status).
			WithFix("read what happened: cadenza wait %s", q.ID)
	}
	if err := q.Withdraw(now); err != nil {
		return "", false, err
	}
	if err := r.CloseQuestion(ctx, q); err != nil {
		return "", false, err
	}
	if _, err := rec.add(ctx, s.event(a, eventlogdomain.EventQuestionChanged, q.ThreadID, q.ID, now)); err != nil {
		return "", false, err
	}
	return q.ID, false, rec.trace(ctx, TraceLine{Owner: q.Owner, ArtifactID: q.ThreadID, By: byAgent(a), Action: librarydomain.TraceWithdrew,
		SubjectKind: librarydomain.SubjectQuestion, SubjectID: q.ID, QuestionNo: q.Ordinal, At: now})
}

// withdrawing is one question to take back; explicit says the agent named
// it itself, so it must still be open.
type withdrawing struct {
	id       string
	explicit bool
}

// withdrawable resolves ids to the session's own questions, by artifact.
// Anything that is not the session's, existing or not, is "not found".
func (s *Service) withdrawable(ctx context.Context, a Actor, ids []string) (map[string][]withdrawing, error) {
	out := map[string][]withdrawing{}
	add := func(q *Question, explicit bool) {
		of := out[q.ThreadID]
		if i := slices.IndexFunc(of, func(w withdrawing) bool { return w.id == q.ID }); i >= 0 {
			// Named by itself and by its post, in either order.
			of[i].explicit = of[i].explicit || explicit
			return
		}
		out[q.ThreadID] = append(of, withdrawing{q.ID, explicit})
	}
	for _, id := range ids {
		if kernel.HasPrefix(id, "p") {
			qs, err := s.store.ListPostQuestions(ctx, a.Owner, id)
			if err != nil {
				return nil, err
			}
			mine := 0
			for i := range qs {
				// A post's review is not one of its questions: a new version closes it.
				if qs[i].SessionID == a.SessionID && !qs[i].Review {
					mine++
					add(&qs[i], false)
				}
			}
			if mine == 0 {
				return nil, notAsked(id)
			}
			continue
		}
		q, err := s.store.GetQuestion(ctx, a.Owner, id)
		if kernel.Is(err, kernel.KindNotFound) || err == nil && q.SessionID != a.SessionID {
			return nil, notAsked(id)
		}
		if err != nil {
			return nil, err
		}
		add(q, true)
	}
	return out, nil
}

func notAsked(id string) error {
	return kernel.NotFound("%s is no question this session asked, nor a post it asked on; nothing was withdrawn", id).
		WithFix("only the session that asked can withdraw a question; `cadenza post` and `cadenza ask` print the ids")
}
