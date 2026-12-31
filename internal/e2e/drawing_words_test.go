package e2e

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// besideDrawing is a post with a drawing in it: what is given with the file.
type besideDrawing struct {
	name     string
	summary  string
	note     string // the text of the note template
	markdown string // a Markdown file, which only the CLI reads
	more     string // a second file: "picture" or "drawing"
	review   bool
	silent   bool // no words inside the drawing

	kind        string
	text        string // the text of the post
	attachments []string
}

const (
	drawnWord  = "Tamarind" // the word inside the drawing
	givenWords = "How a **parcel** travels."
)

var besideDrawings = []besideDrawing{
	{name: "nothing", kind: spec.KindDrawing, text: drawnWord, attachments: []string{"flow.excalidraw"}},
	{name: "blank words", summary: " \n ", kind: spec.KindDrawing, text: drawnWord, attachments: []string{"flow.excalidraw"}},
	{name: "a summary", summary: givenWords, kind: spec.KindDrawing, text: givenWords, attachments: []string{"flow.excalidraw"}},
	{name: "a review", summary: givenWords, review: true, kind: spec.KindDrawing, text: givenWords, attachments: []string{"flow.excalidraw"}},
	{name: "a Markdown file", markdown: givenWords, kind: spec.KindDrawing, text: givenWords, attachments: []string{"flow.excalidraw"}},
	{name: "a summary and a Markdown file", summary: "First.", markdown: givenWords, kind: spec.KindDrawing, text: "First.\n\n" + givenWords,
		attachments: []string{"flow.excalidraw"}},
	{name: "a long Markdown file", markdown: givenWords + strings.Repeat(" More", spec.MaxSummary), kind: "post",
		attachments: []string{"flow.excalidraw", "note"}},
	{name: "a note", note: givenWords, kind: "post", attachments: []string{"flow.excalidraw", "note"}},
	{name: "a note and a summary", note: givenWords, summary: "First.", kind: "post", text: "First.", attachments: []string{"flow.excalidraw", "note"}},
	{name: "a picture", summary: givenWords, more: "picture", kind: "post", text: givenWords, attachments: []string{"flow.excalidraw", "photo"}},
	{name: "another drawing", summary: givenWords, more: "drawing", kind: "post", text: givenWords, attachments: []string{"flow.excalidraw", "other.excalidraw"}},
}

func (c besideDrawing) scene() []byte {
	if c.silent {
		return sceneSaying("")
	}
	return sceneSaying(drawnWord)
}

func sceneSaying(word string) []byte {
	return []byte(`{"type":"excalidraw","elements":[{"id":"a","type":"text","text":"` + word + `"}]}`)
}

// withDrawing posts c one way, as a version of artifact unless that is empty,
// and returns the artifact.
type withDrawing func(t *testing.T, c besideDrawing, artifact string, base int) string

// postArgs writes what c gives into files and is the command that posts them.
func (s *system) postArgs(c besideDrawing, retry string) []string {
	s.file("flow.excalidraw", c.scene())
	args := []string{"post", "flow.excalidraw", "--title", "Flow", "--retry-id", retry}
	switch c.more {
	case "picture":
		s.file("photo.png", screenshot(s.t, 8, 8))
		args = append(args, "photo.png")
	case "drawing":
		s.file("other.excalidraw", sceneSaying("Fern"))
		args = append(args, "other.excalidraw")
	}
	if c.markdown != "" {
		s.file("trip.md", []byte(c.markdown))
		args = append(args, "trip.md")
	}
	if c.summary != "" {
		args = append(args, "--summary", c.summary)
	}
	if c.note != "" {
		data, _ := json.Marshal(obj{"body": c.note})
		args = append(args, "--template", "note", "--data", string(data))
	}
	if c.review {
		args = append(args, "--review")
	}
	return args
}

