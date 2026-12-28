// A retry or a replay of the event log must not turn a set into many pushes.
package httpapi_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
)

func (d questionDesk) events(t *testing.T, after int64) []eventlogdomain.Event {
	t.Helper()
	events, err := d.Store.Events().ListEvents(t.Context(), d.id, after, 500)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		for _, e := range events {
			if err := d.Notify.Handle(t.Context(), e); err != nil {
				t.Fatal(err)
			}
		}
	}
	return events
}

func TestQuestionNoticeOncePerPost(t *testing.T) {
	for _, tc := range []struct {
		name          string
		review, muted bool
		kind          string
	}{
		{"questions", false, false, notifydomain.KindQuestion},
		{"with review", true, false, notifydomain.KindReview},
		{"muted", false, true, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := newQuestionDesk(t)
			device := notify.DeviceInput{Provider: "webpush", Token: json.RawMessage(`{"endpoint":"https://push.test/one"}`)}
			if _, err := d.Notify.Register(t.Context(), d.id, "", device); err != nil {
				t.Fatal(err)
			}
			settings := notifydomain.DefaultPreferences()
			settings.Question, settings.Review = !tc.muted, !tc.muted
			if _, err := d.Notify.SaveSettings(t.Context(), d.id, settings); err != nil {
				t.Fatal(err)
			}
			before := d.seq(t)
			body := setPost(recommendedItems(60))
			body["review"] = tc.review
			p := d.postSet(t, body)
			if retry := d.postSet(t, body); retry.PostID != p.PostID || retry.QuestionID != p.QuestionID || !slices.Equal(retry.IDs, p.IDs) {
				t.Fatal("retry changed question ids or order")
			}
			checkQuestionEvents(t, d.events(t, before), p)
			got := d.Push.Messages()
			if tc.muted {
				if len(got) != 0 {
					t.Errorf("muted post sent %d notices", len(got))
				}
				return
			}
			checkQuestionNotice(t, got, p.ThreadID, tc.kind)
			before = d.seq(t)
			d.must(t, d.agent, "questions/withdraw", questionFields{"ids": []string{p.PostID}}, nil)
			d.events(t, before)
			if len(d.Push.Messages()) != 1 {
				t.Error("withdrawal sent another push")
			}
		})
	}
}

func checkQuestionEvents(t *testing.T, events []eventlogdomain.Event, p postedSet) {
	t.Helper()
	var asks, posts []string
	for _, ev := range events {
		switch ev.Kind {
		case spec.EventQuestionAsked:
			asks = append(asks, ev.RefID)
		case spec.EventPostAdded:
			posts = append(posts, ev.RefID)
		}
	}
	if len(asks) != 1 || (p.QuestionID == "" && asks[0] != p.IDs[0]) || !slices.Equal(posts, []string{p.PostID}) {
		t.Errorf("post events %v, ask events %v", posts, asks)
	}
}

func checkQuestionNotice(t *testing.T, got []notify.Message, thread, kind string) {
	t.Helper()
	if len(got) != 1 {
		t.Fatalf("got %d notices, want one", len(got))
	}
	m := got[0]
	if m.Kind != kind || m.ThreadID != thread || m.Badge != 1 || !m.Titled || strings.Contains(m.Title+m.Body, "Private") {
		t.Errorf("a notice that names who asks and no title: %+v", m)
	}
	if kind == notifydomain.KindQuestion && !strings.Contains(m.Title+" "+m.Body, "60 questions") {
		t.Errorf("missing count: %+v", m)
	}
}

func TestQuestionNoticeInvalidLastProposalRollsBackPost(t *testing.T) {
	d := newQuestionDesk(t)
	items := recommendedItems(60)
	items[59]["proposal"] = "Publish all the notes"
	before := d.seq(t)
	if code := d.call(t, d.agent, "posts", setPost(items), nil); code != 400 {
		t.Errorf("proposal among recommended choices: got %d, want invalid", code)
	}
	var list spec.ThreadList
	d.must(t, d.owner, "threads", nil, &list)
	if len(list.Threads) != 0 || d.seq(t) != before {
		t.Fatalf("invalid set left work or notification events: %+v", list)
	}
}
