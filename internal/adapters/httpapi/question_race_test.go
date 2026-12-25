// Race a two-answer send against another operation on its last question.
package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

func (d questionDesk) race(a, b *http.Request) [2]*httptest.ResponseRecorder {
	start := make(chan struct{})
	var done sync.WaitGroup
	out := [2]*httptest.ResponseRecorder{httptest.NewRecorder(), httptest.NewRecorder()}
	for i, r := range []*http.Request{a, b} {
		done.Go(func() { <-start; d.api.ServeHTTP(out[i], r) })
	}
	close(start)
	done.Wait()
	return out
}

func TestQuestionQueueCompetingClose(t *testing.T) {
	for _, other := range []string{"withdraw", "dismiss", "replace", "answer", "another send"} {
		t.Run(other, func(t *testing.T) {
			d := newQuestionDesk(t)
			p, first, last := d.pair(t)
			path := "threads/" + p.ThreadID + "/answers"
			body := questionFields{"send_id": "s_queued", "answers": []questionFields{{"question_id": first, "text": "Wide"}, {"question_id": last, "text": "Tall"}}}
			a := d.request(t, d.owner, path, body)
			var b *http.Request
			switch other {
			case "withdraw":
				b = d.request(t, d.agent, "questions/withdraw", questionFields{"ids": []string{last}})
			case "dismiss":
				b = d.request(t, d.owner, "questions/"+last+"/dismiss", questionFields{})
			case "replace":
				b = d.request(t, d.agent, "questions", spec.AskInput{PostID: p.PostID, Text: "Minimum height?", Replaces: last, RetryID: "replacement"})
			case "answer":
				b = d.request(t, d.owner, "questions/"+last+"/answer", spec.AnswerInput{Text: "Short"})
			case "another send":
				b = d.request(t, d.owner, path, questionFields{"send_id": "s_second", "answers": []questionFields{{"question_id": last, "text": "Short"}}})
			}
			out := d.race(a, b)
			won := out[0].Code < 300 && out[1].Code == http.StatusConflict
			lost := out[0].Code == http.StatusConflict && out[1].Code < 300
			if !won && !lost {
				t.Fatalf("send: %d %s, %s: %d %s", out[0].Code, out[0].Body, other, out[1].Code, out[1].Body)
			}
			d.checkClose(t, p.ThreadID, other, won)
		})
	}
}

func (d questionDesk) checkClose(t *testing.T, thread, other string, won bool) {
	t.Helper()
	v := d.view(t, thread)
	in := d.inbox(t)
	wantOpen := 1
	var want []string
	switch {
	case won:
		wantOpen, want = 0, []string{"Wide", "Tall"}
	case other == "answer" || other == "another send":
		want = []string{"Short"}
	case other == "replace":
		wantOpen = 2
	}
	if v.Thread.Open != wantOpen || len(v.Replies) != len(want) || len(in.Items) != len(want) {
		t.Fatalf("send won=%t: %d open, history %+v, inbox %+v; want %d open and %v", won, v.Thread.Open, v.Replies, in.Items, wantOpen, want)
	}
	for i, text := range want {
		if in.Items[i].Text != text || in.Items[i].Correction {
			t.Errorf("reply %d: %+v, want %s", i, in.Items[i], text)
		}
	}
}

func TestQuestionQueueSimultaneousRetries(t *testing.T) {
	d := newQuestionDesk(t)
	p, first, last := d.pair(t)
	path := "threads/" + p.ThreadID + "/answers"
	body := questionFields{"send_id": "s_retry_1", "answers": []questionFields{{"question_id": first, "text": "Wide"}, {"question_id": last, "text": "Tall"}}}
	out := d.race(d.request(t, d.owner, path, body), d.request(t, d.owner, path, body))
	var receipts [2]queueReceipt
	for i, w := range out {
		if w.Code >= 300 {
			t.Fatalf("attempt %d: %d %s", i, w.Code, w.Body)
		}
		if err := json.Unmarshal(w.Body.Bytes(), &receipts[i]); err != nil {
			t.Fatal(err)
		}
	}
	a, b := receipts[0], receipts[1]
	if a.Replayed == b.Replayed || len(a.Replies) != 2 || !reflect.DeepEqual(a.Replies, b.Replies) {
		t.Fatalf("receipts: %+v", receipts)
	}
	d.checkClose(t, p.ThreadID, "retry", true)
}
