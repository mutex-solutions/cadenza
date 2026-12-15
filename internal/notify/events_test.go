package notify_test

import (
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/eventlog"
	"github.com/mutex-solutions/cadenza/internal/notify"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestSettingsRoundTripAndDefaults(t *testing.T) {
	e, owner, _ := setup(t)
	got, err := e.Notify.Settings(ctx, owner)
	if err != nil || got != notify.DefaultSettings() {
		t.Fatalf("defaults before anything is saved: %+v %v", got, err)
	}
	in := notify.DefaultSettings()
	in.Question, in.PrivateTitles, in.Quiet = false, false, spec.QuietHours{On: true, Start: "23:00", End: "06:30", TimeZone: "Europe/Berlin"}
	if _, err := e.Notify.SaveSettings(ctx, owner, in); err != nil {
		t.Fatal(err)
	}
	if got, _ = e.Notify.Settings(ctx, owner); got != in {
		t.Fatalf("saved %+v, read %+v", in, got)
	}
	in.Quiet.End = "23:00"
	if _, err := e.Notify.SaveSettings(ctx, owner, in); err == nil {
		t.Fatal("invalid quiet hours saved")
	}
}

func TestPrivateTitlesKeepAgentTextOffTheLockScreen(t *testing.T) {
	for _, private := range []bool{true, false} {
		e, owner, a := setup(t)
		set := notify.DefaultSettings()
		set.PrivateTitles = private
		if _, err := e.Notify.SaveSettings(ctx, owner, set); err != nil {
			t.Fatal(err)
		}
		sub := e.Bus.Subscribe(20)
		if _, err := e.Library.Ask(ctx, a, spec.AskInput{Title: "Secret plan", Text: "q?", Notify: "launch codes?", RetryID: "q1"}); err != nil {
			t.Fatal(err)
		}
		drain(t, e, sub)
		sub.Close()
		m := e.Push.Messages()[0]
		shown := strings.Contains(m.Title+m.Body, "launch codes")
		if shown == private {
			t.Fatalf("private titles %v: %+v", private, m)
		}
	}
}

func TestEachEventNotifiesOnce(t *testing.T) {
	e, _, a := setup(t)
	sub := e.Bus.Subscribe(20)
	defer sub.Close()
	if _, err := e.Library.Ask(ctx, a, spec.AskInput{Title: "T", Text: "q?", RetryID: "q1"}); err != nil {
		t.Fatal(err)
	}
	var events []eventlog.Event
	for len(sub.C) > 0 {
		events = append(events, <-sub.C)
	}
	for range 3 { // delivered again, as after a reconnect or a replay
		for _, ev := range events {
			if err := e.Notify.Handle(ctx, ev); err != nil {
				t.Fatal(err)
			}
		}
	}
	if n := len(e.Push.Messages()); n != 1 {
		t.Fatalf("one question, one notification; got %d", n)
	}
}

func TestKindsTurnedOffDoNotNotify(t *testing.T) {
	e, owner, a := setup(t)
	set := notify.DefaultSettings()
	set.Question = false
	if _, err := e.Notify.SaveSettings(ctx, owner, set); err != nil {
		t.Fatal(err)
	}
	sub := e.Bus.Subscribe(20)
	defer sub.Close()
	if _, err := e.Library.Ask(ctx, a, spec.AskInput{Title: "T", Text: "q?", RetryID: "q1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Library.Ask(ctx, a, spec.AskInput{Title: "T", Text: "ok?", Review: true, RetryID: "q2"}); err != nil {
		t.Fatal(err)
	}
	drain(t, e, sub)
	msgs := e.Push.Messages()
	if len(msgs) != 1 || msgs[0].Kind != spec.NotifyReview {
		t.Fatalf("questions are off, reviews are on: %+v", msgs)
	}
}

func TestQuietHoursHoldThenSummarizeOnce(t *testing.T) {
	e, owner, a := setup(t)
	set := notify.DefaultSettings()
	set.Quiet = spec.QuietHours{On: true, Start: "08:00", End: "10:00", TimeZone: "UTC"} // the clock starts at 09:00 UTC
	if _, err := e.Notify.SaveSettings(ctx, owner, set); err != nil {
		t.Fatal(err)
	}
	sub := e.Bus.Subscribe(20)
	defer sub.Close()
	for i, text := range []string{"one?", "two?"} {
		if _, err := e.Library.Ask(ctx, a, spec.AskInput{Title: "T", Text: text, RetryID: "q" + string(rune('1'+i))}); err != nil {
			t.Fatal(err)
		}
	}
	drain(t, e, sub)
	if err := e.Notify.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(e.Push.Messages()); n != 0 {
		t.Fatalf("quiet hours hold everything back, got %d", n)
	}
	e.Clock.Advance(time.Hour) // 10:00: quiet hours are over
	for range 2 {
		if err := e.Notify.Tick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	msgs := e.Push.Messages()
	if len(msgs) != 1 || msgs[0].Kind != spec.NotifySummary || msgs[0].Body != "2 notifications are waiting in Cadenza." {
		t.Fatalf("one summary when quiet hours end: %+v", msgs)
	}
	log, _ := e.Notify.Log(ctx, owner)
	statuses := map[string]int{}
	for _, it := range log.Items {
		statuses[it.Status]++
	}
	if statuses[notify.StatusSummarized] != 2 || statuses[notify.StatusSent] != 1 {
		t.Fatalf("log %+v", statuses)
	}
}

func TestNewSignInNotifies(t *testing.T) {
	e, _, _ := setup(t)
	sub := e.Bus.Subscribe(20)
	defer sub.Close()
	if _, err := e.Access.Login(ctx, "correct horse battery"); err != nil {
		t.Fatal(err)
	}
	drain(t, e, sub)
	msgs := e.Push.Messages()
	if len(msgs) != 1 || msgs[0].Kind != spec.NotifyDevice || msgs[0].URL != "/settings" {
		t.Fatalf("a new sign-in notifies: %+v", msgs)
	}
}
