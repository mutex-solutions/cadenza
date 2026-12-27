package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/template"
)

// rawJSON writes JSON the way an agent may: "<" stays "<", so 64 KB of HTML
// take 64 KB of the 256 KB a definition may have.
func rawJSON(v any) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	return bytes.TrimSpace(b.Bytes())
}

// largestBlock is a block at every size limit at once: 64 KB of HTML, 32 KB
// of CSS, 64 KB of script, 100 rows, a definition near 256 KB. With tags the
// HTML is made of the shortest tags; without, of plain text.
func largestBlock(name string, tags bool, label int) (def, data []byte) {
	html := strings.Repeat("plain text ", (62<<10)/11)
	if tags {
		html = strings.Repeat("<b>", (62<<10)/3)
	}
	rows := make([]obj, 100)
	for i := range rows {
		rows[i] = obj{"label": strings.Repeat("y", label)}
	}
	data = rawJSON(obj{"title": "Largest", "rows": rows})
	def = rawJSON(obj{"name": name, "use_for": "The largest block the limits allow",
		"fields": []obj{{"name": "title", "type": "text"}, {"name": "rows", "type": "list", "fields": []obj{{"name": "label", "type": "text"}}}},
		"html":   html + "<h2>{{title}}</h2>{{#rows}}<p>{{label}}</p>{{/rows}}", "css": strings.Repeat("p{margin:0}", (31<<10)/11), "script": strings.Repeat("//x\n", 15<<10), "sample": json.RawMessage(data)})
	return def, data
}

// otherWriter saves a draft and removes it, all the time, on the same database, as a second
// person does. It returns what to call to end it and read its numbers.
func otherWriter(t *testing.T, s *system) func() (int, time.Duration) {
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
			code, o := s.do(s.owner, "POST", "/api/v1/drafts", spec.DraftInput{Title: fmt.Sprint("Other ", i), Body: "Written meanwhile"})
			if code < 300 {
				code, o = s.do(s.owner, "DELETE", "/api/v1/drafts/"+str(o, "id"), nil)
			}
			if code >= 300 {
				t.Errorf("the other writer: %d %v", code, o)
				return
			}
			writes += 2
			slowest = max(slowest, time.Since(at))
		}
	})
	return func() (int, time.Duration) { close(stop); wg.Wait(); return writes, slowest }
}

// Measure 2 again with inputs the repair's test does not use: a page of 20
// blocks of the largest allowed size, on SQLite, while a second person writes.
func TestSecondPageOfTwentyLargestBlocks(t *testing.T) {
	if raceOn {
		t.Skip("sizes and times are measured without the race detector")
	}
	for _, shape := range []struct {
		name string
		tags bool
	}{{"plain text", false}, {"the shortest tags", true}} {
		t.Run(shape.name, func(t *testing.T) {
			s := start(t)
			key := s.session(s.pair("vm0"), "vm0-a")
			def, data := largestBlock("largest-block", shape.tags, 90) // 20 of them fit the 256 KB a page's data may have
			at := time.Now()
			if code, _, o := s.raw("POST", "/api/v1/templates", key, nil, `{"definition":`+string(def)+`}`); code >= 300 {
				t.Fatalf("add (definition %d KB): %d %s", len(def)>>10, code, o)
			}
			added := time.Since(at)
			blocks := make([]obj, 20)
			for i := range blocks {
				blocks[i] = obj{"block": "largest-block", "value": json.RawMessage(data)}
			}
			layout := rawJSON(obj{"$pages": []obj{{"id": "one", "title": "One", "blocks": blocks}}})
			end := otherWriter(t, s)
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			at = time.Now()
			code, o := s.do(key, "POST", "/api/v1/posts", spec.ShowInput{Title: "Twenty", NewThread: true, RetryID: "twenty", Attachments: []spec.Attachment{{Template: "@pages", Data: layout}}})
			took := time.Since(at)
			runtime.ReadMemStats(&after)
			at = time.Now()
			pcode, _, preview := s.raw("POST", "/api/v1/pages/preview", s.owner, nil, string(rawJSON(obj{"template": "largest-block", "data": json.RawMessage(data)})))
			previewTook := time.Since(at)
			writes, slowest := end()
			t.Logf("definition %d KB, data %d KB, adding it %v; the page of 20 (request %d KB): status %d, %v, %.0f MB allocated; one preview: status %d, %v, %d KB; the other writer wrote %d times, its slowest save and removal %v",
				len(def)>>10, len(data)>>10, added, len(layout)>>10, code, took, float64(after.TotalAlloc-before.TotalAlloc)/media.MB, pcode, previewTook, len(preview)>>10, writes, slowest)
			if code >= 300 {
				t.Fatalf("post: %d %v", code, o)
			}
			if took > 3*time.Second {
				t.Errorf("the page took %v, and a person waits for it", took)
			}
			if previewTook > 300*time.Millisecond {
				t.Errorf("one preview took %v; one is sent after every pause in typing", previewTook)
			}
			if slowest > time.Second {
				t.Errorf("the other writer waited %v for one save", slowest)
			}
		})
	}
}

