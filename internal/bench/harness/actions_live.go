package harness

import (
	"context"
	"fmt"
	"time"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// parkDelay lets a wait request reach the server and subscribe before the
// owner answers, so the measurement is the wake-up path and not a race.
const parkDelay = 10 * time.Millisecond

// liveActions are measured end to end across two clients: how long until the
// other side sees a change.
func liveActions() []Action {
	return []Action{
		{Name: "answer-to-wait", Endpoint: "wait", Measure: answerToWait},
		{Name: "post-to-stream", Endpoint: "events-stream", Measure: postToStream,
			KnownIssue: "https://github.com/mutex-solutions/cadenza/issues/27"},
	}
}

// answerToWait is an agent blocked in `cadenza wait` while the owner answers:
// the time from the owner sending the answer to the agent having it.
func answerToWait(ctx context.Context, w *World, i int) (time.Duration, error) {
	var q spec.AskOutput
	if _, err := w.c.Do(ctx, Call{Method: "POST", Path: "/v1/questions", Token: w.probe.key, Body: w.askInput(w.fixtureFor(i).id)}, &q); err != nil {
		return 0, err
	}
	done := make(chan error, 1)
	go func() {
		var out spec.WaitOutput
		_, err := w.c.Do(ctx, Call{Method: "GET", Path: "/v1/questions/" + q.QuestionID + "/wait?timeout=30", Token: w.probe.key}, &out)
		if err == nil && out.Status != spec.QuestionAnswered {
			err = fmt.Errorf("wait returned %q", out.Status)
		}
		done <- err
	}()
	time.Sleep(parkDelay)
	began := time.Now()
	call := Call{Method: "POST", Path: "/v1/questions/" + q.QuestionID + "/answer", Token: w.owner, Body: spec.AnswerInput{Choice: "a"}}
	if _, err := w.c.Do(ctx, call, nil); err != nil {
		return 0, err
	}
	err := <-done
	return time.Since(began), err
}

// postToStream is an agent posting while the owner's app listens on the live
// stream: the time from the post being sent to the app seeing it.
func postToStream(ctx context.Context, w *World, i int) (time.Duration, error) {
	s, err := w.stream(ctx)
	if err != nil {
		return 0, err
	}
	f := w.fixtureFor(i)
	began := time.Now()
	var out spec.ShowOutput
	if _, err := w.c.Do(ctx, Call{Method: "POST", Path: "/v1/posts", Token: w.probe.key, Body: w.postInput("Live round", f.id)}, &out); err != nil {
		return 0, err
	}
	seen, err := s.await(ctx, out.PostID)
	if err != nil {
		return 0, err
	}
	return seen.Sub(began), nil
}

// stream opens the owner's live stream once per world.
func (w *World) stream(ctx context.Context) (*watcher, error) {
	if w.watch != nil {
		return w.watch, nil
	}
	s, err := watch(ctx, w.c.base, w.owner)
	if err != nil {
		return nil, err
	}
	w.watch = s
	return s, nil
}

// Close stops the world's live stream, if it opened one.
func (w *World) Close() {
	if w.watch != nil {
		w.watch.close()
		w.watch = nil
	}
}
