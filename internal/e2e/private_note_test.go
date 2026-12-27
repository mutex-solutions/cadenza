package e2e

// A new note is for you only until you allow it: no agent call shows that it
// exists. Every call an agent can make, over HTTP and over MCP, answers for a
// private note exactly as for an id that was made up.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

const secretWord = "Zanzibar"

// newNote writes a note as an app does that keeps it by itself: the first
// save, with more fields from extra, and leaving the page.
func (s *system) newNote(title string, extra obj) (artifact, post, draft string) {
	s.t.Helper()
	in := obj{"title": title, "body": title + " in spring", "revision": 0, "live": true}
	maps.Copy(in, extra)
	d := s.must(s.owner, "POST", "/api/v1/drafts", in)
	draft = str(d, "id")
	out := s.must(s.owner, "POST", "/api/v1/drafts/"+draft+"/publish?keep=true&revision="+jsonText(d["revision"]), nil)
	return str(out, "artifact_id"), str(out, "post_id"), draft
}

// rowAccess is what the library row says of an artifact's access.
func (s *system) rowAccess(id string) obj {
	s.t.Helper()
	for _, it := range list(s.must(s.owner, "GET", "/api/v1/library", nil), "items") {
		if str(it, "id") == id {
			a, _ := it["access"].(obj)
			return a
		}
	}
	s.t.Fatalf("%s is not in the library", id)
	return nil
}

// madeUp is id with other characters: one nobody has.
func madeUp(id string) string {
	kind, rest, _ := strings.Cut(id, "_")
	return kind + "_" + strings.Repeat("a", len(rest))
}

// changing is what two answers to the same call never share: the request's
// number and the time.
var changing = regexp.MustCompile(`"request_id\\?":\\?"[^"]*"|(request )[0-9a-f]{16}`)

// said is an answer without what changes from call to call, with ID for id.
func said(answer, id string) string {
	return changing.ReplaceAllString(strings.ReplaceAll(answer, id, "ID"), "")
}

// withID is the path and body of an agent's call about id.
func withID(e spec.Endpoint, id string) (path string, body any) {
	path = strings.ReplaceAll(e.Path, "{id}", id)
	path = strings.ReplaceAll(path, "{sha256}", strings.Repeat("a", 64))
	path = strings.ReplaceAll(path, "{name}", id)
	bodies := map[string]any{
		"post":             obj{"thread_id": id, "title": "T", "retry_id": "r-" + id, "base_version": 1, "attachments": []obj{{"template": "note", "data": obj{"body": "x"}}}},
		"ask":              obj{"thread_id": id, "text": "Why?", "why": "To know.", "if_yes": "I go on.", "if_no": "I stop.", "retry_id": "q-" + id},
		"withdraw":         obj{"ids": []string{id}},
		"responses-ack":    obj{"cursor": 0, "versions": []obj{{"artifact_id": id, "version": 1}}},
		"reply":            obj{"text": "Done"},
		"done":             obj{"summary": "Done"},
		"artifact-request": obj{"reason": "To read it"},
		"share":            obj{"to_person": "mai@acme.dev"},
		"draw":             obj{"base_version": 1, "remove": []string{"a"}},
		"shared-comment":   obj{"text": "Hi"},
		"shared-note-save": obj{"base_version": 1, "body": "mine"},
	}
	if e.Method != http.MethodGet {
		body = bodies[e.Name]
	}
	return path, body
}

// agentEndpoints are the calls an agent may make. Some end the session or are
// held open; a test of their own fits those better.
func agentEndpoints() []spec.Endpoint {
	skip := []string{"session-end", "stream", "upload", "add-template"}
	return slices.DeleteFunc(slices.Clone(spec.Endpoints), func(e spec.Endpoint) bool {
		return e.Auth != spec.AuthSession && e.Auth != spec.AuthAny || slices.Contains(skip, e.Name)
	})
}

// heard is what a hears from e about id: the status, and the text without
// what changes from call to call.
func (s *system) heard(a agent, e spec.Endpoint, id string) (int, string) {
	s.t.Helper()
	path, body := withID(e, id)
	code, out := s.do(a.key, e.Method, path, body)
	return code, said(jsonText(out), id)
}

