package drawing

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/testkit/pace"
)

func recheckFill(prefix, unit, suffix string, size int) string {
	return prefix + strings.Repeat(unit, (size-len(prefix)-len(suffix))/len(unit)) + suffix
}

// The picture check on the largest picture allowed, with inputs other than
// the one that was repaired: each must be answered in well under a second.
func TestRecheckSVGCheckOnTheLargestPictures(t *testing.T) {
	style := func(unit, end string) string {
		return recheckFill(`<svg><style>a{b:`, unit, end+`}</style></svg>`, MaxSVG)
	}
	attr := func(unit, end string) string { return recheckFill(`<svg><rect fill="`, unit, end+`"/></svg>`, MaxSVG) }
	for name, svg := range map[string]string{
		"url(# before one bracket, style":     style("url(#", ")"),
		"url(# before one bracket, attribute": attr("url(#", ")"),
		"URL (# with a space":                 style("URL (#", ")"),
		"url( never closed":                   style("url(", ""),
		"url with spaces, no bracket":         style("url   ", ""),
		"only opening brackets":               style("(", ""),
		"brackets with spaces between":        style("   (", ")"),
		"closed local references":             style("url(#a) ", ""),
		"closed references, attribute":        attr("url(#a) ", ""),
		"one name before many brackets":       style("url", "") + strings.Repeat("(", 0),
		"image-set at the very end":           style("url(#a)", "image-set("),
		"many small style elements":           recheckFill(`<svg>`, `<style>a{b:url(#a)}</style>`, `</svg>`, MaxSVG),
		"many small attributes":               recheckFill(`<svg>`, `<g fill="url(#a)"/>`, `</svg>`, MaxSVG),
		"many attributes on one element":      recheckFill(`<svg `, `a="url(#a)" `, `/>`, MaxSVG),
		"many namespaces on one element":      recheckFill(`<svg `, `xmlns:a="b" `, `/>`, MaxSVG),
		"many entities in text":               recheckFill(`<svg><text>`, `&amp;`, `</text></svg>`, MaxSVG),
		"many character references":           recheckFill(`<svg><text>`, `&#10;`, `</text></svg>`, MaxSVG),
		"one long attribute of quotes":        attr(`'" `, ""),
	} {
		if len(svg) > MaxSVG {
			t.Fatalf("%s is %d bytes", name, len(svg))
		}
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		start := time.Now()
		err := CheckSVG([]byte(svg))
		took := time.Since(start)
		runtime.ReadMemStats(&after)
		t.Logf("%-38s %d bytes, %v, %d MB allocated, refused=%v", name, len(svg), took, (after.TotalAlloc-before.TotalAlloc)>>20, err != nil)
		if took > pace.Within(time.Second) {
			t.Errorf("%s: checking %d bytes took %v; want under 1s", name, len(svg), took)
		}
	}
}

// What the repair must still refuse and still accept in a style.
func TestRecheckStyleRules(t *testing.T) {
	for css, want := range map[string]bool{
		`a{fill:url(#a)}`:                         true,
		`a{fill:url( "#a" )}`:                     true,
		`a{fill:URL(#a);stroke:Url('#b')}`:        true,
		`a{fill:url(data:image/png;base64,AA==)}`: true,
		`a{fill:rgb(1,2,3);b:translate(1)}`:       true,
		`a{fill:url(http://x.example/a)}`:         false,
		`a{fill:url (http://x.example/a)}`:        false,
		`a{fill:url(#a url(http://x.example/a))}`: false,
		`a{fill:url("#a)") url(//x.example/a)}`:   false,
		`a{fill:url(#a);b:url(//x.example/a)}`:    false,
		`a{fill:URL(//x.example/a)}`:              false,
		"a{fill:url\t(//x.example/a)}":            false,
		"a{fill:url\n\f(//x.example/a)}":          false,
		`a{fill:url(#a`:                           false,
		`a{fill:url( //x.example/a )}`:            false,
		`a{fill:url(' //x.example/a')}`:           false,
		`a{fill:u\rl(//x.example/a)}`:             false,
		`a{fill:image-set("//x.example/a" 1x)}`:   false,
		`@import "//x.example/a";`:                false,
		`a{fill:var(--x,url(//x.example/a))}`:     false,
		`a{fill:var(--x,url(#a))}`:                true,
	} {
		err := CheckSVG([]byte(`<svg><style>` + css + `</style></svg>`))
		if (err == nil) != want {
			t.Errorf("style %q: accepted=%v, want %v", css, err == nil, want)
		}
	}
}

