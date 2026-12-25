package harness

import (
	"context"
	"encoding/json"
	"sync"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// takeBackAt is how many questions a session leaves open before it takes them
// back: far under the server's limit for one session, and small enough that
// taking them back is a short write.
const takeBackAt = 50

// asked remembers the questions the measured asks leave open, by session key.
// Nobody answers them, so each session takes its own back now and then, as an
// agent that no longer needs an answer does; without that a session would
// reach the server's limit of open questions and every later ask would fail.
type asked struct {
	mu   sync.Mutex
	open map[string][]string
}

// ask is the call that asks in as the session with key, and remembers the question.
func (w *World) ask(key string, in spec.AskInput) Call {
	return Call{Method: "POST", Path: "/api/v1/questions", Token: key, Body: in, Then: func(body []byte) {
		var out spec.AskOutput
		if json.Unmarshal(body, &out) != nil || out.QuestionID == "" {
			return
		}
		w.asked.mu.Lock()
		defer w.asked.mu.Unlock()
		if w.asked.open == nil {
			w.asked.open = map[string][]string{}
		}
		w.asked.open[key] = append(w.asked.open[key], out.QuestionID)
	}}
}

// takeBack withdraws the remembered questions of every session that has at
// least atLeast of them open.
func (w *World) takeBack(ctx context.Context, atLeast int) error {
	for key, ids := range w.asked.due(atLeast) {
		for len(ids) > 0 {
			n := min(len(ids), takeBackAt)
			call := Call{Method: "POST", Path: "/api/v1/questions/withdraw", Token: key, Body: spec.WithdrawInput{IDs: ids[:n]}}
			if _, err := w.c.Do(ctx, call, nil); err != nil {
				return err
			}
			ids = ids[n:]
		}
	}
	return nil
}

// due hands over the questions of the sessions with atLeast open.
func (a *asked) due(atLeast int) map[string][]string {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := map[string][]string{}
	for key, ids := range a.open {
		if len(ids) >= max(atLeast, 1) {
			out[key] = ids
			delete(a.open, key)
		}
	}
	return out
}