// hidesFrom fails unless e tells a of id what it tells of an id nobody has.
func (s *system) hidesFrom(a agent, e spec.Endpoint, id string) {
	s.t.Helper()
	code, got := s.heard(a, e, id)
	otherCode, want := s.heard(a, e, madeUp(id))
	if code != otherCode || got != want {
		s.t.Errorf("%s of %s: %d %s; of an id nobody has: %d %s", e.Name, id, code, got, otherCode, want)
	}
	if strings.Contains(got, secretWord) {
		s.t.Errorf("%s of %s names the note: %s", e.Name, id, got)
	}
}

// provesSomething fails if e tells a of open, which a sees, just what it
// tells of an id nobody has.
func (s *system) provesSomething(a agent, e spec.Endpoint, open string) {
	s.t.Helper()
	if e.Guard != spec.GuardArtifact || !strings.Contains(e.Path, "artifacts") || !strings.Contains(e.Path, "/{id}") {
		return
	}
	code, got := s.heard(a, e, open)
	if otherCode, other := s.heard(a, e, madeUp(open)); code == otherCode && got == other {
		s.t.Errorf("%s says the same of a note the agent sees: this try proves nothing: %s", e.Name, got)
	}
}

func TestNoAgentCallShowsAPrivateNote(t *testing.T) {
	onEachDB(t, nil, func(t *testing.T, s *system) {
		// Everything: only Only you keeps the agent out.
		s.setLevel(spec.LevelEverything)
		a := s.agentOn(s.pair("vm0"), "reader")
		note, post, draft := s.newNote(secretWord, nil)
		// What the agent knows it can do to an artifact it does see.
		open, _, _ := s.newNote("Open", obj{"only_you": false})
		if !s.canRead(a.key, open) || s.canRead(a.key, note) {
			t.Fatal("the agent reads the note that follows the level, and only that one")
		}
		calls := agentEndpoints()
		if len(calls) < 20 {
			t.Fatalf("only %d calls to try", len(calls))
		}
		for _, e := range calls {
			for _, id := range []string{note, post, draft} {
				s.hidesFrom(a, e, id)
			}
			s.provesSomething(a, e, open)
		}
		if asked := list(s.must(s.owner, "GET", "/api/v1/access-requests", nil), "requests"); len(asked) != 0 {
			t.Fatalf("an agent asked to read it: %v", asked)
		}
	})
}

func TestOnePressAllowsAgentsAPrivateNote(t *testing.T) {
	onEachDB(t, nil, func(t *testing.T, s *system) {
		a := s.agentOn(s.pair("vm0"), "reader")
		note, _, _ := s.newNote(secretWord, nil)
		if s.listed(a.key, note) {
			t.Fatal("agents see a new note")
		}
		s.must(s.owner, "POST", "/api/v1/artifacts/"+note+"/access", obj{"rule": "owner", "hidden": false})
		if !s.listed(a.key, note) || s.canRead(a.key, note) || s.rowAccess(note)["title_only"] != true {
			t.Fatal("agents see the title, and only the title")
		}
		s.must(s.owner, "POST", "/api/v1/artifacts/"+note+"/access", obj{"rule": "agents", "hidden": false})
		if !s.canRead(a.key, note) {
			t.Fatal("agents may read it")
		}
	})
}