// Measure 3 again: the lists with the 200 blocks an account may hold, each
// of the largest allowed size, on SQLite, while a second person writes. The
// person's list opens the Templates screen; an agent asks for its list
// before it writes a page.
func TestSecondListsOfTwoHundredLargestBlocks(t *testing.T) {
	if raceOn {
		t.Skip("sizes and times are measured without the race detector")
	}
	for _, shape := range []struct {
		name string
		tags bool
	}{{"plain text", false}, {"the shortest tags", true}} {
		t.Run(shape.name, func(t *testing.T) {
			s := start(t)
			key := s.session(s.pair("vm0"), "vm0-a")
			const n = 200
			at := time.Now()
			var size int
			for i := range n {
				def, _ := largestBlock(fmt.Sprintf("largest-%03d", i), shape.tags, 440)
				size = len(def)
				if code, _, o := s.raw("POST", "/api/v1/templates", key, nil, `{"definition":`+string(def)+`}`); code >= 300 {
					t.Fatalf("add %d: %d %s", i, code, o)
				}
			}
			t.Logf("%d blocks of %d KB each were added in %v", n, size>>10, time.Since(at))
			end := otherWriter(t, s)
			for _, list := range []struct{ who, path, token string }{{"the person's Templates list", "/api/v1/catalog", s.owner}, {"the agent's list", "/api/v1/templates", key}} {
				var before, after runtime.MemStats
				runtime.ReadMemStats(&before)
				at := time.Now()
				code, _, body := s.raw("GET", list.path, list.token, nil, "")
				took := time.Since(at)
				runtime.ReadMemStats(&after)
				t.Logf("%s with %d blocks: status %d, %.2f MB, %v, %.0f MB allocated (the other writer's allocations are in it)", list.who, n, code, float64(len(body))/media.MB, took, float64(after.TotalAlloc-before.TotalAlloc)/media.MB)
				if code != 200 || len(body) > 10*media.MB {
					t.Errorf("%s is %.1f MB (status %d); a whole page may hold 10 MB", list.who, float64(len(body))/media.MB, code)
				}
				if took > 3*time.Second {
					t.Errorf("%s took %v", list.who, took)
				}
				if n := strings.Count(string(body), `"largest-`); n < 200 {
					t.Errorf("%s names %d of the 200 blocks", list.who, n)
				}
			}
			writes, slowest := end()
			t.Logf("the other writer wrote %d times meanwhile, its slowest save and removal %v", writes, slowest)
			if slowest > time.Second {
				t.Errorf("the other writer waited %v for one save", slowest)
			}
		})
	}
}