func drawingPosters(s *system, a agent) map[string]withDrawing {
	s.env["CLAUDE_CODE_SESSION_ID"] = "e2e-session"
	s.mustCadenza("login", s.url)
	n := 0
	refs := func(c besideDrawing) []media.FileRef {
		out := []media.FileRef{s.uploadTyped(a.key, "flow.excalidraw", media.TypeOctetStream, c.scene())}
		switch c.more {
		case "picture":
			out = append(out, s.uploadTyped(a.key, "photo.png", media.TypePNG, screenshot(s.t, 8, 8)))
		case "drawing":
			out = append(out, s.uploadTyped(a.key, "other.excalidraw", media.TypeOctetStream, sceneSaying("Fern")))
		}
		return out
	}
	return map[string]withDrawing{
		"CLI": func(_ *testing.T, c besideDrawing, artifact string, _ int) string {
			n++
			args := s.postArgs(c, fmt.Sprint("cli", n))
			if artifact != "" {
				args = append(args, "--artifact", artifact)
			}
			return str(s.mustCadenza(args...), "thread")
		},
		"MCP": func(t *testing.T, c besideDrawing, artifact string, base int) string {
			args := obj{"title": "Flow", "summary": c.summary, "file_refs": refs(c), "review": c.review}
			if c.note != "" {
				args["template"], args["data"] = "note", obj{"body": c.note}
			}
			if artifact != "" {
				args["thread_id"], args["base_version"] = artifact, base
			} else {
				args["new_thread"] = true
			}
			var out struct {
				Result struct{ Content []struct{ Text string } }
			}
			var show spec.ShowOutput
			raw := s.mcp(a, "tools/call", obj{"name": "post", "arguments": args})
			if json.Unmarshal([]byte(raw), &out) != nil || len(out.Result.Content) != 1 || json.Unmarshal([]byte(out.Result.Content[0].Text), &show) != nil {
				t.Fatalf("post by MCP: %.300s", raw)
			}
			return show.ThreadID
		},
		"API": func(_ *testing.T, c besideDrawing, artifact string, base int) string {
			n++
			in := spec.ShowInput{Title: "Flow", Summary: c.summary, Review: c.review, RetryID: fmt.Sprint("api", n), ThreadID: artifact, NewThread: artifact == "", BaseVersion: base}
			if c.note != "" {
				data, _ := json.Marshal(obj{"body": c.note})
				in.Attachments = append(in.Attachments, spec.Attachment{Template: "note", Data: data})
			}
			for _, f := range refs(c) {
				in.Attachments = append(in.Attachments, spec.Attachment{File: &f})
			}
			return str(s.must(a.key, "POST", "/api/v1/posts", in), "thread")
		},
	}
}

func (s *system) posts(id string) []spec.PostView {
	s.t.Helper()
	var v spec.ThreadView
	s.api("GET", "/api/v1/threads/"+id, nil, &v)
	return v.Posts
}

func (s *system) finds(id, word string) bool {
	s.t.Helper()
	for _, it := range list(s.must(s.owner, "GET", "/api/v1/library?q="+word, nil), "items") {
		if it["id"] == id {
			return true
		}
	}
	return false
}

// checkBeside is what the artifact of c says, holds and is found by.
func (s *system) checkBeside(t *testing.T, id string, c besideDrawing) {
	t.Helper()
	p := s.posts(id)[0]
	if p.Summary != c.text {
		t.Errorf("text %.80q, want %.80q", p.Summary, c.text)
	}
	if given := c.text != "" && c.text != drawnWord; given != (p.SummaryHTML != "") {
		t.Errorf("shown text %q", p.SummaryHTML)
	}
	var got []string
	for _, at := range p.Attachments {
		if at.File != nil {
			got = append(got, strings.TrimSuffix(strings.TrimSuffix(at.File.Name, ".webp"), ".png"))
		} else {
			got = append(got, at.Template)
		}
	}
	slices.Sort(got)
	if !slices.Equal(got, c.attachments) {
		t.Errorf("attachments %v, want %v", got, c.attachments)
	}
	if kind := s.thread(id)["thread"].(map[string]any)["kind"]; kind != c.kind {
		t.Errorf("kind %v, want %s", kind, c.kind)
	}
	if c.kind == spec.KindDrawing && !s.finds(id, drawnWord) {
		t.Error("the word inside the drawing is not found")
	}
	if s.finds(id, "drawing_words") || s.finds(id, "words") {
		t.Error("found by the name of what is stored with it")
	}
	if strings.Contains(c.summary+c.markdown+c.note, "parcel") && !s.finds(id, "parcel") {
		t.Error("the given word is not found")
	}
}

// What an agent writes beside a drawing is the text of the post, as beside
// any other file. The drawing's own words are it only when nothing was given,
// and the library finds the drawing by both.
func TestWordsGivenBesideADrawingAreKept(t *testing.T) {
	onEachDB(t, []string{spec.FeatureDrawings}, func(t *testing.T, s *system) {
		s.shows = spec.FeatureDrawings
		posters := drawingPosters(s, s.agentOn(s.pair("vm0"), "maker"))
		for _, way := range []string{"CLI", "MCP", "API"} {
			for _, c := range besideDrawings {
				if c.markdown != "" && way != "CLI" {
					continue
				}
				t.Run(way+"/"+c.name, func(t *testing.T) {
					id := posters[way](t, c, "", 0)
					s.checkBeside(t, id, c)
				})
			}
		}
	})
}