func recheckCost(t *testing.T, name string, scene []byte, draw bool) {
	t.Helper()
	if len(scene) > MaxScene {
		t.Fatalf("%s is %d bytes", name, len(scene))
	}
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	start := time.Now()
	s, err := Read(scene)
	if err == nil && draw {
		_, err = s.Apply(nil, []object{{"id": "a", "x": 5.}}, nil)
	}
	if err == nil {
		err = s.Check(nil)
	}
	n, words := 0, ""
	if err == nil {
		n, words = s.Count(), s.Words()
	}
	took := time.Since(start)
	runtime.ReadMemStats(&after)
	mb := (after.TotalAlloc - before.TotalAlloc) >> 20
	what := "save"
	if draw {
		what = "draw"
	}
	t.Logf("%-5s %-44s %7d bytes, %6d values, %d shapes, %d characters, %v, %d MB allocated, err=%v", what, name, len(scene), valueCount(scene), n, len(words), took, mb, err)
	if err == nil && (took > pace.Within(2*time.Second) || mb > 64) {
		t.Errorf("%s of %s: %v and %d MB for %d bytes; want under 2s and 64 MB", what, name, took, mb, len(scene))
	}
}

// The cost of one save and one draw for files a little different from the
// repaired test's: the small values sit where the editor's fields are, or
// number just under the limits.
func TestRecheckDenseSceneCost(t *testing.T) {
	a := `{"id":"a","type":"rectangle","x":0,"y":0,"width":10,"height":10}`
	nest := func(depth int) string { return strings.Repeat(`{"":`, depth) + `0` + strings.Repeat(`}`, depth) }
	chains := func(values int) string {
		return strings.TrimSuffix(strings.Repeat(nest(9000)+",", values/9001), ",")
	}
	for name, scene := range map[string]string{
		"small keys in one shape, just under the limit": `{"type":"excalidraw","elements":[{"id":"a","type":"rectangle","x":0,"y":0,"width":10,"height":10,"z":[` + strings.TrimSuffix(strings.Repeat(`{"a":0},`, 89_990), ",") + `]}]}`,
		"small keys in files' place":                    `{"type":"excalidraw","elements":[` + a + `],"files":{"z":{"mimeType":"image/png","id":"z","dataURL":"file:` + strings.Repeat("0", 64) + `","q":[` + strings.TrimSuffix(strings.Repeat(`{"a":0},`, 89_000), ",") + `]}}}`,
		"small keys outside, just under the limit":      `{"type":"excalidraw","elements":[` + a + `],"x":[` + strings.TrimSuffix(strings.Repeat(`{"a":0},`, 89_990), ",") + `]}`,
		"chains of one-key things in one shape":         `{"type":"excalidraw","elements":[{"id":"a","type":"rectangle","x":0,"y":0,"width":10,"height":10,"z":[` + chains(179_000) + `]}]}`,
		"empty things in one shape":                     `{"type":"excalidraw","elements":[{"id":"a","type":"rectangle","x":0,"y":0,"width":10,"height":10,"z":[` + strings.TrimSuffix(strings.Repeat(`{},`, 179_900), ",") + `]}]}`,
		"5,000 shapes with small keys":                  `{"type":"excalidraw","elements":[` + a + strings.Repeat(`,{"type":"line","z":[`+strings.TrimSuffix(strings.Repeat(`{"a":0},`, 16), ",")+`]}`, 4999) + `]}`,
		"2 MB outside in 5,000 fields":                  `{"type":"excalidraw","elements":[` + a + `]` + strings.Repeat(`,"k":[`+strings.TrimSuffix(strings.Repeat(`{"a":0},`, 49), ",")+`]`, 4990) + `}`,
	} {
		recheckCost(t, name, []byte(scene), false)
		recheckCost(t, name, []byte(scene), true)
	}
}

