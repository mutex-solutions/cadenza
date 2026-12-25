package library_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// manyQuestions are n questions of every kind a post can send.
func manyQuestions(n int) []library.PostQuestion {
	qs := make([]library.PostQuestion, n)
	for i := range qs {
		q := library.PostQuestion{Key: fmt.Sprintf("d%02d", i+1), Group: "Checkout", Text: fmt.Sprintf("Decision %d?", i+1)}
		switch i % 3 {
		case 0:
			q.Choices, q.Recommend, q.Reason, q.At = []string{"A", "B"}, "B", "B is cheaper", "changes"
		case 1:
			q.Proposal, q.Reason = fmt.Sprintf("Rename step %d", i+1), "Shorter"
		}
		qs[i] = q
	}
	return qs
}

func (f *fixture) postAsking(t *testing.T, retryID string, qs []library.PostQuestion) library.ShowOutput {
	t.Helper()
	out, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Checkout plan", RetryID: retryID,
		Attachments: []library.AttachmentInput{f.uiChange(t)}, Questions: qs})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Sixty questions go with one post: stored in the order sent, each with its
// place, key and advice, announced by one event, and the same again on retry.
func TestPostCarriesSixtyQuestions(t *testing.T) {
	f := setup(t)
	sub := f.Bus.Subscribe(200)
	defer sub.Close()
	qs := manyQuestions(60)
	out := f.postAsking(t, "r1", qs)
	if len(out.QuestionIDs) != 60 || out.QuestionID != "" || len(out.Warnings) != 0 {
		t.Fatalf("output %+v", out)
	}
	asked := 0
	for len(sub.C) > 0 {
		if e := <-sub.C; e.Kind == eventlogdomain.EventQuestionAsked {
			asked++
			if e.RefID != out.QuestionIDs[0] {
				t.Errorf("the one event names %s, want the first question", e.RefID)
			}
		}
	}
	if asked != 1 {
		t.Fatalf("%d question.asked events for one post, want 1", asked)
	}
	v := f.thread(t, out.ThreadID)
	if len(v.Questions) != 60 || v.Thread.Open != 60 {
		t.Fatalf("%d questions, %d open", len(v.Questions), v.Thread.Open)
	}
	wantInOrder(t, v, out, qs)
	wantEachKind(t, v)
	again := f.postAsking(t, "r1", qs)
	if !reflect.DeepEqual(again, out) {
		t.Fatalf("the retry returned %+v, want %+v", again, out)
	}
	if v := f.thread(t, out.ThreadID); len(v.Questions) != 60 || len(v.Posts) != 1 {
		t.Fatalf("the retry added something: %d questions, %d posts", len(v.Questions), len(v.Posts))
	}
}

// wantInOrder fails unless the questions read as they were sent.
func wantInOrder(t *testing.T, v library.ThreadView, out library.ShowOutput, qs []library.PostQuestion) {
	t.Helper()
	for i, q := range v.Questions {
		if q.ID != out.QuestionIDs[i] || q.N != i+1 || q.Key != qs[i].Key || q.Group != "Checkout" || q.PostID != out.PostID || q.Status != librarydomain.QuestionOpen {
			t.Fatalf("question %d: %+v", i+1, q)
		}
	}
}

// wantEachKind checks the first three: a choice with advice, a proposal and
// a plain question.
func wantEachKind(t *testing.T, v library.ThreadView) {
	t.Helper()
	first, second, third := v.Questions[0], v.Questions[1], v.Questions[2]
	if first.At == nil || first.At.Block != "changes" || first.Recommend != "B" || first.Reason != "B is cheaper" ||
		first.AskHTML != "<p>Decision 1?</p>" || !strings.Contains(first.TextHTML, "Recommended: B · B is cheaper") {
		t.Errorf("a choice question with advice: %+v", first)
	}
	if second.ProposalHTML != "<p>Rename step 2</p>" || second.AskHTML != "<p>Decision 2?</p>" ||
		second.TextHTML != "<p>Decision 2?</p><p>Rename step 2</p><p>Shorter</p>" || len(second.Choices) != 0 {
		t.Errorf("a proposal: %+v", second)
	}
	if third.TextHTML != "<p>Decision 3?</p>" || third.AskHTML != "" || third.At != nil {
		t.Errorf("a plain question: %+v", third)
	}
}