// drawingViews are the pictures an app makes of a drawing.
func (s *system) drawingViews() spec.DrawingViews {
	s.t.Helper()
	put := func(name, typ, b string) media.FileRef { return s.uploadTyped(s.owner, name, typ, []byte(b)) }
	return spec.DrawingViews{Box: []float64{0, 0, 120, 120}, PNG: put("map.png", media.TypePNG, "pixels"),
		SVG: put("map.svg", media.TypeOctetStream, "<svg/>"), SVGDark: put("dark.svg", media.TypeOctetStream, "<svg><path/></svg>")}
}

// saveDrawing is the owner's change of a drawing, which then says word.
func (s *system) saveDrawing(id string, base int, word string) {
	s.t.Helper()
	s.must(s.owner, "POST", "/api/v1/artifacts/"+id+"/drawing", spec.DrawingSaveInput{BaseVersion: base, DrawingInput: spec.DrawingInput{
		DrawingViews: s.drawingViews(), File: s.uploadTyped(s.owner, "flow.excalidraw", media.TypeOctetStream, sceneSaying(word))}})
}

// A new version has the words given with it, and none of the one before, as
// any post. A change of the shapes keeps the words: nobody gave others.
func TestWordsBesideADrawingInLaterVersions(t *testing.T) {
	onEachDB(t, []string{spec.FeatureDrawings}, func(t *testing.T, s *system) {
		s.shows = spec.FeatureDrawings
		maker := s.agentOn(s.pair("vm0"), "maker")
		posters := drawingPosters(s, maker)
		for way, post := range posters {
			t.Run(way, func(t *testing.T) {
				id := post(t, besideDrawing{}, "", 0)
				post(t, besideDrawing{summary: givenWords}, id, 1)
				post(t, besideDrawing{summary: "Now by train."}, id, 2)
				post(t, besideDrawing{}, id, 3)
				var got []string
				for _, p := range s.posts(id) {
					got = append(got, p.Summary)
				}
				if want := []string{drawnWord, givenWords, "Now by train.", drawnWord}; !slices.Equal(got, want) {
					t.Errorf("texts %q, want %q", got, want)
				}
			})
		}
		api := posters["API"]
		id := api(t, besideDrawing{summary: givenWords}, "", 0)
		s.must(maker.key, "POST", "/api/v1/artifacts/"+id+"/draw", obj{"base_version": 1, "set": []obj{{"id": "a", "text": "Papaya"}}})
		views := s.drawingViews()
		// The pictures come at the first look, and take no words along.
		s.must(s.owner, "POST", "/api/v1/artifacts/"+id+"/drawing/pictures", spec.DrawingPicturesInput{Version: 2, DrawingViews: views})
		if !s.finds(id, "Papaya") || !s.finds(id, "parcel") || s.finds(id, drawnWord) {
			t.Error("after an agent's change the library doesn't find the drawing by its words now")
		}
		s.saveDrawing(id, 2, "Quince")
		if !s.finds(id, "Quince") || !s.finds(id, "parcel") {
			t.Error("after the owner's change the library doesn't find the drawing by its words")
		}
		for _, p := range s.posts(id) {
			if p.Summary != givenWords || !strings.Contains(p.SummaryHTML, "<strong>parcel</strong>") {
				t.Errorf("version %d says %q, shown as %q", p.Seq, p.Summary, p.SummaryHTML)
			}
		}
	})
}

// A text that names the drawing's own file is shown without that picture: the
// drawing stands below it.
func TestATextNamingItsDrawingHasNoBrokenPicture(t *testing.T) {
	onEachDB(t, []string{spec.FeatureDrawings}, func(t *testing.T, s *system) {
		post := drawingPosters(s, agent{})["CLI"]
		p := s.posts(post(t, besideDrawing{markdown: "Before.\n\n![Map](flow.excalidraw)\n\nAfter."}, "", 0))[0]
		if !strings.Contains(p.Summary, "![Map]") || strings.Contains(p.SummaryHTML, "<img") || !strings.Contains(p.SummaryHTML, "After.") {
			t.Errorf("text %q, shown as %q", p.Summary, p.SummaryHTML)
		}
	})
}

// drawnText is the text of a version of a drawing: as it is, and as it is shown
// above the drawing.
type drawnText struct{ text, above string }

