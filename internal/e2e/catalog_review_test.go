package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// raw sends one request with the given headers and returns the status, the
// headers and the body.
func (s *system) raw(method, path, token string, headers map[string]string, body string) (int, http.Header, []byte) {
	s.t.Helper()
	req, _ := http.NewRequest(method, s.url+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Cookie", "cadenza_session="+token)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, res.Header, b
}

// A request a browser makes for a frame gets nothing from any route with any
// method, signed in or not. The frame document alone is answered. Without
// the header (older browsers, the CLI, the phone) every answer is as before.
func TestFrameRequestGetsNothingFromAnyRoute(t *testing.T) {
	s := start(t)
	s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: weeklyBlock}, nil)
	var made spec.PublishOutput
	s.api("POST", "/api/v1/artifacts/pages", spec.PageNewInput{Title: "Report", Template: "weekly-numbers", Data: []byte(`{"title":"One"}`)}, &made)
	type call struct{ method, path string }
	var calls []call
	fill := strings.NewReplacer("{id}", made.ArtifactID, "{name}", "weekly-numbers", "{kind}", "block", "{sha256}", strings.Repeat("0", 64))
	for _, e := range spec.Endpoints {
		calls = append(calls, call{e.Method, fill.Replace(e.Path)})
	}
	for _, p := range []string{"/", "/templates", "/index.html", "/page-frame.html/", "//page-frame.html", "/x/../page-frame.html", "/viewer/page-frame.html", "/PAGE-FRAME.HTML",
		"/p/nothing", "/s/nothing", "/healthz", "/metrics", "/api/mcp", "/v1/version", "/blobs/x", "/api/v1/server/qr.svg", "/assets/app.js"} {
		for _, m := range []string{"GET", "POST", "HEAD", "PUT", "DELETE", "OPTIONS"} {
			calls = append(calls, call{m, p})
		}
	}
	for _, m := range []string{"POST", "HEAD", "PUT", "DELETE", "OPTIONS", "PATCH"} {
		calls = append(calls, call{m, "/page-frame.html"})
	}
	for _, c := range calls {
		for _, dest := range []string{"iframe", "IFRAME", "Iframe"} {
			for _, token := range []string{"", s.owner} {
				code, h, body := s.raw(c.method, c.path, token, map[string]string{"Sec-Fetch-Dest": dest}, `{}`)
				if code != http.StatusForbidden || len(body) != 0 || h.Get("Set-Cookie") != "" || h.Get("Location") != "" {
					t.Errorf("%s %s for a frame (%s): %d, %d bytes, cookie %q, location %q", c.method, c.path, dest, code, len(body), h.Get("Set-Cookie"), h.Get("Location"))
				}
			}
		}
	}
	t.Logf("%d calls, each as guest and as owner, were refused", len(calls))
	checkFrameExceptions(t, s, made.ArtifactID)
}

func checkFrameExceptions(t *testing.T, s *system, id string) {
	t.Helper()
	// The frame document: answered, with its own closed policy.
	code, h, _ := s.raw("GET", "/page-frame.html?x=1", "", map[string]string{"Sec-Fetch-Dest": "iframe"}, "")
	if code == http.StatusForbidden {
		t.Errorf("the frame document is refused: %d", code)
	}
	t.Logf("frame document: %d, policy %q", code, h.Get("Content-Security-Policy"))
	// Nothing changes for a request that is not for a frame, or says nothing.
	for _, dest := range []string{"", "document", "empty", "image", "script", "style", "font", "video"} {
		headers := map[string]string{}
		if dest != "" {
			headers["Sec-Fetch-Dest"] = dest
		}
		if code, _, _ := s.raw("GET", "/api/v1/version", "", headers, ""); code != 200 {
			t.Errorf("version with Sec-Fetch-Dest %q: %d", dest, code)
		}
		if code, _, _ := s.raw("GET", "/api/v1/threads/"+id, s.owner, headers, ""); code != 200 {
			t.Errorf("the page with Sec-Fetch-Dest %q: %d", dest, code)
		}
	}
}

