// Pages from the agent's command to what the owner's app and another agent read.

package e2e

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/template"
)

// helpExample is the pages example `cadenza post --help` prints.
func helpExample(t *testing.T, s *system) string {
	t.Helper()
	help, code := s.cadenza("post", "--help")
	from, to := strings.Index(help, `{"$pages"`), strings.Index(help, "\n]}")
	if code != 0 || from < 0 || to < from {
		t.Fatalf("post --help has no pages example (exit %d): %s", code, help)
	}
	return help[from : to+3]
}

func TestPagesFromHelpToTheApp(t *testing.T) {
	s := start(t)
	s.mustCadenza("login", s.url)
	s.file("pages.json", []byte(helpExample(t, s)))
	show := s.mustCadenza("post", "--title", "Review", "--data", "@pages.json")
	id := show["thread"].(string)

	var thread spec.ThreadView
	s.api("GET", "/api/v1/threads/"+id, nil, &thread)
	if len(thread.Posts) != 1 || len(thread.Posts[0].Attachments) != 1 || thread.Posts[0].Attachments[0].Template != template.LayoutName {
		t.Fatalf("thread = %+v", thread.Posts)
	}
	var v template.View
	if err := json.Unmarshal(thread.Posts[0].Attachments[0].Data, &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Pages) != 2 || v.Pages[1].ID != "plan" || len(v.Slots) != 3 || !v.Slots[2].Folded || v.Slots[2].Heading != "Risks" || v.Slots[2].Label != "Plan / Risks" {
		t.Fatalf("view = %s", thread.Posts[0].Attachments[0].Data)
	}
	first, _ := json.Marshal(v.Slots[0].Value)
	var md template.Markdown
	if err := json.Unmarshal(first, &md); err != nil || !strings.Contains(md.HTML, `<a href="#plan/risks">risks</a>`) {
		t.Errorf("the app needs the link as written: %s", first)
	}
}

// The agent reads its pages back as JSON, and the same post again is the
// same post.
func TestPagesReadBackAndRepeat(t *testing.T) {
	s := start(t)
	s.mustCadenza("login", s.url)
	s.file("pages.json", []byte(helpExample(t, s)))
	show := s.mustCadenza("post", "--title", "Review", "--data", "@pages.json")
	id := show["thread"].(string)
	out, code := s.cadenza("open", id)
	if code != spec.ExitOK || !strings.Contains(out, `"pages":[{"id":"start","slots":["start_1"],"title":"Review"}`) || strings.Contains(out, `"html"`) {
		t.Fatalf("open: exit %d: %s", code, out)
	}
	if again := s.mustCadenza("post", "--title", "Review", "--data", "@pages.json"); again["post"] != show["post"] {
		t.Errorf("a repeated post made another: %v, first %v", again["post"], show["post"])
	}
}

func TestPagesRefuseABrokenLinkAndStoreNothing(t *testing.T) {
	s := start(t)
	s.mustCadenza("login", s.url)
	page := func(text string) []byte {
		b, _ := json.Marshal(map[string]any{"$pages": []any{
			map[string]any{"id": "start", "title": "Start", "blocks": []any{map[string]any{"name": "intro", "block": "text", "value": text}}},
			map[string]any{"id": "plan", "title": "Plan", "blocks": []any{map[string]any{"name": "steps", "block": "list", "value": []string{"One"}}}}}})
		return b
	}
	s.file("broken.json", page("See the [plan](#plans)."))
	out, code := s.cadenza("post", "--title", "Broken", "--data", "@broken.json")
	if code == 0 || !strings.Contains(s.stderr.String(), `link \"#plans\" points to nothing in this post`) ||
		!strings.Contains(s.stderr.String(), "#start, #start/intro, #plan, #plan/steps") {
		t.Fatalf("exit %d: %s %s", code, out, s.stderr.String())
	}
	var list spec.ThreadList
	s.api("GET", "/api/v1/threads", nil, &list)
	if len(list.Threads) != 0 {
		t.Fatalf("a refused post left %d artifacts", len(list.Threads))
	}
	// Text that only looks like a link, and links that leave the post, are fine.
	s.file("fine.json", page("Write `[plan](#plans)` for a link. See the [plan](#plan/steps), [docs](https://example.org/#x).\n\n    [code](#nowhere)\n"))
	s.mustCadenza("post", "--title", "Fine", "--data", "@fine.json")
}