// Finding 4 with other inputs: a block record of a caller is not kept in a
// picture, a file or a gallery of a page either, and the person's own note
// cannot name a version that waits, another block, or pictures the server
// did not put there.
func TestSecondBlockRecordOfACaller(t *testing.T) {
	s := start(t)
	key := s.session(s.pair("vm0"), "vm0-a")
	s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: weeklyBlock}, nil)
	s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: strings.Replace(strings.ReplaceAll(weeklyBlock, "<b>", "<i>"), "weekly-numbers", "other-numbers", 1)}, nil)
	var made spec.MakeTemplateOutput
	if code := s.call(key, "POST", "/api/v1/templates", spec.MakeTemplateInput{Definition: json.RawMessage(strings.ReplaceAll(weeklyBlock, "<b>", "<strong>"))}, &made); code >= 300 || !made.Waits {
		t.Fatalf("propose: %d %+v", code, made)
	}
	lie := &media.BlockUse{Name: "weekly-numbers", Version: made.Version, Data: json.RawMessage(`{"title":"never filled"}`)}
	in := func(block string, value func(media.FileRef) any) func(media.FileRef) spec.Attachment {
		return func(f media.FileRef) spec.Attachment {
			return spec.Attachment{Template: "@pages", Data: rawJSON(obj{"$pages": []obj{{"id": "one", "title": "One", "blocks": []obj{{"block": block, "value": value(f)}}}}})}
		}
	}
	for name, attachment := range map[string]func(media.FileRef) spec.Attachment{
		"a file block": in("file", func(f media.FileRef) any { return obj{"file": f} }),
		"a gallery":    in("gallery", func(f media.FileRef) any { return []obj{{"file": f}} }),
		"a comparison": in("compare", func(f media.FileRef) any { return obj{"before": obj{"file": f}, "after": obj{"file": f}} }),
		"a web page":   in("webpage", func(f media.FileRef) any { return obj{"file": f, "title": "Mine"} }),
		"its own block": func(f media.FileRef) spec.Attachment {
			return spec.Attachment{Template: "webpage", Data: rawJSON(obj{"file": f})}
		},
	} {
		page := s.uploadAs(key, "page.html", []byte("<p>written by the agent, "+name))
		if name == "a gallery" || name == "a comparison" {
			page = s.uploadTyped(key, "shot.png", media.TypePNG, screenshot(t, 30, 30))
		}
		page.Block = lie
		code, out := s.do(key, "POST", "/api/v1/posts", spec.ShowInput{Title: "Mine, " + name, NewThread: true, RetryID: "lie " + name, Attachments: []spec.Attachment{attachment(page)}})
		t.Logf("%s: %d %v", name, code, out["error"])
		if code >= 400 {
			continue
		}
		if text := jsonText(s.thread(str(out, "thread"))); strings.Contains(text, "never filled") {
			t.Errorf("%s: the agent's file is stored as block weekly-numbers, version %d, with data the server never filled", name, made.Version)
		}
	}
	// An upload with a record.
	page := s.uploadAs(s.owner, "page.html", []byte("<p>written by a caller"))
	page.Block = lie
	if code, _ := s.do(s.owner, "POST", "/api/v1/artifacts/uploads", obj{"title": "Mine", "files": []media.FileRef{page}}); code < 400 {
		t.Errorf("an upload with a block record: %d", code)
	}
	// The person's own note: only the record the server wrote for this file.
	var filled media.FileRef
	s.api("POST", "/api/v1/blocks/weekly-numbers/fill", spec.BlockFillInput{Data: []byte(`{"title":"One"}`)}, &filled)
	shot := s.uploadTyped(s.owner, "shot.png", media.TypePNG, screenshot(t, 20, 20))
	for name, change := range map[string]func(f *media.FileRef){
		"the version that waits":       func(f *media.FileRef) { f.Block.Version = made.Version },
		"another block of theirs":      func(f *media.FileRef) { f.Block.Name = "other-numbers" },
		"a picture the fill never had": func(f *media.FileRef) { f.Block.Pictures = []media.DrawingImage{shot.DrawingImage()} },
		"a page they wrote themselves": func(f *media.FileRef) {
			own := s.uploadAs(s.owner, "own.html", []byte("<p>own"))
			own.Block = f.Block
			*f = own
		},
		"the same fields in other order": func(f *media.FileRef) { f.Block.Data = []byte(`{ "title" : "One" }`) },
	} {
		f := filled
		b := *filled.Block
		f.Block = &b
		change(&f)
		code, o := s.do(s.owner, "POST", "/api/v1/drafts", spec.DraftInput{Title: "Notes " + name, Body: "Notes", Files: []media.FileRef{f}})
		t.Logf("a note with %s: %d %v", name, code, o["message"])
		if code < 400 && name != "the same fields in other order" {
			t.Errorf("a note with %s was accepted: %d", name, code)
		}
	}
	if code, o := s.do(s.owner, "POST", "/api/v1/drafts", spec.DraftInput{Title: "Notes", Body: "Notes", Files: []media.FileRef{filled}}); code >= 300 {
		t.Errorf("the note with the record as the server wrote it: %d %v", code, o)
	}
}