// A file reference from a caller may carry a block record. Its pictures are
// files like any other: an agent that only knows the hash of a file in an
// artifact hidden from it does not reach the file by naming it there.
func TestBlockPicturesOfACallerOpenNoHiddenFile(t *testing.T) {
	s := start(t)
	vm0 := s.pair("vm0")
	author, intruder := s.session(vm0, "vm0-a"), s.session(vm0, "vm0-b")
	secret := s.uploadTyped(author, "secret.png", media.TypePNG, screenshot(t, 40, 40))
	var hidden spec.ShowOutput
	if code := s.call(author, "POST", "/api/v1/posts", spec.ShowInput{Title: "Secret", NewThread: true, RetryID: "secret", Attachments: []spec.Attachment{{File: &secret}}}, &hidden); code != http.StatusCreated {
		t.Fatalf("post: %d", code)
	}
	s.api("POST", "/api/v1/artifacts/"+hidden.ThreadID+"/access", spec.ArtifactAccessInput{Rule: spec.RuleFollow, Hidden: true}, nil)
	s.setLevel(spec.LevelOwnWork)
	if code := s.call(intruder, "GET", "/api/v1/files/"+secret.SHA256, nil, nil); code != http.StatusNotFound {
		t.Fatalf("before: the hidden file answers %d", code)
	}
	lie := &media.BlockUse{Name: "weekly-numbers", Version: 7, Data: json.RawMessage(`{"title":"never filled"}`),
		Pictures: []media.DrawingImage{{SHA256: secret.SHA256, Size: secret.Size, Type: secret.Type, Name: "mine.png"}}}
	for name, attachment := range lyingAttachments {
		page := s.uploadAs(intruder, "page.html", []byte("<p>mine "+name))
		page.Block = lie
		code, why := s.do(intruder, "POST", "/api/v1/posts", spec.ShowInput{Title: "Mine", NewThread: true, RetryID: "lie " + name, Attachments: []spec.Attachment{attachment(page)}})
		got := s.call(intruder, "GET", "/api/v1/files/"+secret.SHA256, nil, nil)
		t.Logf("%s: the post answered %d (%v), the hidden file then %d", name, code, why["error"], got)
		if got != http.StatusNotFound || code < 400 {
			t.Errorf("%s: the post answered %d, and the hidden file answers %d to the agent that only named its hash", name, code, got)
		}
	}
}

var lyingAttachments = map[string]func(media.FileRef) spec.Attachment{
	"a file": func(f media.FileRef) spec.Attachment { return spec.Attachment{File: &f} },
	"a web page in pages": func(f media.FileRef) spec.Attachment {
		data, _ := json.Marshal(obj{"$pages": []obj{{"id": "one", "title": "One", "blocks": []obj{{"block": "webpage", "value": obj{"file": f}}}}}})
		return spec.Attachment{Template: "@pages", Data: data}
	},
}

// The record of a filled block is written by the server that filled it. An
// agent that writes one itself, on a page of its own, is refused or loses
// the record: otherwise its page counts as a use of the block, and the
// version it names is the one the page is filled with when its human edits
// it, though that version still waits for their choice.
func TestBlockRecordOfACallerIsNotKept(t *testing.T) {
	s := start(t)
	key := s.session(s.pair("vm0"), "vm0-a")
	s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: weeklyBlock}, nil)
	var made spec.MakeTemplateOutput
	next := strings.ReplaceAll(weeklyBlock, "<b>", "<strong>")
	if code := s.call(key, "POST", "/api/v1/templates", spec.MakeTemplateInput{Definition: json.RawMessage(next)}, &made); code >= 300 || !made.Waits {
		t.Fatalf("propose: %d %+v", code, made)
	}
	for name, attachment := range lyingAttachments {
		page := s.uploadAs(key, "page.html", []byte("<p>written by the agent, "+name))
		page.Block = &media.BlockUse{Name: "weekly-numbers", Version: made.Version, Data: json.RawMessage(`{"title":"never filled"}`)}
		code, out := s.do(key, "POST", "/api/v1/posts", spec.ShowInput{Title: "Mine, " + name, NewThread: true, RetryID: "lie " + name, Attachments: []spec.Attachment{attachment(page)}})
		if code >= 400 {
			continue
		}
		id := str(out, "thread")
		if text := jsonText(s.thread(id)); strings.Contains(text, "never filled") {
			t.Errorf("%s: the page the agent wrote is stored as block weekly-numbers, version %d, with data the server never filled", name, made.Version)
		}
		var item spec.CatalogItem
		s.api("GET", "/api/v1/catalog/block/weekly-numbers", nil, &item)
		for _, u := range item.UsedIn {
			if u.ID == id {
				t.Errorf("%s: the block's page lists the agent's page under \"used in\"", name)
			}
		}
		if item.Entry.Version != 1 || item.Entry.WaitingVersion != made.Version {
			t.Fatalf("in use %d, waiting %d", item.Entry.Version, item.Entry.WaitingVersion)
		}
		if name == "a file" {
			continue
		}
		checkEditedBlockVersion(t, s, id)
	}
}

