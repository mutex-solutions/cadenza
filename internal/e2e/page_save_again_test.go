package e2e

import (
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// blocksOf are the titles of the weekly-numbers blocks on the page's latest version.
func blocksOf(s *system, id string) []string {
	var titles []string
	text := jsonText(s.lastPost(id))
	for _, part := range strings.Split(text, `"data":{"title":"`)[1:] {
		titles = append(titles, part[:strings.Index(part, `"`)])
	}
	return titles
}

func (s *system) lastPost(id string) any {
	posts := s.thread(id)["posts"].([]any)
	return posts[len(posts)-1]
}

// A save whose answer was lost is sent again under its id: it finds the
// version it made, and never becomes a second block or somebody else's change.
func TestPageSaveSentAgain(t *testing.T) {
	onEachDB(t, nil, func(t *testing.T, s *system) {
		s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: weeklyBlock}, nil)
		page := func() (id string, save func(spec.PageSaveInput) (int, any)) {
			var made spec.PublishOutput
			s.api("POST", "/api/v1/artifacts/pages", spec.PageNewInput{Title: "Report", Template: "weekly-numbers", Data: []byte(`{"title":"One"}`)}, &made)
			return made.ArtifactID, func(in spec.PageSaveInput) (int, any) {
				code, o := s.do(s.owner, "POST", "/api/v1/artifacts/"+made.ArtifactID+"/page", in)
				return code, o["version"]
			}
		}
		add := func(saveID, title string, base int) spec.PageSaveInput {
			return spec.PageSaveInput{SaveID: saveID, BaseVersion: base, Add: &spec.PageAdd{At: 1, Block: "weekly-numbers", Data: []byte(`{"title":"` + title + `"}`)}}
		}
		edit := func(saveID, title string, base int) spec.PageSaveInput {
			return spec.PageSaveInput{SaveID: saveID, BaseVersion: base, Data: []byte(`{"title":"` + title + `"}`)}
		}
		for what, in := range map[string]func(string, string, int) spec.PageSaveInput{"adding": add, "correcting": edit} {
			id, save := page()
			step := func(name string, in spec.PageSaveInput, wantCode int, wantVersion any, want ...string) {
				t.Helper()
				if code, v := save(in); code != wantCode || v != wantVersion {
					t.Errorf("%s, %s: %d, version %v, want %d, %v", what, name, code, v, wantCode, wantVersion)
				}
				if what == "adding" {
					want = append([]string{"One"}, want...)
				}
				if got := blocksOf(s, id); !slices.Equal(got, want) {
					t.Errorf("%s, %s: the page holds %v, want %v", what, name, got, want)
				}
			}
			step("first", in("form-0001", "Two", 1), 200, 2.0, "Two")
			step("again", in("form-0001", "Two", 1), 200, 2.0, "Two")
			step("again with other words", in("form-0001", "Three", 1), 200, 3.0, "Three")
			step("another form", in("form-0002", "Theirs", 1), http.StatusConflict, nil, "Three")
			step("a client without ids", in("", "Theirs", 1), http.StatusConflict, nil, "Three")
			if code, _ := save(edit("form-0003", "Newer", 3)); code != 200 {
				t.Fatalf("a newer version: %d", code)
			}
			held := blocksOf(s, id)[1:]
			if what == "correcting" {
				held = []string{"Newer"}
			}
			if code, v := save(in("form-0001", "Three", 1)); code != 200 || v != 3.0 {
				t.Errorf("%s, again after a newer version: %d, version %v, want version 3", what, code, v)
			}
			if code, _ := save(in("form-0001", "Four", 1)); code != http.StatusConflict {
				t.Errorf("%s, other words after a newer version: %d", what, code)
			}
			if got := blocksOf(s, id); !slices.Equal(got[len(got)-len(held):], held) || s.versions(id) != 4 {
				t.Errorf("%s: %v in %d versions", what, got, s.versions(id))
			}
		}
		_, save := page()
		if code, _ := save(add("a b", "Two", 1)); code != http.StatusBadRequest {
			t.Errorf("a save id with a space: %d", code)
		}
	})
}

// The browser gave up on a save that is still being stored, and sends it again.
func TestPageSavesAtOnceUnderOneID(t *testing.T) {
	onEachDB(t, nil, func(t *testing.T, s *system) {
		s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: weeklyBlock}, nil)
		for range 5 {
			var made spec.PublishOutput
			s.api("POST", "/api/v1/artifacts/pages", spec.PageNewInput{Title: "Report", Template: "weekly-numbers", Data: []byte(`{"title":"One"}`)}, &made)
			in := spec.PageSaveInput{SaveID: "form-0001", BaseVersion: 1, Add: &spec.PageAdd{At: 1, Block: "weekly-numbers", Data: []byte(`{"title":"Two"}`)}}
			var all sync.WaitGroup
			for range 4 {
				all.Go(func() {
					if code, o := s.do(s.owner, "POST", "/api/v1/artifacts/"+made.ArtifactID+"/page", in); code != 200 || o["version"] != 2.0 {
						t.Errorf("%d %v", code, o)
					}
				})
			}
			all.Wait()
			if got := blocksOf(s, made.ArtifactID); !slices.Equal(got, []string{"One", "Two"}) {
				t.Errorf("the page holds %v", got)
			}
		}
	})
}
