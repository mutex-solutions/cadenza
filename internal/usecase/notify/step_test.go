package notify_test

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func TestOneAgentStepRingsOnce(t *testing.T) {
	for _, step := range []string{"ask", "review", "done", "post"} {
		t.Run(step, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				e, _, a := setup(t)
				run, stop := context.WithCancel(t.Context())
				defer stop()
				go e.Notify.Run(run, e.Bus, nil)
				synctest.Wait()
				p, err := e.Library.Show(ctx, a, library.ShowInput{Title: "Plan", RetryID: "post", Attachments: []library.AttachmentInput{file(t, e, a)}})
				noErr(t, err)
				synctest.Wait()
				if n := len(e.Push.Messages()); n != 0 {
					t.Errorf("post did not wait: %d immediate sends", n)
				}
				switch step {
				case "done":
					_, err = e.Library.Done(ctx, a, p.ThreadID, "ready")
				case "ask", "review":
					_, err = e.Library.Ask(ctx, a, library.AskInput{ThreadID: p.ThreadID, PostID: p.PostID, Text: "Ship?", Review: step == "review", RetryID: "ask"})
				}
				noErr(t, err)
				synctest.Wait()
				if step != "post" && len(e.Push.Messages()) != 1 {
					t.Errorf("post then %s: %d immediate sends, want 1", step, len(e.Push.Messages()))
				}
				e.Clock.Advance(5 * time.Second)
				<-time.After(5 * time.Second)
				synctest.Wait()
				if n := len(e.Push.Messages()); n != 1 {
					t.Errorf("%d total sends, want 1", n)
				}
			})
		})
	}
}

func TestPostStillDueAfterRestart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e, _, a := setup(t)
		run, stop := context.WithCancel(t.Context())
		defer stop()
		done := make(chan struct{})
		go func() { e.Notify.Run(run, e.Bus, e.Store.Settings()); close(done) }()
		synctest.Wait()
		_, err := e.Library.Show(ctx, a, library.ShowInput{Title: "Plan", RetryID: "one", Attachments: []library.AttachmentInput{file(t, e, a)}})
		noErr(t, err)
		synctest.Wait()
		stop()
		<-done
		if n := len(e.Push.Messages()); n != 0 {
			t.Fatalf("%d posts sent before the grace ended", n)
		}
		e.Clock.Advance(5 * time.Second)
		again, finish := context.WithCancel(t.Context())
		defer finish()
		go e.Notify.Run(again, e.Bus, e.Store.Settings())
		synctest.Wait()
		if n := len(e.Push.Messages()); n != 1 {
			t.Fatalf("%d posts sent on restart, want one", n)
		}
	})
}
