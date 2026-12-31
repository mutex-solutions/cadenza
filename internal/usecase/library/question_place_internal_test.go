package library

import (
	"context"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel/mention"
)

// In a post with pages a question names a page, a part of a page or a part
// alone, and the place always says the page.
func TestFindPlaceInPages(t *testing.T) {
	paged := Attachment{Template: "@pages", View: []byte(`{"slots":[{"name":"intro"},{"name":"steps"},{"name":"checks"},{"name":"rules"}],
		"pages":[{"id":"start","slots":["intro"]},{"id":"plan","slots":["steps","checks"]},{"id":"sharing","slots":["rules"]}]}`)}
	flat := Attachment{Template: "note", View: []byte(`{"slots":[{"name":"body"}]}`)}
	atts := []Attachment{flat, paged}
	cases := map[string]*Place{
		"plan":           {Attachment: 1, Page: "plan"},
		"#plan/checks":   {Attachment: 1, Page: "plan", Block: "checks"},
		"rules":          {Attachment: 1, Page: "sharing", Block: "rules"},
		"2:sharing":      {Attachment: 1, Page: "sharing"},
		"body":           {Attachment: 0, Block: "body"},
		"file:1":         {Attachment: 0},
		"start/checks":   nil, // the part is on another page
		"nowhere":        nil,
		"1:plan":         nil,
		"plan/":          nil,
		"sharing/rules/": nil,
	}
	for at, want := range cases {
		got, ok := findPlace(at, atts)
		if (want == nil) == ok || (ok && got != *want) {
			t.Errorf("%q is at %+v (found %v), want %+v", at, got, ok, want)
		}
	}
	if hint := partsHint(atts); hint != "Parts: 1:body, 2:start/intro, 2:plan/steps, 2:plan/checks, 2:sharing/rules" {
		t.Errorf("hint %q", hint)
	}
}

// Older apps make a space of every tag in a list of questions, so an @ in one
// stays with its word.
func TestAQuestionKeepsAnAtWithItsWord(t *testing.T) {
	d, html := RenderQuestion(apartRenderer{}, "Use @types/node?", QuestionDetail{Proposal: "@types/node 20"})
	if strings.Contains(html+d.AskHTML+d.ProposalHTML, mention.Apart) || !strings.Contains(html, "@types/node?") || d.ProposalHTML != "@types/node 20" {
		t.Errorf("%q, %+v", html, d)
	}
}

// The same when an agent asks: with a post, and on its own.
func TestANewQuestionKeepsAnAtWithItsWord(t *testing.T) {
	s := &Service{render: apartRenderer{}}
	const text = "Use @types/node?"
	if d, html := s.detailOf(PostQuestion{Text: text, Choices: []string{"yes"}, Recommend: "yes"}, nil); d.AskHTML != text || !strings.HasPrefix(html, text) {
		t.Errorf("with a post: %q, %+v", html, d)
	}
	repo := &askedRepo{}
	thread := &Thread{ID: "artifact", Owner: "owner"}
	_, err := s.newQuestion(t.Context(), repo, &recorder{repo: repo}, Actor{Owner: "owner", SessionID: "session"}, thread, questionSpec{text: text, quiet: true})
	if err != nil || repo.asked == nil || repo.asked.TextHTML != text {
		t.Errorf("on its own: %+v (%v)", repo.asked, err)
	}
}

type askedRepo struct {
	Repo
	asked *Question
}

func (r *askedRepo) CreateQuestion(_ context.Context, q *Question) error {
	r.asked = q
	return nil
}

func (r *askedRepo) AddTrace(context.Context, TraceLine) error { return nil }

type apartRenderer struct{}

func (apartRenderer) Render(md string) string { return strings.ReplaceAll(md, "@", "@"+mention.Apart) }
