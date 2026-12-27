package e2e

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestDrawingCLI(t *testing.T) {
	onEachDB(t, []string{spec.FeatureDrawings}, drawingCLI)
}

func drawingCLI(t *testing.T, s *system) {
	s.env["CLAUDE_CODE_SESSION_ID"] = "e2e-session"
	s.mustCadenza("login", s.url)
	s.file("flow.excalidraw", []byte(`{"type":"excalidraw","elements":[{"type":"rectangle","id":"r1","x":10,"y":20,"width":90,"height":60}]}`))
	out := s.mustCadenza("post", "flow.excalidraw", "--title", "Flow")
	id := str(out, "thread")
	v, code := s.cadenza("open", id)
	if code != 0 || !strings.Contains(v, "r1 rectangle 10,20 90×60") || !strings.Contains(v, "1 shape · 90×60") {
		t.Errorf("open lacks short drawing: %.150s", v)
	}
	s.file("edit.json", []byte(`{"set":[{"id":"r1","text":"Tamarind"}],"add":[{"id":"two","type":"text","text":"Tree\nFern","x":10.1}]}`))
	s.mustCadenza("draw", id, "1", "edit.json")
	if v, code = s.cadenza("open", id); code != 0 || !strings.Contains(v, "two text 10,0 44×50") {
		t.Errorf("open after draw: %.180s", v)
	}
	if _, code = s.cadenza("draw", id, "1", "edit.json"); code == 0 {
		t.Fatal("accepted stale edit")
	}
	page := s.must(s.owner, "GET", "/api/v1/library?q=Tamarind", nil)
	if len(list(page, "items")) != 1 {
		t.Fatal("drawing words not searchable")
	}
	for changes, want := range map[string]string{
		`{}`: "nothing to change", `{"set":[{"id":"r1","text":"Tamarind"}]}`: "nothing to change",
		`{"add":[{"id":"l1","type":"line","points":[[0]]}]}`: "(line)",
	} {
		s.file("edit.json", []byte(changes))
		before := len(s.stderr.String())
		out, code := s.cadenza("draw", id, "2", "edit.json")
		if out += s.stderr.String()[before:]; code == 0 || !strings.Contains(out, want) || s.versions(id) != 2 {
			t.Errorf("draw %s: exit %d, %d versions, %.250s", changes, code, s.versions(id), out)
		}
	}
	s.file("flow.excalidraw", []byte(`{"type":"excalidraw","elements":[{"id":"n","type":"text","text":"whole file"}]}`))
	s.mustCadenza("post", "flow.excalidraw", "--title", "Flow", "--artifact", id)
	if s.versions(id) != 3 {
		t.Error("missing whole-file version")
	}
}

func TestDrawingVersions(t *testing.T) {
	onEachDB(t, []string{spec.FeatureDrawings}, func(t *testing.T, s *system) {
		team := s.team()
		put := func(name, typ, b string) media.FileRef { return s.uploadTyped(s.owner, name, typ, []byte(b)) }
		scene := func(text string) media.FileRef {
			return put("map.excalidraw", media.TypeOctetStream, `{"type":"excalidraw","elements":[{"id":"a","type":"text","text":"`+text+`"}]}`)
		}
		d := spec.DrawingInput{File: scene("One"), DrawingViews: spec.DrawingViews{Box: []float64{0, 0, 120, 120}, PNG: put("map.png", media.TypePNG, "pixels"), SVG: put("map.svg", media.TypeOctetStream, "<svg/>"), SVGDark: put("dark.svg", media.TypeOctetStream, "<svg><path/></svg>")}}
		start := spec.DrawingNewInput{DrawingInput: d, Title: "Map", RetryID: "city-plan"}
		var out spec.PublishOutput
		s.api("POST", "/api/v1/artifacts/drawings", start, &out)
		id := out.ArtifactID
		path := "/api/v1/artifacts/" + id
		s.api("POST", "/api/v1/artifacts/drawings", start, &out)
		if id != out.ArtifactID {
			t.Fatal("retry made another drawing")
		}
		d.File = scene("Two")
		save := spec.DrawingSaveInput{DrawingInput: d, BaseVersion: 1}
		var saved spec.NoteSaved
		s.api("POST", path+"/drawing", save, &saved)
		if saved.Version != 2 {
			t.Fatal("save did not make version two")
		}
		save.File = scene("Three")
		if code, _ := s.do(s.owner, "POST", path+"/drawing", save); code != 409 {
			t.Fatalf("stale save: %d", code)
		}
		edit := obj{"base_version": 2, "set": []obj{{"id": "a", "text": "Tamarind"}}}
		if code, _ := s.do(team.outsider.key, "POST", path+"/draw", edit); code < 400 {
			t.Fatal("agent edited without permission")
		}
		s.allowEdit(team.maker, id)
		s.must(team.maker.key, "POST", path+"/draw", edit)
		if s.versions(id) != 3 {
			t.Fatal("missing agent version")
		}
		page := s.must(s.owner, "GET", "/api/v1/library?q=Tamarind", nil)
		if len(list(page, "items")) != 1 {
			t.Fatal("missing search hit")
		}
	})
}

func TestDrawingFileWithTwentyPhotos(t *testing.T) {
	onEachDB(t, []string{spec.FeatureDrawings}, func(t *testing.T, s *system) {
		put := func(name, typ, data string) media.FileRef {
			return s.uploadTyped(s.owner, name, typ, []byte(data))
		}
		d := spec.DrawingInput{File: put("map.excalidraw", media.TypeOctetStream, `{"type":"excalidraw","elements":[]}`),
			DrawingViews: spec.DrawingViews{Box: []float64{0, 0, 120, 120}, PNG: put("map.png", media.TypePNG, "pixels"),
				SVG: put("map.svg", media.TypeOctetStream, "<svg/>"), SVGDark: put("dark.svg", media.TypeOctetStream, "<svg><path/></svg>")}}
		for i := 1; i <= 20; i++ {
			d.Inside = append(d.Inside, put("photo.png", media.TypePNG, strings.Repeat("p", i)))
		}
		var made spec.PublishOutput
		s.api("POST", "/api/v1/artifacts/drawings", spec.DrawingNewInput{DrawingInput: d, Title: "Map", RetryID: "map"}, &made)
		id := made.ArtifactID
		// Opening makes a read-only upload. It must still travel as a drawing.
		for range 2 {
			var sent spec.ExportFileOutput
			s.api("POST", "/api/v1/artifacts/"+id+"/export", spec.ExportFileInput{}, &sent)
			var opened spec.OpenFileOutput
			s.api("POST", "/api/v1/artifact-files/open", spec.OpenFileInput{File: sent.File, Accept: true}, &opened)
			if opened.Files != 22 || opened.ArtifactID == "" {
				t.Fatalf("opened: %+v", opened)
			}
			id = opened.ArtifactID
		}
	})
}