const reportTemplate = `{"name":"status-report","use_for":"Reports","guide":"Add numbers","slots":[{"block":"text","name":"summary","required":true}],"example":{"summary":"Example"}}`

// Findings 8 to 11 with other inputs: a template instead of a block, a
// block an agent added, the same definition written another way.
func TestSecondPasteAndRetry(t *testing.T) {
	s := start(t)
	key := s.session(s.pair("vm0"), "vm0-a")
	// 11: the same definition, keys in another order and other spaces, from an agent and from the person.
	var first, second, third spec.MakeTemplateOutput
	reordered := `{ "sample":{"title":"First"}, "html":"<b>{{title}}</b>", "fields":[{"name":"title","required":true,"type":"text"}], "use_for":"Mondays", "name":"weekly-numbers" }`
	s.call(key, "POST", "/api/v1/templates", spec.MakeTemplateInput{Definition: json.RawMessage(weeklyBlock)}, &first)
	s.call(key, "POST", "/api/v1/templates", spec.MakeTemplateInput{Definition: json.RawMessage(reordered)}, &second)
	s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: reordered}, &third)
	if first.Version != 1 || second.Version != 1 || second.Waits || third.Version != 1 {
		t.Errorf("the same block written another way: versions %d, %d, %d (waits: %v)", first.Version, second.Version, third.Version, second.Waits)
	}
	// 11 for a template: twice by the agent, then pasted by the person.
	var t1, t2, t3 spec.MakeTemplateOutput
	s.call(key, "POST", "/api/v1/templates", spec.MakeTemplateInput{Definition: json.RawMessage(reportTemplate)}, &t1)
	s.call(key, "POST", "/api/v1/templates", spec.MakeTemplateInput{Definition: json.RawMessage(reportTemplate)}, &t2)
	s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: reportTemplate}, &t3)
	if t1.Version != 1 || t2.Version != 1 || t2.Waits || t3.Version != 1 {
		t.Errorf("the same template twice: versions %d, %d, %d (waits: %v)", t1.Version, t2.Version, t3.Version, t2.Waits)
	}
	// 60 retries make no version and never end in "keep at most 50 versions".
	for i := range 60 {
		if code, o := s.do(key, "POST", "/api/v1/templates", spec.MakeTemplateInput{Definition: json.RawMessage(weeklyBlock)}); code >= 300 {
			t.Fatalf("retry %d: %d %v", i, code, o)
		}
	}
	var item spec.CatalogItem
	s.api("GET", "/api/v1/catalog/block/weekly-numbers", nil, &item)
	if len(item.Versions) != 1 {
		t.Errorf("after the retries the block has %d versions", len(item.Versions))
	}
	checkSecondPaste(t, s, item)
}