// A freehand drawing is lists of points. A stroke of 300 points costs 300
// lists and 600 numbers, so a person who sketches with a pen reaches the
// value limit long before 5,000 shapes or 2 MB. Such a file was saved before
// the repair and costs little to read.
func TestRecheckFreehandDrawingIsSaved(t *testing.T) {
	stroke := func(i, points int) string {
		var b strings.Builder
		fmt.Fprintf(&b, `{"id":"s%04d","type":"freedraw","x":%d,"y":%d,"width":120.5,"height":80.25,"angle":0,"strokeColor":"#1e1e1e","backgroundColor":"transparent","fillStyle":"solid","strokeWidth":2,"strokeStyle":"solid","roughness":1,"opacity":100,"groupIds":[],"frameId":null,"roundness":null,"seed":%d,"version":%d,"versionNonce":%d,"isDeleted":false,"boundElements":null,"updated":1766800000000,"link":null,"locked":false,"simulatePressure":true,"pressures":[],"lastCommittedPoint":null,"points":[`, i, i*3, i*2, i, points, i)
		for p := 0; p < points; p++ {
			if p > 0 {
				b.WriteByte(',')
			}
			fmt.Fprintf(&b, "[%d.5,%d.25]", p, p/2)
		}
		b.WriteString(`]}`)
		return b.String()
	}
	for _, c := range []struct{ strokes, points int }{{150, 300}, {250, 300}, {400, 300}} {
		parts := make([]string, c.strokes)
		for i := range parts {
			parts[i] = stroke(i, c.points)
		}
		scene := []byte(`{"type":"excalidraw","version":2,"source":"https://example.com","elements":[` + strings.Join(parts, ",") + `],"appState":{"viewBackgroundColor":"#ffffff"},"files":{}}`)
		if len(scene) > MaxScene {
			t.Fatalf("%d strokes are %d bytes", c.strokes, len(scene))
		}
		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		s, err := Read(scene)
		if err == nil {
			err = s.Check(nil)
		}
		runtime.ReadMemStats(&after)
		mb := (after.TotalAlloc - before.TotalAlloc) >> 20
		t.Logf("%d strokes of %d points: %d bytes (%d%% of the size limit), %d values, %d MB allocated, err=%v", c.strokes, c.points, len(scene), len(scene)*100/MaxScene, valueCount(scene), mb, err)
		if err != nil {
			t.Errorf("a freehand drawing of %d strokes of %d points, %d bytes, is refused: %v", c.strokes, c.points, len(scene), err)
		}
	}
}

// Other inputs for the two repaired rules of `draw` and `open`.
func TestRecheckShortFormAndRemove(t *testing.T) {
	for _, id := range []string{"a\nb rectangle 0,0 1×1", "a\rb", "a\u2028b", "a\u2029b", "a\u0085b", "a\vb", "a\x1b[2Jb", "a\u202eb", "a\tb", "a\x00b"} {
		for _, scene := range []string{
			fmt.Sprintf(`{"type":"excalidraw","elements":[{"id":%q,"type":"rectangle"},{"id":"z","type":"ellipse"}]}`, id),
			fmt.Sprintf(`{"type":"excalidraw","elements":[{"id":"z","type":"arrow","startBinding":{"elementId":%q},"endBinding":{"elementId":%q}},{"id":"y","type":"ellipse"}]}`, id, id),
		} {
			s, err := Read([]byte(scene))
			if err != nil {
				continue // refused is fine too
			}
			short := s.Short()
			if n := strings.Count(short, "\n"); n != 2 || strings.ContainsAny(strings.ReplaceAll(short, "\n", ""), "\r\v\x1b\x00\t\u2028\u2029\u0085\u202e") {
				t.Errorf("id %q: two shapes printed as %d lines: %q", id, n, short)
			}
		}
	}
	// Remove a shape with a label while an arrow ends at the shape and another at its label.
	s, err := Read([]byte(`{"type":"excalidraw","elements":[
		{"id":"a","type":"rectangle","x":0,"y":0,"width":10,"height":10,"boundElements":[{"id":"ar","type":"arrow"},{"id":"la","type":"text"}]},
		{"id":"la","type":"text","text":"A","containerId":"a"},
		{"id":"b","type":"rectangle","x":50,"y":0,"width":10,"height":10,"boundElements":[{"id":"ar","type":"arrow"},{"id":"ar2","type":"arrow"}]},
		{"id":"ar","type":"arrow","startBinding":{"elementId":"a"},"endBinding":{"elementId":"b"}},
		{"id":"ar2","type":"arrow","startBinding":{"elementId":"la"},"endBinding":{"elementId":"b"}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	out, err := s.Apply(nil, nil, []string{"a"})
	if err != nil {
		t.Fatal(err)
	}
	after, err := Read(out)
	if err != nil {
		t.Fatal(err)
	}
	short := after.Short()
	t.Logf("after removing a:\n%s", short)
	if strings.Contains(short, "-> ") || strings.Contains(short, "a ->") || strings.Contains(short, "la ->") {
		t.Errorf("an arrow still names the removed shape or its label:\n%s", short)
	}
	if _, err = after.Apply(nil, []object{{"id": "ar", "x": 1.}}, nil); err != nil {
		t.Errorf("the arrow that lost its end can't be changed: %v", err)
	}
	if strings.Contains(string(out), `{"id":"ar","type":"arrow"},{"id":"la"`) {
		t.Log("note: the removed shape keeps its own list of bound things; it is marked deleted")
	}
}