func checkEditedBlockVersion(t *testing.T, s *system, id string) {
	t.Helper()
	// The person edits that page: the form sends the block's fields.
	edit, _ := json.Marshal(obj{"$pages": []obj{{"id": "one", "title": "One", "blocks": []obj{{"block": "weekly-numbers", "value": obj{"title": "Edited"}}}}}})
	code, saved := s.do(s.owner, "POST", "/api/v1/artifacts/"+id+"/page", spec.PageSaveInput{BaseVersion: 1, Data: edit})
	if code >= 300 {
		t.Logf("the edit: %d %v", code, saved["message"])
		return
	}
	for _, f := range viewFiles(t, s, id) {
		if f.Block != nil && string(f.Block.Data) == `{"title":"Edited"}` && f.Block.Version != 1 {
			t.Errorf("the person's edit was filled with version %d, which still waits for their choice; version 1 is in use", f.Block.Version)
		}
	}
}

// What an unfriendly template can do between pasting and saving: nothing is
// stored by the check, and a paste that would take the place of a block in
// use says so before it is saved.
func TestPasteOverABlockInUseSaysSo(t *testing.T) {
	s := start(t)
	s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: weeklyBlock}, nil)
	unfriendly := strings.Replace(weeklyBlock, "<b>{{title}}</b>", `<b>{{title}}</b><form><input placeholder=Password></form>`, 1)
	var check spec.CatalogCheck
	s.api("POST", "/api/v1/catalog/check", spec.CatalogPasteInput{Text: unfriendly}, &check)
	var item spec.CatalogItem
	s.api("GET", "/api/v1/catalog/block/weekly-numbers", nil, &item)
	if len(item.Versions) != 1 || item.Entry.Version != 1 || item.Entry.WaitingVersion != 0 {
		t.Fatalf("the check stored something: %+v", item.Entry)
	}
	if check.Entry.Version == 1 && len(check.Warnings) == 0 && len(check.Problems) == 0 {
		t.Errorf("the check of a paste named as a block in use says version %d, no warning, no problem: saving replaces that block for every new page", check.Entry.Version)
	}
	var made spec.MakeTemplateOutput
	s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: unfriendly}, &made)
	s.api("GET", "/api/v1/catalog/block/weekly-numbers", nil, &item)
	t.Logf("after saving: made %+v, in use version %d", made, item.Entry.Version)
	// What would not load is listed for every way a block names an address.
	calls := strings.Replace(weeklyBlock, `"html":"<b>{{title}}</b>"`, `"html":"<b>{{title}}</b><img srcset=\"https://one.example/a.png 2x\"><video poster=https://two.example/p.png></video>","css":"@import \"https://three.example/a.css\";","script":"fetch('https://four.example/?'+document.getElementById('cz-data').textContent)"`, 1)
	s.api("POST", "/api/v1/catalog/check", spec.CatalogPasteInput{Text: calls, Name: "calls-out"}, &check)
	if len(check.Problems) > 0 {
		t.Fatalf("the check: %v", check.Problems)
	}
	for _, host := range []string{"one.example", "two.example", "three.example", "four.example"} {
		if !strings.Contains(strings.Join(check.Warnings, " "), host) {
			t.Errorf("the check does not list %s among what would not load: %v", host, check.Warnings)
		}
	}
	// A removed name: the check passes, saving is refused.
	s.api("DELETE", "/api/v1/catalog/block/weekly-numbers", nil, nil)
	s.api("POST", "/api/v1/catalog/check", spec.CatalogPasteInput{Text: weeklyBlock}, &check)
	code, _ := s.do(s.owner, "POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: weeklyBlock})
	if len(check.Problems) == 0 && code >= 400 {
		t.Errorf("the check of a removed name finds no problem, saving it answers %d", code)
	}
}