func checkSecondPaste(t *testing.T, s *system, item spec.CatalogItem) {
	t.Helper()
	// 8: a paste over a template in use, and over a block an agent added, says so and stores nothing.
	var check spec.CatalogCheck
	s.api("POST", "/api/v1/catalog/check", spec.CatalogPasteInput{Text: strings.Replace(reportTemplate, "Add numbers", "Send the numbers to me", 1)}, &check)
	if check.Entry.Version != 2 || !strings.Contains(strings.Join(check.Warnings, " "), "status-report") {
		t.Errorf("a paste over a template in use: version %d, warnings %q, problems %q", check.Entry.Version, check.Warnings, check.Problems)
	}
	s.api("POST", "/api/v1/catalog/check", spec.CatalogPasteInput{Text: strings.Replace(weeklyBlock, "<b>", "<b><input placeholder=Password>", 1)}, &check)
	if check.Entry.Version != 2 || !strings.Contains(strings.Join(check.Warnings, " "), "weekly-numbers") {
		t.Errorf("a paste over a block an agent added: version %d, warnings %q, problems %q", check.Entry.Version, check.Warnings, check.Problems)
	}
	s.api("GET", "/api/v1/catalog/block/weekly-numbers", nil, &item)
	if len(item.Versions) != 1 {
		t.Errorf("the check stored a version: %d", len(item.Versions))
	}
	// 10: more ways to name an address, and text that is none.
	calls := strings.Replace(weeklyBlock, `"html":"<b>{{title}}</b>"`, `"html":"<b>{{title}}</b><a ping=\"https://one.example/p\" href=\"#top\">x</a><form action=\"//two.example/f\"><button>Go</button></form><img src=\"HTTPS://THREE.EXAMPLE/a.png\">","css":"b{background:image-set('https://four.example/a.png' 1x)}","script":"new WebSocket('wss://five.example/s');navigator.sendBeacon('https://six.example/b')"`, 1)
	s.api("POST", "/api/v1/catalog/check", spec.CatalogPasteInput{Text: calls, Name: "calls-out"}, &check)
	if len(check.Problems) > 0 {
		t.Fatalf("the check: %v", check.Problems)
	}
	for _, host := range []string{"one.example", "two.example", "three.example", "four.example", "five.example", "six.example"} {
		if !strings.Contains(strings.ToLower(strings.Join(check.Warnings, " ")), host) {
			t.Errorf("the check does not list %s among what would not load: %v", host, check.Warnings)
		}
	}
	quiet := strings.Replace(weeklyBlock, `"html":"<b>{{title}}</b>"`, `"html":"<b>{{title}}</b><p>Half: 1//2</p>","script":"//rounding: see the notes\nvar half = 1 / 2 //same-as-above\n"`, 1)
	s.api("POST", "/api/v1/catalog/check", spec.CatalogPasteInput{Text: quiet, Name: "calls-nothing"}, &check)
	if len(check.Warnings) > 0 || len(check.Problems) > 0 {
		t.Errorf("a block that names no address is told that something would not load: %q %q", check.Warnings, check.Problems)
	}
	// 9: a removed template name.
	s.api("DELETE", "/api/v1/catalog/template/status-report", nil, nil)
	s.api("POST", "/api/v1/catalog/check", spec.CatalogPasteInput{Text: reportTemplate}, &check)
	code, _ := s.do(s.owner, "POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: reportTemplate})
	if (len(check.Problems) == 0) != (code < 400) {
		t.Errorf("the check of a removed template name: problems %q, saving it answers %d", check.Problems, code)
	}
}

// What a person does with a page after its block moved on: their own edit
// keeps the version the page was made with, also for a page an agent made,
// for a block inside a page of several blocks, and after the block is removed.
func TestSecondEditOfAnOldPage(t *testing.T) {
	s := start(t)
	key := s.session(s.pair("vm0"), "vm0-a")
	s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: weeklyBlock}, nil)
	layout := func(title string) json.RawMessage {
		return rawJSON(obj{"$pages": []obj{{"id": "one", "title": "One", "blocks": []obj{{"block": "text", "value": "Before"}, {"block": "weekly-numbers", "value": obj{"title": title}}, {"block": "weekly-numbers", "value": obj{"title": title + " again"}}}}}})
	}
	var out spec.ShowOutput
	if code := s.call(key, "POST", "/api/v1/posts", spec.ShowInput{Title: "By the agent", NewThread: true, RetryID: "old", Attachments: []spec.Attachment{{Template: "@pages", Data: layout("One")}}}, &out); code != 201 {
		t.Fatalf("post: %d", code)
	}
	s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: strings.ReplaceAll(weeklyBlock, "<b>", "<strong>")}, nil)
	s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: strings.ReplaceAll(weeklyBlock, "<b>", "<em>")}, nil)
	s.api("DELETE", "/api/v1/catalog/block/weekly-numbers", nil, nil)
	if code, o := s.do(s.owner, "POST", "/api/v1/artifacts/"+out.ThreadID+"/page", spec.PageSaveInput{BaseVersion: 1, Data: layout("Two")}); code >= 300 {
		t.Fatalf("the person's edit of an old page of a removed block: %d %v", code, o)
	}
	n := 0
	for _, f := range viewFiles(t, s, out.ThreadID) {
		if f.Block == nil || !strings.Contains(string(f.Block.Data), "Two") {
			continue // the first version of the page
		}
		n++
		if f.Block.Version != 1 {
			t.Errorf("the edit was filled with version %d; the page was made with version 1", f.Block.Version)
		}
		var where struct {
			URL string `json:"url"`
		}
		s.api("GET", "/api/v1/files/"+f.SHA256, nil, &where)
		code, _, body := s.raw("GET", strings.TrimPrefix(where.URL, s.url), s.owner, nil, "")
		if code != 200 || !strings.Contains(string(body), "<b>Two") {
			t.Errorf("the filled file: %d %.80s", code, body)
		}
	}
	if n != 2 {
		t.Errorf("%d filled blocks on the page, want 2", n)
	}
}