func (s *system) wantDrawn(id, when string, want ...drawnText) {
	s.t.Helper()
	var got []drawnText
	for _, p := range s.posts(id) {
		got = append(got, drawnText{p.Summary, p.SummaryHTML})
	}
	if !slices.Equal(got, want) {
		s.t.Errorf("%s: versions %q, want %q", when, got, want)
	}
}

var (
	givenAbove = drawnText{givenWords, "<p>How a <strong>parcel</strong> travels.</p>"}
	namedWords = "Before.\n\n![Map](flow.excalidraw)\n\nAfter."
	namedAbove = drawnText{namedWords, "<p>Before.</p>\n\n<p>After.</p>"}
)

// On another server a drawing still says which words were given beside it: only
// those stand above it and stay through a change of its shapes.
func TestADrawingKeepsItsWordsOnAnotherServer(t *testing.T) {
	onEachDB(t, []string{spec.FeatureDrawings}, func(t *testing.T, s *system) {
		from := start(t)
		api := drawingPosters(from, from.agentOn(from.pair("vm0"), "maker"))["API"]
		bare := api(t, besideDrawing{}, "", 0)
		given := api(t, besideDrawing{summary: givenWords}, "", 0)
		named := api(t, besideDrawing{summary: namedWords}, "", 0)
		silent := api(t, besideDrawing{summary: givenWords, silent: true}, "", 0)
		from.moveAccount(s)
		s.wantDrawn(bare, "moved", drawnText{text: drawnWord})
		s.wantDrawn(given, "moved", givenAbove)
		s.wantDrawn(named, "moved", namedAbove)
		s.wantDrawn(silent, "moved", givenAbove)
		for _, id := range []string{bare, given, named, silent} {
			s.saveDrawing(id, 1, "Quince")
			if !s.finds(id, "Quince") || s.finds(id, drawnWord) {
				t.Error("a changed drawing is not found by its words now, or still by the old ones")
			}
		}
		s.must(s.owner, "POST", "/api/v1/artifacts/"+given+"/put-back", obj{"version": 1, "base_version": 2})
		s.saveDrawing(given, 3, "Fern")
		back := start(t)
		s.moveAccount(back)
		for _, on := range []*system{s, back} {
			on.wantDrawn(bare, "saved", drawnText{text: drawnWord}, drawnText{text: "Quince"})
			on.wantDrawn(given, "saved", givenAbove, givenAbove, givenAbove, givenAbove)
			on.wantDrawn(named, "saved", namedAbove, namedAbove)
			on.wantDrawn(silent, "saved", givenAbove, givenAbove)
		}
	})
}

// An account from a server that didn't say which words were given reads as it
// did there: no text of a drawing stands above it, and a change brings its own.
func TestADrawingFromAnOlderServerHasNoWordsAbove(t *testing.T) {
	onEachDB(t, []string{spec.FeatureDrawings}, func(t *testing.T, s *system) {
		from := start(t)
		api := drawingPosters(from, from.agentOn(from.pair("vm0"), "maker"))["API"]
		bare, given := api(t, besideDrawing{}, "", 0), api(t, besideDrawing{summary: givenWords}, "", 0)
		s.importAccount(withoutDrawingWords(t, from.exportAccount()))
		s.wantDrawn(bare, "moved", drawnText{text: drawnWord})
		s.wantDrawn(given, "moved", drawnText{text: givenWords})
		for _, id := range []string{bare, given} {
			s.saveDrawing(id, 1, "Quince")
		}
		s.wantDrawn(bare, "saved", drawnText{text: drawnWord}, drawnText{text: "Quince"})
		s.wantDrawn(given, "saved", drawnText{text: givenWords}, drawnText{text: "Quince"})
	})
}

// withoutDrawingWords is an export as an older server writes it.
func withoutDrawingWords(t *testing.T, file []byte) []byte {
	t.Helper()
	in, err := zip.NewReader(bytes.NewReader(file), int64(len(file)))
	if err != nil {
		t.Fatal(err)
	}
	stored, found := regexp.MustCompile(`"data":"\{\\"drawing_words\\":[^}]*\}"`), 0
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range in.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(r)
		found += len(stored.FindAll(b, -1))
		w, _ := zw.Create(f.Name)
		_, _ = w.Write(stored.ReplaceAll(b, []byte(`"data":""`)))
	}
	if err := zw.Close(); err != nil || found != 1 {
		t.Fatalf("%d drawings with words beside them in the export, want 1: %v", found, err)
	}
	return out.Bytes()
}
