// An item is identified by the question seen, not a position or a reusable proposal key.
package httpapi_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

type postedSet struct {
	spec.ShowOutput
	IDs []string `json:"questions"`
}

func setPost(items []questionFields) questionFields {
	return questionFields{"title": "Private design", "retry_id": "round1", "questions": items,
		"attachments": []spec.Attachment{{Template: "note", Data: []byte(`{"body":"Design notes"}`)}}}
}

func (d questionDesk) postSet(t *testing.T, body questionFields) postedSet {
	t.Helper()
	var post postedSet
	d.must(t, d.agent, "posts", body, &post)
	items := body["questions"].([]questionFields)
	if len(post.IDs) != len(items) || post.PostID == "" || post.ThreadID == "" {
		t.Fatalf("posted %d questions: %+v", len(items), post)
	}
	seen := map[string]bool{"": true, post.QuestionID: true}
	for _, id := range post.IDs {
		if seen[id] {
			t.Fatalf("missing or repeated question id %q", id)
		}
		seen[id] = true
	}
	return post
}

type itemReply struct {
	spec.Response
	Decision string `json:"decision"`
	Key      string `json:"key"`
	Skipped  bool   `json:"skipped"`
	SendID   string `json:"send_id"`
}

func (d questionDesk) replies(t *testing.T) []itemReply {
	t.Helper()
	var out struct {
		Items []itemReply `json:"items"`
	}
	d.must(t, d.agent, "responses", nil, &out)
	return out.Items
}

func TestQuestionPostChangedProposalStaysOpen(t *testing.T) {
	d := newQuestionDesk(t)
	item := questionFields{"key": "history", "text": "Retention?", "proposal": "Keep 90 days"}
	body := setPost([]questionFields{item})
	old := d.postSet(t, body)
	if seen := d.view(t, old.ThreadID); len(seen.Questions) != 1 || !strings.Contains(seen.Questions[0].TextHTML, "Keep 90 days") {
		t.Fatalf("first proposal: %+v", seen.Questions)
	}
	item["proposal"] = "Keep 7 days"
	body["thread_id"], body["retry_id"] = old.ThreadID, "round2"
	newer := d.postSet(t, body)
	if newer.ThreadID != old.ThreadID || newer.PostID == old.PostID || newer.IDs[0] == old.IDs[0] {
		t.Fatalf("versions: %+v then %+v", old, newer)
	}
	d.send(t, old.ThreadID, questionFields{"send_id": "s_first_view", "answers": []questionFields{{"question_id": old.IDs[0], "decision": "approve"}}})
	in := d.replies(t)
	if len(in) != 1 || in[0].PostID != old.PostID || in[0].QuestionID != old.IDs[0] || in[0].Key != "history" || in[0].Decision != "approve" {
		t.Fatalf("approval: %+v", in)
	}
	d.withoutAnswer(t, newer.IDs[0], "open")
	checkProposalHistory(t, d.view(t, old.ThreadID), old, newer)
}

func checkProposalHistory(t *testing.T, v spec.ThreadView, old, newer postedSet) {
	t.Helper()
	if v.Thread.Open != 1 || v.Thread.Status == spec.ThreadApproved || len(v.Questions) != 2 {
		t.Fatalf("summary: %+v", v.Thread)
	}
	want := map[string]string{old.IDs[0]: "Keep 90 days", newer.IDs[0]: "Keep 7 days"}
	for _, q := range v.Questions {
		if text, ok := want[q.ID]; !ok || !strings.Contains(q.TextHTML, text) {
			t.Errorf("old app cannot see the exact proposal: %+v", q)
		}
		delete(want, q.ID)
	}
}