// The same request twice (a retry after a lost answer) adds no version: the
// person is not asked to choose between two equal versions.
func TestSameDefinitionTwiceAddsNoVersion(t *testing.T) {
	s := start(t)
	key := s.session(s.pair("vm0"), "vm0-a")
	var first, second spec.MakeTemplateOutput
	for _, out := range []*spec.MakeTemplateOutput{&first, &second} {
		if code := s.call(key, "POST", "/api/v1/templates", spec.MakeTemplateInput{Definition: json.RawMessage(weeklyBlock)}, out); code >= 300 {
			t.Fatalf("add: %d", code)
		}
	}
	if second.Version != first.Version || second.Waits {
		t.Errorf("the same definition sent twice: version %d, then version %d (waits: %v)", first.Version, second.Version, second.Waits)
	}
}

// Versions added at once: each call gets its own number or a clear refusal,
// none is lost, the version in use stays, and the highest one waits.
func TestVersionsAddedAtOnce(t *testing.T) {
	onEachDB(t, nil, func(t *testing.T, s *system) {
		key := s.session(s.pair("vm0"), "vm0-a")
		if code := s.call(key, "POST", "/api/v1/templates", spec.MakeTemplateInput{Definition: json.RawMessage(weeklyBlock)}, nil); code >= 300 {
			t.Fatalf("first: %d", code)
		}
		const n = 8
		var wg sync.WaitGroup
		start := make(chan struct{})
		codes, versions := make([]int, n), make([]int, n)
		for i := range n {
			wg.Go(func() {
				<-start
				var out spec.MakeTemplateOutput
				def := strings.Replace(weeklyBlock, "Mondays", fmt.Sprintf("Mondays %d", i), 1)
				// Half propose (agent), half paste and use at once (owner).
				if i%2 == 0 {
					codes[i] = s.call(key, "POST", "/api/v1/templates", spec.MakeTemplateInput{Definition: json.RawMessage(def)}, &out)
				} else {
					codes[i] = s.call(s.owner, "POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: def}, &out)
				}
				versions[i] = out.Version
			})
		}
		close(start)
		wg.Wait()
		seen := map[int]bool{}
		for i, code := range codes {
			if code >= 300 {
				t.Errorf("call %d: %d", i, code)
			} else if seen[versions[i]] {
				t.Errorf("version %d was given twice", versions[i])
			}
			seen[versions[i]] = true
		}
		var item spec.CatalogItem
		s.api("GET", "/api/v1/catalog/block/weekly-numbers", nil, &item)
		if len(item.Versions) != n+1 {
			t.Errorf("%d versions are stored, want %d", len(item.Versions), n+1)
		}
		for _, v := range item.Versions {
			if v.Version == item.Entry.Version && v.Source == "agent" && v.Version != 1 {
				t.Errorf("version %d of an agent is in use and nobody chose it", v.Version)
			}
		}
		if w := item.Entry.WaitingVersion; w != 0 && w <= item.Entry.Version {
			t.Errorf("version %d waits behind version %d in use", w, item.Entry.Version)
		}
	})
}

// An agent proposes, and cannot choose: not with the owner's calls, not by
// naming the waiting version in a post, not for a block of another account.
func TestAgentCannotChooseItsVersion(t *testing.T) {
	onEachTown(t, func(t *testing.T, w *town) {
		owner, other := w.long, w.mai
		owner.ok("POST", "/api/v1/catalog", obj{"text": weeklyBlock})
		s := owner.system
		key := s.session(s.pair("vm0"), "vm0-a")
		next := strings.ReplaceAll(weeklyBlock, "<b>", "<strong>")
		var made spec.MakeTemplateOutput
		if code := s.call(key, "POST", "/api/v1/templates", spec.MakeTemplateInput{Definition: json.RawMessage(next)}, &made); code >= 300 || !made.Waits || made.Version != 2 {
			t.Fatalf("propose: %d %+v", code, made)
		}
		path := "/api/v1/catalog/block/weekly-numbers"
		for _, c := range [][2]string{{"POST", path + "/use"}, {"POST", path + "/discard"}, {"DELETE", path}, {"POST", path + "/restore"}, {"GET", path}, {"GET", "/api/v1/catalog"},
			{"POST", "/api/v1/catalog"}, {"POST", "/api/v1/catalog/check"}, {"POST", "/api/v1/pages/preview"}, {"POST", "/api/v1/artifacts/pages"}, {"POST", "/api/v1/blocks/weekly-numbers/fill"}} {
			if code := s.call(key, c[0], c[1], obj{"version": 2, "text": next, "template": "weekly-numbers", "data": obj{"title": "x"}}, nil); code != 403 && code != 401 {
				t.Errorf("agent %s %s: %d", c[0], c[1], code)
			}
		}
		for _, at := range []spec.Attachment{
			{Template: "weekly-numbers", Version: 2, Data: []byte(`{"title":"Mine"}`)},
			{Template: "weekly-numbers", Version: 3, Data: []byte(`{"title":"Mine"}`)},
		} {
			if code := s.call(key, "POST", "/api/v1/posts", spec.ShowInput{Title: "Mine", NewThread: true, RetryID: fmt.Sprint("v", at.Version), Attachments: []spec.Attachment{at}}, nil); code < 400 {
				t.Errorf("an agent posted with version %d, which nobody chose: %d", at.Version, code)
			}
		}
		var out spec.ShowOutput
		if code := s.call(key, "POST", "/api/v1/posts", spec.ShowInput{Title: "Mine", NewThread: true, RetryID: "v0", Attachments: []spec.Attachment{{Template: "weekly-numbers", Data: []byte(`{"title":"Mine"}`)}}}, &out); code != 201 {
			t.Fatalf("post with the version in use: %d", code)
		}
		if text := jsonText(s.thread(out.ThreadID)); !strings.Contains(text, `"version":1`) || strings.Contains(text, `"version":2`) {
			t.Errorf("the page was not filled with version 1: %.300s", text)
		}
		checkOtherAccount(t, other, path)
		var item spec.CatalogItem
		b, _ := json.Marshal(owner.ok("GET", path, nil))
		_ = json.Unmarshal(b, &item)
		if item.Entry.Version != 1 || item.Entry.WaitingVersion != 2 {
			t.Errorf("after all that: in use %d, waiting %d", item.Entry.Version, item.Entry.WaitingVersion)
		}
	})
}

func checkOtherAccount(t *testing.T, other *person, path string) {
	t.Helper()
	// Another account: its agent's block of the same name is its own; ours is not seen, used or changed.
	if code, o := other.do(other.owner, "GET", path, nil); code != 404 {
		t.Errorf("another account reads the block: %d %v", code, o)
	}
	if code, _ := other.do(other.owner, "POST", "/api/v1/blocks/weekly-numbers/fill", obj{"data": obj{"title": "x"}}); code < 400 {
		t.Errorf("another account fills the block: %d", code)
	}
	if code, _ := other.do(other.owner, "POST", "/api/v1/pages/preview", obj{"template": "weekly-numbers", "data": obj{"title": "x"}}); code < 400 {
		t.Errorf("another account previews the block: %d", code)
	}
	if code, _ := other.do(other.owner, "POST", path+"/use", obj{"version": 2}); code != 404 {
		t.Errorf("another account chooses a version: %d", code)
	}
}

// A page keeps its block when the block changes or is removed: the same
// bytes, the same version, and an edit fills with the fields it was made with.
func TestOldPageKeepsItsBlock(t *testing.T) {
	onEachDB(t, nil, func(t *testing.T, s *system) {
		s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: weeklyBlock}, nil)
		var made spec.PublishOutput
		s.api("POST", "/api/v1/artifacts/pages", spec.PageNewInput{Title: "Report", Template: "weekly-numbers", Data: []byte(`{"title":"One"}`)}, &made)
		before := jsonText(s.thread(made.ArtifactID)["posts"])
		s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: strings.ReplaceAll(weeklyBlock, "<b>", "<strong>")}, nil)
		s.api("DELETE", "/api/v1/catalog/block/weekly-numbers", nil, nil)
		if after := jsonText(s.thread(made.ArtifactID)["posts"]); after != before {
			t.Errorf("the page changed:\n%s\n%s", before, after)
		}
		var ref media.FileRef
		for _, f := range viewFiles(t, s, made.ArtifactID) {
			ref = f
		}
		if code := s.call(s.owner, "GET", "/api/v1/files/"+ref.SHA256, nil, nil); code != 200 {
			t.Errorf("the filled file of a removed block: %d", code)
		}
		// The same edit twice: the second one is told a newer version is ready.
		edit := spec.PageSaveInput{BaseVersion: 1, Data: []byte(`{"title":"Two"}`)}
		if code, o := s.do(s.owner, "POST", "/api/v1/artifacts/"+made.ArtifactID+"/page", edit); code >= 300 {
			t.Errorf("editing a page of a removed block: %d %v", code, o)
		}
		if code, _ := s.do(s.owner, "POST", "/api/v1/artifacts/"+made.ArtifactID+"/page", edit); code != http.StatusConflict {
			t.Errorf("the same edit twice: %d", code)
		}
		if n := s.versions(made.ArtifactID); n != 2 {
			t.Errorf("%d versions", n)
		}
		if text := jsonText(s.thread(made.ArtifactID)); strings.Contains(text, `"version":2,"data":{"title":"Two"}`) {
			t.Error("the edit was filled with the newer version")
		}
		if code, _ := s.do(s.owner, "POST", "/api/v1/artifacts/pages", spec.PageNewInput{Template: "weekly-numbers", Data: []byte(`{"title":"New"}`)}); code < 400 {
			t.Errorf("a new page from a removed block: %d", code)
		}
	})
}

