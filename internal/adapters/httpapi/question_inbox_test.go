// The agent must see a whole send in order, even across the usual inbox page boundary.
package httpapi_test

import (
	"fmt"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestQuestionQueueReviewDoesNotFallOffInboxPage(t *testing.T) {
	d := newQuestionDesk(t)
	body := setPost(recommendedItems(100))
	body["review"] = true
	p := d.postSet(t, body)
	var answers, comments []questionFields
	for i, id := range p.IDs {
		answers = append(answers, questionFields{"question_id": id, "choice": "Large"})
		comments = append(comments, questionFields{"post_id": p.PostID, "kind": "note", "text": fmt.Sprintf("Margin %d", i)})
	}
	review := questionFields{"question_id": p.QuestionID, "post_id": p.PostID, "verdict": "request_changes", "text": "See the margins"}
	receipt := d.send(t, p.ThreadID, questionFields{"send_id": "s_one_press", "comments": comments, "answers": answers, "review": review})
	want := len(comments) + len(answers) + 1
	if len(receipt.Replies) != want || receipt.Open != 0 {
		t.Fatalf("receipt: %d replies and %d open, want %d and 0", len(receipt.Replies), receipt.Open, want)
	}
	got := d.replies(t)
	if len(got) != want {
		t.Fatalf("one inbox read returned %d of %d replies; the verdict belongs with the comments", len(got), want)
	}
	checkInboxOrder(t, got, receipt, p, comments)
	in := d.inbox(t)
	d.must(t, d.agent, "responses/ack", spec.AckInput{Cursor: in.Cursor}, nil)
	if extra := d.inbox(t); len(extra.Items) != 0 {
		t.Errorf("%d replies after pickup", len(extra.Items))
	}
}

func checkInboxOrder(t *testing.T, got []itemReply, receipt queueReceipt, p postedSet, comments []questionFields) {
	t.Helper()
	for i, r := range got {
		if r.SendID != receipt.SendID || r.ID != receipt.Replies[i].ID {
			t.Fatalf("inbox item %d does not match receipt: %+v", i, r)
		}
		switch {
		case i < len(comments):
			if r.Text != comments[i]["text"] || r.Kind != "note" {
				t.Fatalf("comment %d: %+v", i, r)
			}
		case i < len(got)-1:
			if r.QuestionID != p.IDs[i-len(comments)] || r.Choice != "Large" {
				t.Fatalf("answer %d: %+v", i, r)
			}
		default:
			if r.QuestionID != p.QuestionID || r.Verdict != "request_changes" {
				t.Fatalf("last reply: %+v", r)
			}
		}
	}
}

type itemResult struct {
	Question, Key, Status string
	N                     int
	Answer                *itemReply
}

func TestQuestionPostSkippedAndOpenAreNotApprovals(t *testing.T) {
	d := newQuestionDesk(t)
	items := []questionFields{{"key": "day", "text": "Day?", "proposal": "Friday"}, {"key": "time", "text": "Time?", "proposal": "Noon"}, {"key": "place", "text": "Where?", "proposal": "Office"}}
	p := d.postSet(t, setPost(items))
	answers := []questionFields{{"question_id": p.IDs[0], "decision": "approve"}, {"question_id": p.IDs[1], "skip": true}}
	d.send(t, p.ThreadID, questionFields{"send_id": "s_partial", "answers": answers})
	var out struct {
		Status string
		Open   int
		Items  []itemResult
	}
	d.must(t, d.agent, "posts/"+p.PostID+"/answers?timeout=0", nil, &out)
	if out.Status != "open" || out.Open != 1 || len(out.Items) != 3 {
		t.Fatalf("partial results: %+v", out)
	}
	for i, r := range out.Items {
		if r.Question != p.IDs[i] || r.Key != items[i]["key"] || r.N != i+1 {
			t.Fatalf("item %d: %+v", i, r)
		}
	}
	checkPartialResults(t, out.Items)
	got := d.replies(t)
	if len(got) != 2 || got[0].Decision != "approve" || got[1].Decision != "" || !got[1].Skipped {
		t.Errorf("inbox disagrees: %+v", got)
	}
}

func checkPartialResults(t *testing.T, items []itemResult) {
	t.Helper()
	approved, skipped, pending := items[0], items[1], items[2]
	if approved.Status != "answered" || approved.Answer == nil || approved.Answer.Decision != "approve" || approved.Answer.Skipped {
		t.Errorf("approval: %+v", approved.Answer)
	}
	if skipped.Status != "answered" || skipped.Answer == nil || !skipped.Answer.Skipped || skipped.Answer.Decision != "" || skipped.Answer.Verdict != "" {
		t.Errorf("skip: %+v", skipped.Answer)
	}
	if pending.Status != "open" || pending.Answer != nil {
		t.Errorf("unanswered: %+v", pending)
	}
}
