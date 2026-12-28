package library_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A row names the place with the most of the words its title does not show:
// text before a question, a question before what the owner wrote, earlier
// pages first. A title that shows every word, or content that has none of
// the missing ones, names nothing.
func TestPickFound(t *testing.T) {
	part := func(kind, ref, page string, matches ...bool) library.FoundPart {
		title := ""
		if page != "" {
			title = "Page " + page
		}
		return library.FoundPart{Kind: kind, Ref: ref, PageID: page, PageTitle: title, Matches: matches}
	}
	text, question, answer, reply := librarydomain.FoundText, librarydomain.FoundQuestion, librarydomain.FoundAnswer, librarydomain.FoundReply
	for name, c := range map[string]struct {
		title string
		words []string
		parts []library.FoundPart
		want  *library.Found
	}{
		"the title shows every word":    {"Harbour plan", []string{"harb", "plan"}, []library.FoundPart{part(text, "p", "", true, true)}, nil},
		"the title has the word inside": {"日本語テスト", []string{"本語テ"}, []library.FoundPart{part(text, "p", "", true)}, nil},
		"signs only":                    {"Plan", []string{"%"}, nil, nil},
		"an accent in the title":        {"Kế hoạch", []string{"ke"}, []library.FoundPart{part(text, "p", "", true)}, nil},
		"no place":                      {"Plan", []string{"vm0"}, nil, nil},
		"a place with only shown words": {"Harbour plan", []string{"harbour", "vm0"},
			[]library.FoundPart{part(text, "p", "", true, false)}, nil},
		"text": {"Plan", []string{"tide"}, []library.FoundPart{part(text, "p_2", "", true)}, &library.Found{In: text, Post: "p_2"}},
		"a page": {"Plan", []string{"tide"}, []library.FoundPart{part(text, "p_2", "b", true)},
			&library.Found{In: text, Post: "p_2", Page: "b", PageTitle: "Page b"}},
		"the first page of several": {"Plan", []string{"tide"}, []library.FoundPart{part(text, "p", "a", true), part(text, "p", "b", true)},
			&library.Found{In: text, Post: "p", Page: "a", PageTitle: "Page a"}},
		"the place with the most words": {"Plan", []string{"tide", "quay"},
			[]library.FoundPart{part(text, "p", "a", true, false), part(text, "p", "b", true, true)},
			&library.Found{In: text, Post: "p", Page: "b", PageTitle: "Page b"}},
		"a long page is one place": {"Plan", []string{"tide", "quay"},
			[]library.FoundPart{part(text, "p", "a", true, false), part(text, "p", "b", true, false), part(text, "p", "b", false, true)},
			&library.Found{In: text, Post: "p", Page: "b", PageTitle: "Page b"}},
		"two answers are two places": {"Plan", []string{"tide", "quay"},
			[]library.FoundPart{part(answer, "r_1", "", true, false), part(answer, "r_2", "", false, true), part(text, "p", "", true, false)},
			&library.Found{In: text, Post: "p"}},
		"words the title shows don't count": {"Tide plan", []string{"tide", "quay"},
			[]library.FoundPart{part(text, "p", "a", true, false), part(answer, "r", "", false, true)}, &library.Found{In: answer}},
		"text before the rest": {"Plan", []string{"tide"},
			[]library.FoundPart{part(reply, "r", "", true), part(answer, "r", "", true), part(question, "q", "", true), part(text, "p", "", true)},
			&library.Found{In: text, Post: "p"}},
		"a question before an answer": {"Plan", []string{"tide"},
			[]library.FoundPart{part(reply, "r", "", true), part(answer, "r", "", true), part(question, "q", "", true)}, &library.Found{In: question}},
		"an answer before the agent's reply": {"Plan", []string{"tide"}, []library.FoundPart{part(reply, "r", "", true), part(answer, "r", "", true)},
			&library.Found{In: answer}},
		"the agent's reply": {"Plan", []string{"tide"}, []library.FoundPart{part(reply, "r", "", true)}, &library.Found{In: reply}},
	} {
		got := library.PickFound(c.title, c.words, c.parts)
		if (got == nil) != (c.want == nil) || (got != nil && *got != *c.want) {
			t.Errorf("%s: got %+v, want %+v", name, got, c.want)
		}
	}
}

// A search says on each row where inside the artifact it found the words;
// without a search, and when the title shows them, the row says nothing.
func TestLibrarySearchSaysWhereItFound(t *testing.T) {
	f := setup(t)
	show := func(title, summary string) library.ShowOutput {
		t.Helper()
		ref := f.UploadAs(t, f.a, "page.html", media.TypeHTML, []byte("<p>hi</p>"))
		out, err := f.Library.Show(ctx, f.a, library.ShowInput{NewThread: true, Title: title, Summary: summary, RetryID: kernel.NewID("r"),
			Attachments: []library.AttachmentInput{{File: &ref}}})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	plan := show("Harbour plan", "Dredge the channel at Đà Nẵng")
	asked := show("Mooring", "Nothing here")
	ask, err := f.Library.Ask(ctx, f.a, library.AskInput{ThreadID: asked.ThreadID, PostID: asked.PostID, Text: "Which quay?", RetryID: "q1"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Library.Answer(ctx, f.owner, ask.QuestionID, library.AnswerInput{Text: "The dredged one"}); err != nil {
		t.Fatal(err)
	}
	found := func(q string) map[string]library.Found {
		t.Helper()
		out := map[string]library.Found{}
		for _, it := range f.page(t, library.Query{Q: q}).Items {
			out[it.ID] = library.Found{}
			if it.Found != nil {
				out[it.ID] = *it.Found
			}
		}
		return out
	}
	text := library.Found{In: librarydomain.FoundText, Post: plan.PostID}
	for q, want := range map[string]map[string]library.Found{
		"channel":  {plan.ThreadID: text},
		"da nang":  {plan.ThreadID: text},
		"dredge":   {plan.ThreadID: text, asked.ThreadID: {In: librarydomain.FoundAnswer}},
		"quay":     {asked.ThreadID: {In: librarydomain.FoundQuestion}},
		"harbour":  {plan.ThreadID: {}},
		"harb cha": {plan.ThreadID: text},
		"crane":    {},
	} {
		got := found(q)
		if len(got) != len(want) {
			t.Errorf("search %q finds %v, want %v", q, got, want)
			continue
		}
		for id, w := range want {
			if g, ok := got[id]; !ok || g != w {
				t.Errorf("search %q: artifact %s found %+v (listed %v), want %+v", q, id, g, ok, w)
			}
		}
	}
	for _, it := range f.page(t, library.Query{}).Items {
		if it.Found != nil {
			t.Errorf("without a search, %q says %+v", it.Title, it.Found)
		}
	}
	// The counts cover what the content matches.
	if c := f.page(t, library.Query{Q: "dredge"}).Counts; c == nil || c.Matching != 2 {
		t.Errorf("counts for a content search: %+v", c)
	}
}