func viewFiles(t *testing.T, s *system, id string) []media.FileRef {
	t.Helper()
	var v spec.ThreadView
	s.api("GET", "/api/v1/threads/"+id, nil, &v)
	var out []media.FileRef
	var walk func(any)
	walk = func(x any) {
		switch x := x.(type) {
		case map[string]any:
			if f, ok := x["file"].(map[string]any); ok {
				b, _ := json.Marshal(f)
				var ref media.FileRef
				if json.Unmarshal(b, &ref) == nil && ref.SHA256 != "" {
					out = append(out, ref)
				}
			}
			for _, v := range x {
				walk(v)
			}
		case []any:
			for _, v := range x {
				walk(v)
			}
		}
	}
	for _, p := range v.Posts {
		for _, a := range p.Attachments {
			var data any
			_ = json.Unmarshal(a.Data, &data)
			walk(data)
		}
	}
	return out
}

// bigSample is a small definition whose sample fills to nearly 512 KB.
func bigSample(name string) string {
	rows := make([]obj, 100)
	for i := range rows {
		rows[i] = obj{"label": "x"}
	}
	b, _ := json.Marshal(obj{"name": name, "fields": []obj{{"name": "rows", "type": "list", "fields": []obj{{"name": "label", "type": "text"}}}},
		"html": "{{#rows}}<p>" + strings.Repeat("a", 5000) + "{{label}}</p>{{/rows}}", "sample": obj{"rows": rows}})
	return string(b)
}

