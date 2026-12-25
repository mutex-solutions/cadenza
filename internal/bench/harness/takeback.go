package harness

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"sync"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// takeBackAt is how many questions a session leaves open before it takes them
// back: far under the server's limit for one session, and small enough that
// taking them back is a short write.
const takeBackAt = 50

// setupQuestions is how many open questions one Setup prepares at most, to be
// used up by as many calls: with takeBackAt more, the session is still under
// the server's limit.
const setupQuestions = 240

// asked remembers every question the benchmark asked that is still open, by
// session key. Most are never answered, so each session takes its own back
// now and then, as an agent that no longer needs an answer does; without that
// a session would reach the server's limit of open questions and every later
// ask would fail.
type asked struct {
	mu   sync.Mutex
	open map[string][]string
	kept map[string][]string // still needed: asked by a Setup for its calls, or waited for
}

// ask is the call that asks in as the session with key, and remembers the question.
func (w *World) ask(key string, in spec.AskInput) Call {
	return w.askInto(&w.asked.open, key, in)
}

// askKept is ask for a question that is still needed: it stays open until a
// call used it, it is released, or the next Setup or action starts.
func (w *World) askKept(key string, in spec.AskInput) Call {
	return w.askInto(&w.asked.kept, key, in)
}

func (w *World) askInto(list *map[string][]string, key string, in spec.AskInput) Call {
	return Call{Method: "POST", Path: "/api/v1/questions", Token: key, Body: in, Then: func(body []byte) {
		var out spec.AskOutput
		if json.Unmarshal(body, &out) == nil && out.QuestionID != "" {
			w.asked.add(list, key, out.QuestionID)
		}
	}}
}

// answer is the owner's answer to a question the probe agent asked, which is then no longer open.
func (w *World) answer(id string, in spec.AnswerInput) Call {
	return Call{Method: "POST", Path: "/api/v1/questions/" + id + "/answer", Token: w.owner, Body: in,
		Then: func([]byte) { w.asked.forget(w.probe.key, id) }}
}

// dismiss is the owner's dismissal of a question the probe agent asked, which is then no longer open.
func (w *World) dismiss(id string) Call {
	return Call{Method: "POST", Path: "/api/v1/questions/" + id + "/dismiss", Token: w.owner,
		Then: func([]byte) { w.asked.forget(w.probe.key, id) }}
}

// takeBack withdraws the remembered questions of every session that has at
// least atLeast of them open. Zero, before a Setup or an action, withdraws them
// all, also those kept for calls. What could not be withdrawn stays remembered.
func (w *World) takeBack(ctx context.Context, atLeast int) error {
	var failed error
	for key, ids := range w.asked.due(atLeast) {
		for batch := range slices.Chunk(ids, takeBackAt) {
			if err := w.withdraw(ctx, key, batch); err != nil {
				w.asked.add(&w.asked.open, key, batch...)
				failed = err
			}
		}
	}
	return failed
}

// withdraw takes ids back together. The server refuses them all when one was
// closed meanwhile (an answer that counted although its response was lost);
// then each goes alone, and the closed ones need nothing more.
func (w *World) withdraw(ctx context.Context, key string, ids []string) error {
	call := Call{Method: "POST", Path: "/api/v1/questions/withdraw", Token: key, Body: spec.WithdrawInput{IDs: ids}}
	_, err := w.c.Do(ctx, call, nil)
	var refused *statusError
	if !errors.As(err, &refused) || refused.status != http.StatusConflict {
		return err
	}
	if len(ids) == 1 {
		return nil
	}
	for _, id := range ids {
		if err := w.withdraw(ctx, key, []string{id}); err != nil {
			return err
		}
	}
	return nil
}

func (a *asked) add(list *map[string][]string, key string, ids ...string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if *list == nil {
		*list = map[string][]string{}
	}
	(*list)[key] = append((*list)[key], ids...)
}

// forget drops a question that is closed.
func (a *asked) forget(key, id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, list := range []map[string][]string{a.open, a.kept} {
		if i := slices.Index(list[key], id); i >= 0 {
			list[key] = slices.Delete(list[key], i, i+1)
		}
	}
}

// release gives a kept question that is still open to the ordinary ones, to be taken back with them.
func (a *asked) release(key, id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	i := slices.Index(a.kept[key], id)
	if i < 0 {
		return
	}
	a.kept[key] = slices.Delete(a.kept[key], i, i+1)
	if a.open == nil {
		a.open = map[string][]string{}
	}
	a.open[key] = append(a.open[key], id)
}

// due hands over the questions of the sessions with atLeast open.
func (a *asked) due(atLeast int) map[string][]string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if atLeast == 0 {
		for key, ids := range a.kept {
			if a.open == nil {
				a.open = map[string][]string{}
			}
			a.open[key] = append(a.open[key], ids...)
			delete(a.kept, key)
		}
	}
	out := map[string][]string{}
	for key, ids := range a.open {
		if len(ids) >= max(atLeast, 1) {
			out[key] = ids
			delete(a.open, key)
		}
	}
	return out
}
