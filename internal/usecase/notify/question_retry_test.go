package notify_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
)

func TestQuestionRetriesAfterRestartOnlyWhileOpen(t *testing.T) {
	for _, answer := range []bool{false, true} {
		e, owner, a := setup(t)
		sub := e.Bus.Subscribe(100)
		defer sub.Close()
		e.Push.Fail = errors.New("503")
		q, err := e.Library.Ask(ctx, a, library.AskInput{Title: "Plan", Text: "Ship?", Waiting: true, RetryID: "ask"})
		noErr(t, err)
		drain(t, e, sub)
		if answer {
			_, err = e.Library.Answer(ctx, owner, q.QuestionID, library.AnswerInput{Text: "yes"})
			noErr(t, err)
		}
		e.Push.Fail = nil
		svc := notify.NewService(notify.Deps{Repo: e.Store.Notify(), Clock: e.Clock, Describe: e.Library, Counter: e.Library, Senders: []notify.Sender{e.Push}, Log: slog.New(slog.DiscardHandler)})
		for range 6 {
			e.Clock.Advance(time.Minute)
			noErr(t, svc.Tick(ctx))
		}
		if n := len(e.Push.Messages()); answer && n != 0 || !answer && n != 1 {
			t.Errorf("answered=%v: %d deliveries after recovery", answer, n)
		}
	}
}

type flakyPhones struct {
	mu    sync.Mutex
	calls map[string]int
}

func (*flakyPhones) Provider() string { return notify.ProviderWebPush }
func (f *flakyPhones) Send(_ context.Context, token json.RawMessage, _ notify.Message) (notify.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := string(token)
	f.calls[key]++
	switch key {
	case `"unknown"`:
		return notify.Result{}, notify.ErrDeliveryUnknown
	case `"down"`:
		return notify.Result{}, errors.New("503")
	case `"back"`:
		if f.calls[key] < 3 {
			return notify.Result{}, errors.New("503")
		}
	}
	return notify.Result{}, nil
}
func TestQuestionRetriesOnlyRefusedDevices(t *testing.T) {
	e, owner, a := setup(t)
	sub := e.Bus.Subscribe(100)
	defer sub.Close()
	push := &flakyPhones{calls: map[string]int{}}
	svc := notify.NewService(notify.Deps{Repo: e.Store.Notify(), Clock: e.Clock, Describe: e.Library, Counter: e.Library, Senders: []notify.Sender{push}, Log: slog.New(slog.DiscardHandler)})
	for _, token := range []string{`"unknown"`, `"down"`, `"back"`} {
		_, err := svc.Register(ctx, owner, "", notify.DeviceInput{Provider: push.Provider(), Token: json.RawMessage(token)})
		noErr(t, err)
	}
	_, err := e.Library.Ask(ctx, a, library.AskInput{Title: "Plan", Text: "Ship?", Waiting: true, RetryID: "ask"})
	noErr(t, err)
	for len(sub.C) > 0 {
		noErr(t, svc.Handle(ctx, <-sub.C))
	}
	for range 6 {
		e.Clock.Advance(time.Minute)
		noErr(t, svc.Tick(ctx))
	}
	for token, want := range map[string]int{`{"endpoint":"https://push.test/1"}`: 1, `"unknown"`: 1, `"down"`: 4, `"back"`: 3} {
		if got := push.calls[token]; got != want {
			t.Errorf("%s: %d attempts, want %d", token, got, want)
		}
	}
}