// The list the Templates screen opens with stays a size a browser and a
// phone can take, whatever an agent has added: a page may hold 10 MB.
func TestCatalogListStaysSmall(t *testing.T) {
	if raceOn {
		t.Skip("sizes and times are measured without the race detector")
	}
	s := start(t)
	key := s.session(s.pair("vm0"), "vm0-a")
	const n = 40 // an account may hold 200
	for i := range n {
		def := bigSample(fmt.Sprintf("big-%d", i))
		if code := s.call(key, "POST", "/api/v1/templates", spec.MakeTemplateInput{Definition: json.RawMessage(def)}, nil); code >= 300 {
			t.Fatalf("add %d: %d (definition %d KB)", i, code, len(def)>>10)
		}
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	start := time.Now()
	code, _, body := s.raw("GET", "/api/v1/catalog", s.owner, nil, "")
	took := time.Since(start)
	runtime.ReadMemStats(&after)
	t.Logf("%d blocks of %d KB each as definition: the list is %.1f MB, took %v, allocated %.0f MB; 200 blocks: about %.0f MB",
		n, len(bigSample("big-0"))>>10, float64(len(body))/media.MB, took, float64(after.TotalAlloc-before.TotalAlloc)/media.MB, float64(len(body))/media.MB*200/n)
	if code != 200 || len(body) > 10*media.MB {
		t.Errorf("the list of %d blocks is %.1f MB (status %d); a whole page may hold 10 MB", n, float64(len(body))/media.MB, code)
	}
}

// slowBlock is the old, oversized fixture: nearly 64 KB of places in a list of 100 rows.
func slowBlock(name string) (def string, data json.RawMessage) {
	fields := make([]obj, 28)
	places := ""
	for i := range fields {
		fields[i] = obj{"name": fmt.Sprintf("c%d", i), "type": "text"}
		places += fmt.Sprintf("{{c%d}}", i)
	}
	rows := make([]obj, 100)
	for i := range rows {
		rows[i] = obj{}
	}
	data, _ = json.Marshal(obj{"rows": rows})
	b, _ := json.Marshal(obj{"name": name, "fields": []obj{{"name": "rows", "type": "list", "fields": fields}},
		"html": "{{#rows}}" + strings.Repeat(places, (60<<10)/len(places)) + "{{/rows}}", "sample": json.RawMessage(data)})
	return string(b), data
}

// A page of 20 of the largest blocks is checked and stored in the time a
// person waits for a save, while somebody else writes on the same database.
func TestPageOfTwentyLargestBlocks(t *testing.T) {
	if raceOn {
		t.Skip("sizes and times are measured without the race detector")
	}
	s := start(t)
	key := s.session(s.pair("vm0"), "vm0-a")
	def, data := slowBlock("slow-block")
	if code := s.call(key, "POST", "/api/v1/templates", spec.MakeTemplateInput{Definition: json.RawMessage(def)}, nil); code != 400 {
		t.Fatalf("oversized block: %d", code)
	}
	var block obj
	if err := json.Unmarshal([]byte(def), &block); err != nil {
		t.Fatal(err)
	}
	block["fields"] = append(block["fields"].([]any), obj{"name": "title", "type": "text"})
	markup := "{{#rows}}" + strings.Repeat("{{c0}}", 199) + "{{/rows}}" + strings.Repeat("{{title}}", 99)
	block["html"] = markup + strings.Repeat("x", (64<<10)-len(markup))
	def = string(mustJSON(block))
	if code := s.call(key, "POST", "/api/v1/templates", spec.MakeTemplateInput{Definition: json.RawMessage(def)}, nil); code >= 300 {
		t.Fatalf("add: %d", code)
	}
	blocks := make([]obj, 20)
	for i := range blocks {
		blocks[i] = obj{"block": "slow-block", "value": json.RawMessage(data)}
	}
	layout, _ := json.Marshal(obj{"$pages": []obj{{"id": "one", "title": "One", "blocks": blocks}}})
	// Somebody else writes all the time.
	stop := make(chan struct{})
	var wg sync.WaitGroup
	var writes int
	var slowest time.Duration
	wg.Go(func() {
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			at := time.Now()
			code, _ := s.do(s.owner, "POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: strings.Replace(weeklyBlock, "weekly-numbers", fmt.Sprintf("other-%d", i%150), 1)})
			if code >= 300 && code != http.StatusBadRequest { // 50 versions a name: a plain refusal
				t.Errorf("the other writer: %d", code)
				return
			}
			writes++
			slowest = max(slowest, time.Since(at))
		}
	})
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	at := time.Now()
	var out spec.ShowOutput
	code := s.call(key, "POST", "/api/v1/posts", spec.ShowInput{Title: "Twenty", NewThread: true, RetryID: "twenty", Attachments: []spec.Attachment{{Template: "@pages", Data: layout}}}, &out)
	took := time.Since(at)
	runtime.ReadMemStats(&after)
	close(stop)
	wg.Wait()
	t.Logf("a page of 20 of the slowest blocks: status %d, %v, %.0f MB allocated; the other writer saved %d blocks, its slowest save took %v",
		code, took, float64(after.TotalAlloc-before.TotalAlloc)/media.MB, writes, slowest)
	if code >= 300 {
		t.Fatalf("post: %d", code)
	}
	var more []byte
	at = time.Now()
	_, _, more = s.raw("POST", "/api/v1/pages/preview", s.owner, nil, string(mustJSON(obj{"template": "slow-block", "data": json.RawMessage(data)})))
	t.Logf("one preview of that block (sent after every pause in typing): %v, %d KB", time.Since(at), len(more)>>10)
	if took > 3*time.Second {
		t.Errorf("the page took %v, and a person waits for it", took)
	}
}

func mustJSON(v any) []byte { b, _ := json.Marshal(v); return bytes.TrimSpace(b) }