func TestPostQuestionLimitAndChecks(t *testing.T) {
	f := setup(t)
	if out := f.postAsking(t, "full", manyQuestions(library.MaxPostQuestions)); len(out.QuestionIDs) != library.MaxPostQuestions {
		t.Fatalf("%d questions stored, want %d", len(out.QuestionIDs), library.MaxPostQuestions)
	}
	bad := func(change func(qs []library.PostQuestion) []library.PostQuestion) error {
		qs := change(manyQuestions(3))
		_, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "x", RetryID: kernel.NewID("r"),
			Attachments: []library.AttachmentInput{f.uiChange(t)}, Questions: qs})
		return err
	}
	cases := map[string]struct {
		change func(qs []library.PostQuestion) []library.PostQuestion
		want   string
	}{
		"too many": {func([]library.PostQuestion) []library.PostQuestion {
			return manyQuestions(library.MaxPostQuestions + 1)
		}, "at most 100 questions, got 101"},
		"empty text":      {func(qs []library.PostQuestion) []library.PostQuestion { qs[1].Text = " "; return qs }, "question 2: "},
		"key twice":       {func(qs []library.PostQuestion) []library.PostQuestion { qs[2].Key = qs[0].Key; return qs }, `question 3: key "d01" is used twice`},
		"bad key":         {func(qs []library.PostQuestion) []library.PostQuestion { qs[0].Key = "a b"; return qs }, "question 1: key"},
		"recommend":       {func(qs []library.PostQuestion) []library.PostQuestion { qs[0].Recommend = "C"; return qs }, `question 1: recommend "C" is not one of its choices`},
		"proposal+pick":   {func(qs []library.PostQuestion) []library.PostQuestion { qs[1].Choices = []string{"A"}; return qs }, "question 2: a proposal is approved, changed or rejected"},
		"reason alone":    {func(qs []library.PostQuestion) []library.PostQuestion { qs[2].Reason = "because"; return qs }, "question 3: a reason needs recommend or proposal"},
		"recommend alone": {func(qs []library.PostQuestion) []library.PostQuestion { qs[2].Recommend = "A"; return qs }, "question 3: recommend needs choices"},
		"choice twice":    {func(qs []library.PostQuestion) []library.PostQuestion { qs[0].Choices = []string{"B", "B"}; return qs }, `question 1: choice "B" is listed twice`},
		"reason too long": {func(qs []library.PostQuestion) []library.PostQuestion {
			qs[0].Reason = strings.Repeat("x", library.MaxReason+1)
			return qs
		}, "question 1: "},
	}
	for name, c := range cases {
		err := bad(c.change)
		if !kernel.Is(err, kernel.KindInvalid) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want invalid with %q", name, err, c.want)
		}
	}
	// One bad question refuses the whole post.
	if p := f.page(t, library.Query{}); len(p.Items) != 1 {
		t.Fatalf("a refused post left something: %d artifacts", len(p.Items))
	}
}

// A template that asks its own question can't also carry questions; a review
// can, and its event is then the only one.
func TestPostQuestionsWithReviewAndTemplateQuestion(t *testing.T) {
	f := setup(t)
	sub := f.Bus.Subscribe(50)
	defer sub.Close()
	out, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Plan", RetryID: "r1", Review: true,
		Attachments: []library.AttachmentInput{f.uiChange(t)}, Questions: manyQuestions(3)})
	if err != nil {
		t.Fatal(err)
	}
	if out.QuestionID == "" || len(out.QuestionIDs) != 3 {
		t.Fatalf("output %+v", out)
	}
	var asked []string
	for len(sub.C) > 0 {
		if e := <-sub.C; e.Kind == eventlogdomain.EventQuestionAsked {
			asked = append(asked, e.RefID)
		}
	}
	if !reflect.DeepEqual(asked, []string{out.QuestionID}) {
		t.Fatalf("question.asked for %v, want only the review %s", asked, out.QuestionID)
	}
	_, err = f.Library.Show(ctx, f.a, library.ShowInput{Title: "Pick", RetryID: "r2", Questions: manyQuestions(1),
		Attachments: []library.AttachmentInput{{Template: "options", Data: []byte(`{"question":"Which?","options":[{"title":"A","text":"a"},{"title":"B","text":"b"}]}`)}}})
	if !kernel.Is(err, kernel.KindInvalid) || !strings.Contains(err.Error(), "already asks a question") {
		t.Fatalf("options with questions: %v", err)
	}
}