func TestQuestionPostOldAppAnswersProposalInWords(t *testing.T) {
	d := newQuestionDesk(t)
	p := d.postSet(t, setPost([]questionFields{{"text": "Plan?", "proposal": "Switch on Friday", "key": "day"},
		{"text": "Time?", "choices": []string{"Morning", "Noon"}, "recommend": "Noon"}}))
	v := d.view(t, p.ThreadID)
	if len(v.Questions) != 2 || !strings.Contains(v.Questions[0].TextHTML, "Switch on Friday") || !strings.Contains(v.Questions[1].TextHTML, "Noon") {
		t.Fatalf("legacy cards: %+v", v.Questions)
	}
	for i, q := range v.Questions {
		checkLegacyCard(t, q, p.PostID, p.IDs[i])
	}
	d.must(t, d.owner, "questions/"+p.IDs[0]+"/answer", map[string]string{"text": "Not on Friday"}, nil)
	in := d.replies(t)
	if len(in) != 1 || in[0].Text != "Not on Friday" || in[0].Decision != "" || in[0].Skipped || in[0].Key != "day" || in[0].Verdict != "" {
		t.Fatalf("old answer changed meaning: %+v", in)
	}
	d.checkPickup(t, p.IDs[0], in[0].ID)
	d.withoutAnswer(t, p.IDs[1], "open")
}

func checkLegacyCard(t *testing.T, q spec.QuestionView, post, id string) {
	t.Helper()
	if q.ID != id || q.PostID != post || q.Review || q.Status != "open" {
		t.Fatalf("old app cannot answer: %+v", q)
	}
}

func recommendedItems(n int) []questionFields {
	items := make([]questionFields, n)
	for i := range items {
		items[i] = questionFields{"key": fmt.Sprintf("size%d", i), "text": fmt.Sprintf("Private size %d?", i), "choices": []string{"Small", "Large"}, "recommend": "Small"}
	}
	return items
}

func TestQuestionPostReviewLeavesOneOfSixtyUndecided(t *testing.T) {
	const hidden = 46
	d := newQuestionDesk(t)
	items := recommendedItems(60)
	items[hidden] = questionFields{"text": "One more setting?", "key": "retention", "proposal": "Discard all older copies"}
	body := setPost(items)
	body["review"] = true
	p := d.postSet(t, body)
	if p.QuestionID == "" {
		t.Fatal("no separate review")
	}
	var picks []questionFields
	for i, id := range p.IDs {
		if i != hidden {
			picks = append(picks, questionFields{"question_id": id, "choice": "Small"})
		}
	}
	review := questionFields{"post_id": p.PostID, "question_id": p.QuestionID, "verdict": "approve"}
	receipt := d.send(t, p.ThreadID, questionFields{"send_id": "s_review_1", "answers": picks, "review": review})
	if receipt.Open != 1 || len(receipt.Replies) != 60 {
		t.Errorf("receipt: %+v", receipt)
	}
	v := d.view(t, p.ThreadID)
	if v.Thread.Open != 1 || len(v.Questions) != 61 {
		t.Fatalf("open count: %+v, cards: %d", v.Thread, len(v.Questions))
	}
	var open []spec.QuestionView
	for _, q := range v.Questions {
		if q.Status == "open" {
			open = append(open, q)
		}
	}
	if len(open) != 1 || open[0].ID != p.IDs[hidden] || !strings.Contains(open[0].TextHTML, "Discard all older copies") {
		t.Errorf("undecided proposal: %+v", open)
	}
	d.withoutAnswer(t, p.IDs[hidden], "open")
	checkPicksAndReview(t, d.replies(t), p, picks)
}

func checkPicksAndReview(t *testing.T, in []itemReply, p postedSet, picks []questionFields) {
	t.Helper()
	if len(in) != 60 || in[59].QuestionID != p.QuestionID || in[59].Verdict != "approve" {
		t.Fatalf("expected 59 answers and a review, got %d replies", len(in))
	}
	for i, r := range in[:59] {
		if r.QuestionID != picks[i]["question_id"] || r.Choice != "Small" || r.Verdict != "" || r.Decision != "" {
			t.Fatalf("pick %d: %+v", i, r)
		}
	}
}