func TestPagesAndTemplatesDoNotMix(t *testing.T) {
	s := start(t)
	s.mustCadenza("login", s.url)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"post", "--title", "T", "--template", "note", "--data", `{"$pages": []}`}, "can't be used with --template"},
		{[]string{"post", "--title", "T", "--data", `{"body": "x"}`}, "--data needs --template, or pages"},
	} {
		if _, code := s.cadenza(tc.args...); code == 0 || !strings.Contains(s.stderr.String(), tc.want) {
			t.Errorf("%v: exit %d, stderr %s", tc.args, code, s.stderr.String())
		}
	}
}

// A template with pages is added, filled and read like any other.
func TestTemplateWithPages(t *testing.T) {
	s := start(t)
	s.mustCadenza("login", s.url)
	s.file("tmpl.json", []byte(`{"name": "release-review", "use_for": "A release to review", "guide": "Fill intro; steps and checks are optional.",
	  "slots": [{"name": "intro", "block": "text", "required": true}, {"name": "steps", "block": "list"}, {"name": "checks", "block": "text", "folded": true}],
	  "pages": [{"id": "start", "title": "Review", "slots": ["intro"]}, {"id": "plan", "title": "Plan", "slots": ["steps", "checks"]}],
	  "example": {"intro": "Read the [checks](#plan/checks).", "checks": "Run both apps."}}`))
	s.mustCadenza("add-template", "tmpl.json")
	show := s.mustCadenza("post", "--title", "Release", "--template", "release-review", "--data", `{"intro": "Read the [checks](#plan/checks).", "checks": "Run both apps."}`)
	out, _ := s.cadenza("open", show["thread"].(string))
	if !strings.Contains(out, `"pages":[{"id":"start","slots":["intro"],"title":"Review"},{"id":"plan","slots":["checks"],"title":"Plan"}]`) {
		t.Fatalf("open: %s", out)
	}
	if _, code := s.cadenza("post", "--title", "Release 2", "--template", "release-review", "--data", `{"intro": "Read the [steps](#plan/steps)."}`); code == 0 ||
		!strings.Contains(s.stderr.String(), `link \"#plan/steps\" points to nothing in this post`) {
		t.Fatalf("a link to an empty slot must be refused: exit %d, %s", code, s.stderr.String())
	}
}

func TestArtifactLanguage(t *testing.T) {
	s := start(t)
	s.mustCadenza("login", s.url)
	s.file("post.md", []byte("Xin chào"))
	first := s.mustCadenza("post", "post.md", "--title", "Greeting", "--lang", "vi")
	id := first["thread"].(string)
	s.mustCadenza("post", "post.md", "--title", "Again", "--artifact", id)
	s.mustCadenza("post", "post.md", "--title", "Again", "--artifact", id, "--lang", "en-GB")
	for _, bad := range []string{"en_GB", "vi-", "123", "vi en"} {
		before := len(s.stderr.String())
		_, code := s.cadenza("post", "post.md", "--title", "Bad", "--artifact", id, "--lang", bad)
		if out := s.stderr.String()[before:]; code == 0 || !strings.Contains(out, "BCP 47") {
			t.Errorf("lang %q: %d %s", bad, code, out)
		}
	}
	var thread spec.ThreadView
	s.api("GET", "/api/v1/threads/"+id, nil, &thread)
	if len(thread.Posts) != 3 || thread.Posts[0].Lang != "vi" || thread.Posts[1].Lang != "vi" || thread.Posts[2].Lang != "en-GB" {
		t.Fatalf("languages: %+v", thread.Posts)
	}
}
