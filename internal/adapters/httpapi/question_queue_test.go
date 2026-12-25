// A Send all receipt belongs to one press, not to the current state of the questions.
package httpapi_test

import (
	"reflect"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

type questionFields map[string]any

type queueReceipt struct {
	SendID  string `json:"send_id"`
	Replies []struct {
		ID       string `json:"reply"`
		Question string `json:"question_id"`
	} `json:"replies"`
	Open     int  `json:"open"`
	Replayed bool `json:"replayed"`
}

func (d questionDesk) pair(t *testing.T) (spec.ShowOutput, string, string) {
	t.Helper()
	var post spec.ShowOutput
	d.must(t, d.agent, "posts", spec.ShowInput{Title: "Design", RetryID: "v1", Attachments: []spec.Attachment{{Template: "note", Data: []byte(`{"body":"Pick the sizes"}`)}}}, &post)
	ask := func(text string) string {
		var q spec.AskOutput
		d.must(t, d.agent, "questions", spec.AskInput{PostID: post.PostID, Text: text, RetryID: text}, &q)
		return q.QuestionID
	}
	return post, ask("Width?"), ask("Height?")
}

func (d questionDesk) send(t *testing.T, thread string, body questionFields) queueReceipt {
	t.Helper()
	var got queueReceipt
	d.must(t, d.owner, "threads/"+thread+"/answers", body, &got)
	if got.SendID != body["send_id"] || len(got.Replies) == 0 {
		t.Fatalf("bad receipt: %+v", got)
	}
	return got
}

func TestQuestionQueueLostReceipt(t *testing.T) {
	d := newQuestionDesk(t)
	post, width, height := d.pair(t)
	answers := []questionFields{{"question_id": height, "text": "Tall"}, {"question_id": width, "text": "Wide"}}
	body := questionFields{"send_id": "s_design_1", "answers": answers}
	first := d.send(t, post.ThreadID, body)
	if first.Replayed || first.Open != 0 || len(first.Replies) != 2 || first.Replies[0].Question != height || first.Replies[1].Question != width {
		t.Fatalf("receipt: %+v", first)
	}
	in := d.inbox(t)
	checkQueuedReplies(t, in.Items, first, answers)
	// One answer reached the agent while the owner took back the other one.
	d.must(t, d.agent, "responses/ack", spec.AckInput{ReplyIDs: []string{in.Items[0].ID}}, nil)
	d.must(t, d.owner, "replies/"+in.Items[1].ID+"/take-back", questionFields{}, nil)
	before := d.seq(t)
	first.Replayed = true
	if retry := d.send(t, post.ThreadID, body); !reflect.DeepEqual(first, retry) {
		t.Errorf("retry changed receipt: %+v, want %+v", retry, first)
	}
	answers[1]["text"] = "Narrow"
	if code := d.call(t, d.owner, "threads/"+post.ThreadID+"/answers", body, nil); code != 409 {
		t.Errorf("different payload, same id: got %d", code)
	}
	v := d.view(t, post.ThreadID)
	d.withoutAnswer(t, width, "open")
	if v.Thread.Open != 1 || len(v.Replies) != 1 || v.Replies[0].ID != in.Items[0].ID || !v.Replies[0].Delivered {
		t.Errorf("retry changed state: %+v", v)
	}
	if got := d.inbox(t); len(got.Items) != 0 || d.seq(t) != before {
		t.Errorf("retry created work: %+v", got)
	}
}

func checkQueuedReplies(t *testing.T, in []spec.Response, first queueReceipt, answers []questionFields) {
	t.Helper()
	if len(in) != len(answers) {
		t.Fatalf("agent saw %d replies", len(in))
	}
	for i, r := range in {
		if r.ID == "" || r.ID != first.Replies[i].ID || r.QuestionID != answers[i]["question_id"] || r.Text != answers[i]["text"] || r.Correction {
			t.Fatalf("reply %d: %+v", i, r)
		}
	}
}

func TestQuestionQueueStaleLastItem(t *testing.T) {
	d := newQuestionDesk(t)
	post, width, height := d.pair(t)
	body := questionFields{"send_id": "s_pending_1",
		"comments": []questionFields{{"post_id": post.PostID, "kind": "note", "text": "For the poster"}},
		"answers":  []questionFields{{"question_id": width, "text": "Wide"}, {"question_id": height, "text": "Tall"}}}
	var changed spec.AskOutput
	d.must(t, d.agent, "questions", spec.AskInput{PostID: post.PostID, Replaces: height, Text: "Minimum height?", RetryID: "height-2"}, &changed)
	before := d.seq(t)
	if code := d.call(t, d.owner, "threads/"+post.ThreadID+"/answers", body, nil); code != 409 {
		t.Errorf("replaced question: got %d, want conflict", code)
	}
	if got := d.wait(t, height); got.Status != "replaced" || got.ReplacedBy != changed.QuestionID || got.Answer != nil {
		t.Errorf("original: %+v", got)
	}
	for _, id := range []string{width, changed.QuestionID} {
		d.withoutAnswer(t, id, "open")
	}
	v := d.view(t, post.ThreadID)
	if v.Thread.Open != 2 || len(v.Replies) != 0 || len(d.inbox(t).Items) != 0 || d.seq(t) != before {
		t.Fatalf("partial send: %+v", v)
	}
	body["answers"] = []questionFields{{"question_id": width, "text": "Wide"}}
	if got := d.send(t, post.ThreadID, body); got.Replayed || len(got.Replies) != 2 || got.Open != 1 {
		t.Errorf("failed send consumed its id: %+v", got)
	}
}