// A part that doesn't exist is not an error: the question shows at the top
// and the agent is told which parts there are.
func TestQuestionPlaces(t *testing.T) {
	f := setup(t)
	at := func(v string) library.PostQuestion { return library.PostQuestion{Text: "OK?", At: v} }
	out, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Two parts", RetryID: "r1",
		Attachments: []library.AttachmentInput{f.uiChange(t), f.uiChange(t)},
		Questions:   []library.PostQuestion{at("changes"), at("2:changes"), at("file:2"), at("#1:summary"), at("nope"), at("3:changes"), at("")}})
	if err != nil {
		t.Fatal(err)
	}
	v := f.thread(t, out.ThreadID)
	want := []*library.Place{{Attachment: 0, Block: "changes"}, {Attachment: 1, Block: "changes"}, {Attachment: 1}, {Attachment: 0, Block: "summary"}, nil, nil, nil}
	for i, q := range v.Questions {
		if !reflect.DeepEqual(q.At, want[i]) {
			t.Errorf("question %d is at %+v, want %+v", i+1, q.At, want[i])
		}
	}
	if len(out.Warnings) != 1 || !strings.Contains(out.Warnings[0], `question 5: no part "nope"; it shows at the top; question 6: no part "3:changes"`) ||
		!strings.Contains(out.Warnings[0], "Parts: 1:summary") || !strings.Contains(out.Warnings[0], "2:changes") {
		t.Fatalf("warnings %q", out.Warnings)
	}
	askedLaterAtAPart(t, f, out)
}

// askedLaterAtAPart: a question asked later names its part the same way.
func askedLaterAtAPart(t *testing.T, f *fixture, out library.ShowOutput) {
	t.Helper()
	f.Clock.Advance(time.Second)
	ask, err := f.Library.Ask(ctx, f.a, library.AskInput{PostID: out.PostID, Text: "And this?", At: "2:summary", Choices: []string{"Yes", "No"},
		Recommend: "Yes", Reason: "It is tested", Key: "late", RetryID: "q1"})
	if err != nil || len(ask.Warnings) != 0 {
		t.Fatalf("ask: %+v %v", ask, err)
	}
	v := f.thread(t, out.ThreadID)
	last := v.Questions[len(v.Questions)-1]
	if last.ID != ask.QuestionID || !reflect.DeepEqual(last.At, &library.Place{Attachment: 1, Block: "summary"}) || last.Recommend != "Yes" || last.Key != "late" || last.N != 0 {
		t.Fatalf("the later question: %+v", last)
	}
	ask, err = f.Library.Ask(ctx, f.a, library.AskInput{PostID: out.PostID, Text: "Where?", At: "gone", RetryID: "q2"})
	if err != nil || len(ask.Warnings) != 1 || !strings.Contains(ask.Warnings[0], `no part "gone"`) {
		t.Fatalf("ask at a missing part: %+v %v", ask, err)
	}
}

// Questions stay on their version: a new version says how many still wait
// on earlier ones, and answers there are untouched.
func TestQuestionsStayOnTheirVersion(t *testing.T) {
	f := setup(t)
	first := f.postAsking(t, "r1", manyQuestions(3))
	if _, err := f.Library.Answer(ctx, f.owner, first.QuestionIDs[0], library.AnswerInput{Choice: "A"}); err != nil {
		t.Fatal(err)
	}
	f.Clock.Advance(time.Second)
	second, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "v2", ThreadID: first.ThreadID, RetryID: "r2",
		Attachments: []library.AttachmentInput{f.uiChange(t)}, Questions: manyQuestions(1)})
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Warnings) != 1 || !strings.HasPrefix(second.Warnings[0], "2 open questions on earlier versions still wait and stay there") {
		t.Fatalf("warnings %q", second.Warnings)
	}
	v := f.thread(t, first.ThreadID)
	onFirst := 0
	for _, q := range v.Questions {
		if q.PostID == first.PostID {
			onFirst++
		}
	}
	if onFirst != 3 || v.Thread.Open != 3 || v.Questions[0].Status != librarydomain.QuestionAnswered {
		t.Fatalf("%d questions on the first version, %d open: %+v", onFirst, v.Thread.Open, v.Questions[0])
	}
}
