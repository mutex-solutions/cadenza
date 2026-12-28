package e2e

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/template"
)

// A template with a title, from the agent's command line to the library: the
// name stays the key, and a row says what the version it was made with was
// called.
func TestATemplateTitleReachesTheLibrary(t *testing.T) {
	onEachDB(t, nil, testTemplateTitle)
}

func testTemplateTitle(t *testing.T, s *system) {
	s.env["CLAUDE_CODE_SESSION_ID"] = "titles-test"
	s.mustCadenza("login", s.url)
	const def = `{"name":"bao-cao-tuan",%s"use_for":"Mỗi tuần","guide":"Fill it","slots":[{"name":"summary","block":"text","required":true}],"example":{"summary":"Xong"}}`
	with := func(title string) string {
		if title != "" {
			title = `"title":"` + title + `",`
		}
		return strings.Replace(def, "%s", title, 1)
	}
	s.addDefinition(with("Báo cáo tuần"))

	shown := s.mustCadenza("templates", "bao-cao-tuan")
	raw, _ := json.Marshal(shown["definition"])
	if shown["title"] != "Báo cáo tuần" {
		t.Fatalf("templates says %v", shown["title"])
	}
	// What an older CLI does with it.
	if d, err := template.ParseDefinition(raw); err != nil || d.Title != "" {
		t.Fatalf("the definition agents get: %+v %v", d, err)
	}
	row := func(want string) {
		t.Helper()
		post := s.mustCadenza("post", "--new", "--title", "Week", "--template", "bao-cao-tuan", "--data", `{"summary":"Xong"}`)
		var page spec.LibraryPage
		s.api("GET", "/api/v1/library", nil, &page)
		for _, it := range page.Items {
			if it.ID == str(post, "thread") {
				if it.Template != "bao-cao-tuan" || it.TemplateTitle != want {
					t.Errorf("the row says %q, %q; want %q", it.Template, it.TemplateTitle, want)
				}
				return
			}
		}
		t.Fatal("the post is not in the library")
	}
	row("Báo cáo tuần")

	var saved spec.MakeTemplateOutput
	title := "Tổng kết"
	s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: with(""), Title: &title}, &saved)
	if saved.Name != "bao-cao-tuan" || saved.Version != 2 {
		t.Fatalf("saved %+v", saved)
	}
	row("Tổng kết")
	s.api("POST", "/api/v1/catalog/template/bao-cao-tuan/use", spec.CatalogUseInput{Version: 1}, nil)
	row("Báo cáo tuần")
}