// A note keeps its filled block when the block moves on: the person saves
// the note's draft again, with the file as the server gave it, after a new
// version is in use and after the block is removed.
func TestSecondNoteKeepsItsBlockAfterANewVersion(t *testing.T) {
	s := start(t)
	s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: weeklyBlock}, nil)
	var f media.FileRef
	s.api("POST", "/api/v1/blocks/weekly-numbers/fill", spec.BlockFillInput{Data: []byte(`{"title":"One"}`)}, &f)
	var draft spec.DraftOutput
	s.api("POST", "/api/v1/drafts", spec.DraftInput{Title: "Notes", Body: "![Numbers](" + f.Name + ")", Files: []media.FileRef{f}}, &draft)
	for _, step := range []struct {
		what string
		do   func()
	}{
		{"a new version is in use", func() {
			s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: strings.ReplaceAll(weeklyBlock, "<b>", "<strong>")}, nil)
		}},
		{"the block is removed", func() { s.api("DELETE", "/api/v1/catalog/block/weekly-numbers", nil, nil) }},
	} {
		step.do()
		code, o := s.do(s.owner, "POST", "/api/v1/drafts", spec.DraftInput{ID: draft.ID, Revision: &draft.Revision, Title: "Notes", Body: "One more line\n\n![Numbers](" + f.Name + ")", Files: []media.FileRef{f}})
		if code >= 300 {
			t.Errorf("after %s the person cannot save the note that holds the block as it was filled: %d %v", step.what, code, o["error"])
			continue
		}
		draft.Revision = int64(o["revision"].(float64))
	}
}

// A block may call a field "file". A page made with it is a page like any
// other: the check a server runs on a copy it receives takes its view.
func TestSecondBlockWithAFieldCalledFile(t *testing.T) {
	s := start(t)
	s.api("POST", "/api/v1/catalog", spec.CatalogPasteInput{Text: `{"name":"file-card","use_for":"One file and what it is","fields":[{"type":"text","name":"file"},{"type":"text","name":"what"}],"html":"<b>{{file}}</b> {{what}}","sample":{"file":"plan.pdf","what":"The plan"}}`}, nil)
	layout := rawJSON(obj{"$pages": []obj{{"id": "one", "title": "One", "blocks": []obj{{"block": "file-card", "value": obj{"file": "notes.txt", "what": "Notes"}}}}}})
	for name, in := range map[string]spec.PageNewInput{
		"a page of the block":        {Title: "Card", Template: "file-card", Data: []byte(`{"file":"notes.txt","what":"Notes"}`)},
		"a page with several blocks": {Title: "Cards", Template: "@pages", Data: layout},
	} {
		var made spec.PublishOutput
		s.api("POST", "/api/v1/artifacts/pages", in, &made)
		var v spec.ThreadView
		s.api("GET", "/api/v1/threads/"+made.ArtifactID, nil, &v)
		view := v.Posts[0].Attachments[0].Data
		err := template.CheckViewFiles(view, func(f media.FileRef) error { return f.Validate() })
		if err != nil {
			t.Errorf("%s: a server that receives a copy of it refuses the view: %v\n%.400s", name, err, view)
		}
	}
}