// mcp calls the server's MCP endpoint as a, and returns the result as text.
func (s *system) mcp(a agent, method string, params obj) string {
	s.t.Helper()
	call, _ := json.Marshal(obj{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	req, _ := http.NewRequest("POST", s.url+"/api/mcp", bytes.NewReader(call))
	req.Header.Set("Authorization", "Bearer "+a.key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK {
		s.t.Fatalf("mcp %s: %d %.300s", method, res.StatusCode, raw)
	}
	return string(raw)
}

func TestNoMCPToolShowsAPrivateNote(t *testing.T) {
	onEachDB(t, nil, func(t *testing.T, s *system) {
		s.setLevel(spec.LevelEverything)
		a := s.agentOn(s.pair("vm0"), "reader")
		note, _, _ := s.newNote(secretWord, nil)
		args := func(id string) map[string]obj {
			return map[string]obj{
				"post":     {"thread_id": id, "title": "T", "template": "note", "data": obj{"body": "x"}, "base_version": 1},
				"ask":      {"thread_id": id, "text": "Why?", "why": "To know.", "if_yes": "I go on.", "if_no": "I stop."},
				"withdraw": {"ids": []string{id}}, "wait": {"question_id": id, "seconds": 1}, "inbox": {}, "artifacts": {}, "list": {}, "hosts": {},
				"reply": {"reply_id": id, "text": "Done"}, "files": {"reply_id": id}, "done": {"thread_id": id}, "templates": {"name": id},
				"archive": {"artifact": id}, "people": {"artifact": id}, "trace": {"artifact": id}, "open": {"artifact": id, "seconds": 1},
				"comment": {"artifact": id, "text": "Hi"}, "draw": {"artifact": id, "base_version": 1, "remove": []string{"a"}},
				"note-save": {"artifact": id, "base_version": 1, "body": "mine"}, "share": {"artifact": id, "to_person": "mai@acme.dev"},
			}
		}
		// Tools that name an artifact: of one the agent sees they say more, so a try
		// with wrong arguments would show here.
		about := []string{"post", "ask", "archive", "people", "trace", "open", "share", "draw", "done"}
		open, _, _ := s.newNote("Open", obj{"only_you": false})
		of, ofNone := args(note), args(madeUp(note))
		for _, tool := range mcptools.ToolNames(true) {
			if tool == "upload" || tool == "add-template" {
				continue
			}
			if of[tool] == nil {
				t.Errorf("the tool %s has no try here", tool)
				continue
			}
			got := said(s.mcp(a, "tools/call", obj{"name": tool, "arguments": of[tool]}), note)
			want := said(s.mcp(a, "tools/call", obj{"name": tool, "arguments": ofNone[tool]}), madeUp(note))
			if got != want || strings.Contains(got, secretWord) {
				t.Errorf("%s of a private note:\n%s\nof an id nobody has:\n%s", tool, got, want)
			}
			if !slices.Contains(about, tool) {
				continue
			}
			if seen := said(s.mcp(a, "tools/call", obj{"name": tool, "arguments": args(open)[tool]}), open); seen == want {
				t.Errorf("%s says the same of a note the agent sees: this try proves nothing: %s", tool, want)
			}
		}
		// open also takes a title.
		byTitle := func(title string) string {
			return said(s.mcp(a, "tools/call", obj{"name": "open", "arguments": obj{"artifact": title}}), title)
		}
		if got, want := byTitle(secretWord), byTitle("Nowhere"); got != want {
			t.Errorf("open by title:\n%s\nof a title nobody has:\n%s", got, want)
		}
	})
}

// How a note starts when its app doesn't say: an app from before the setting
// existed. The synced setting decides, and only a choice somebody made counts.
func TestAnAppThatDoesNotSayStartsAPrivateNote(t *testing.T) {
	onEachDB(t, nil, func(t *testing.T, s *system) {
		s.setLevel(spec.LevelEverything)
		a := s.agentOn(s.pair("vm0"), "reader")
		start := func(value string, at int) {
			s.must(s.owner, "POST", "/api/v1/settings-sync/notes", obj{"settings": obj{"notes_start": obj{"v": value, "t": at}}})
		}
		for i, c := range []struct {
			name  string
			set   func()
			extra obj
			reads bool
		}{
			{"nobody chose", func() {}, nil, false},
			{"an old app sent its default", func() { start("level", 0) }, nil, false},
			{"follows the level was chosen", func() { start("level", 5) }, nil, true},
			{"the app says private", func() {}, obj{"only_you": true}, false},
			{"only you was chosen", func() { start("owner", 6) }, nil, false},
			{"the app says it follows the level", func() {}, obj{"only_you": false}, true},
		} {
			c.set()
			id, _, _ := s.newNote(secretWord+string(rune('a'+i)), c.extra)
			if got := s.canRead(a.key, id); got != c.reads {
				t.Errorf("%s: an agent reads it: %v, want %v", c.name, got, c.reads)
			}
			if got := s.listed(a.key, id); got != c.reads {
				t.Errorf("%s: an agent lists it: %v, want %v", c.name, got, c.reads)
			}
		}
	})
}

// A drawing and a filled page are notes too: they start the same way.
func TestADrawingAndAPageStartLikeANote(t *testing.T) {
	onEachDB(t, nil, func(t *testing.T, s *system) {
		s.setLevel(spec.LevelEverything)
		a := s.agentOn(s.pair("vm0"), "reader")
		page := func(retry string, extra obj) string {
			in := obj{"template": "note", "data": obj{"body": "Hello"}, "title": "Page", "retry_id": retry}
			maps.Copy(in, extra)
			return str(s.must(s.owner, "POST", "/api/v1/artifacts/pages", in), "artifact_id")
		}
		private := page("one", nil)
		if s.canRead(a.key, private) || s.listed(a.key, private) || s.rowAccess(private)["title_only"] != false {
			t.Fatalf("a page whose app says nothing: %v", s.rowAccess(private))
		}
		if follows := page("two", obj{"rule": spec.RuleFollow}); !s.canRead(a.key, follows) {
			t.Fatal("a page that says it follows the level")
		}
		// The setting changed between two tries of the same save.
		s.must(s.owner, "POST", "/api/v1/settings-sync/notes", obj{"settings": obj{"notes_start": obj{"v": "level", "t": 5}}})
		if again := page("one", nil); again != private || s.canRead(a.key, private) {
			t.Fatal("a second try gives the first page, still private")
		}
	})
}

// Whatever the access level and however new notes start: what an app calls "Only
// you" no agent reads or lists, also by its id, and a note that follows the level
// is listed at every level and read at Everything only.
func TestWhatAgentsSeeOfWhatYouMakeAtEachLevel(t *testing.T) {
	onEachDB(t, []string{spec.FeatureDrawings}, func(t *testing.T, s *system) {
		a := s.agentOn(s.pair("vm0"), "reader")
		put := func(name, typ, b string) media.FileRef { return s.uploadTyped(s.owner, name, typ, []byte(b)) }
		plan := put("plan.txt", media.TypeOctetStream, "plan")
		scene := put("map.excalidraw", media.TypeOctetStream, `{"type":"excalidraw","elements":[{"id":"a","type":"text","text":"One"}]}`)
		png, svg := put("map.png", media.TypePNG, "pixels"), put("map.svg", media.TypeOctetStream, "<svg/>")
		made := 0
		onlyYou := func(path string, in obj) string {
			made++
			maps.Copy(in, obj{"title": secretWord, "retry_id": fmt.Sprintf("m%d", made), "rule": spec.RuleOwnerOnly, "hidden": true})
			return str(s.must(s.owner, "POST", path, in), "artifact_id")
		}
		for i, start := range []string{"owner", "level"} {
			s.must(s.owner, "POST", "/api/v1/settings-sync/notes", obj{"settings": obj{"notes_start": obj{"v": start, "t": 5 + i}}})
			for level := spec.LevelOwnWork; level <= spec.LevelEverything; level++ {
				s.setLevel(level)
				private, _, _ := s.newNote(secretWord, obj{"only_you": true})
				for what, id := range map[string]string{
					"note":   private,
					"upload": onlyYou("/api/v1/artifacts/uploads", obj{"files": []media.FileRef{plan}}),
					"page":   onlyYou("/api/v1/artifacts/pages", obj{"template": "note", "data": obj{"body": "Hello"}}),
					"drawing": onlyYou("/api/v1/artifacts/drawings", obj{"file": scene, "png": png, "svg": svg, "svg_dark": svg,
						"box": []float64{0, 0, 120, 120}}),
				} {
					if s.listed(a.key, id) || s.canRead(a.key, id) {
						t.Errorf("new notes %s, level %d: an agent knows of a private %s", start, level, what)
					}
				}
				follows, _, _ := s.newNote("Open", obj{"only_you": false})
				if !s.listed(a.key, follows) || s.canRead(a.key, follows) != (level == spec.LevelEverything) {
					t.Errorf("new notes %s, level %d: a note that follows the level", start, level)
				}
			}
		}
	})
}

// The row of an upload whose title agents see says so, as its page does.
func TestTheRowOfAnUploadSaysAgentsSeeItsTitle(t *testing.T) {
	onEachDB(t, nil, func(t *testing.T, s *system) {
		id, _ := s.ownerUpload("Brief", "brief.html", []byte("<p>brief"))
		if got := s.rowAccess(id); got["title_only"] != true {
			t.Fatalf("listed for agents: %v", got)
		}
		s.must(s.owner, "POST", "/api/v1/artifacts/"+id+"/access", obj{"rule": spec.RuleOwnerOnly, "hidden": true})
		if got := s.rowAccess(id); got["title_only"] != false {
			t.Fatalf("hidden: %v", got)
		}
	})
}
