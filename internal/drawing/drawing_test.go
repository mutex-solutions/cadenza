package drawing

import (
	"encoding/json"
	"strings"
	"testing"
)

const scene = `{"type":"excalidraw","elements":[{"id":"t","type":"text","text":"sau","y":20},{"id":"r","type":"rectangle","x":40,"y":40,"width":260,"height":90},{"id":"a","type":"text","text":"trước","y":0}]}`

func TestCheck(t *testing.T) {
	h := strings.Repeat("a", 64)
	file := `{"type":"excalidraw","elements":[{"type":"image","fileId":"p"}],"files":{"p":{"dataURL":"file:` + h + `"}}}`
	for _, good := range []string{scene, file, `{"type":"excalidraw","elements":[{"type":"text","link":"mailto:a@b.com"},{"type":"ellipse","link":"https://example.org"},{"type":"line","link":"http://example.org","points":[[0,0],[9,9]]}]}`} {
		if err := Check([]byte(good), []string{h}); err != nil {
			t.Fatal(err)
		}
	}
	for name, b := range map[string]string{
		"json":     "{",
		"type":     `{"type":"other","elements":[]}`,
		"elements": `{"type":"excalidraw"}`,
		"size":     scene + strings.Repeat(" ", 2<<20),
		"count":    `{"type":"excalidraw","elements":[` + strings.Repeat(`{"type":"line"},`, 5000) + `{"type":"line"}]}`,
		"finite":   strings.Replace(scene, "260", "1e999", 1),
		"inside":   strings.Replace(file, h, strings.Repeat("b", 64), 1),
		"data":     strings.Replace(file, "file:", "data:", 1),
		"sha":      strings.Replace(file, h, "bad", 1),
		"missing":  strings.Replace(file, `"fileId":"p"`, `"fileId":"q"`, 1),
		"url":      strings.Replace(file, "file:", "https://", 1),
		"entry":    strings.Replace(file, `"dataURL"`, `"no"`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			if Check([]byte(b), []string{h, "bad"}) == nil {
				t.Error("accepted invalid drawing")
			}
		})
	}
	for _, el := range []string{`null`, `{"type":"iframe"}`, `{"type":"embeddable"}`, `{"type":"other"}`, `{"type":"line","link":"javascript:void(0)"}`, `{"type":"line","link":"//example.org"}`, `{"type":"line","link":1}`} {
		if Check([]byte(`{"type":"excalidraw","elements":[`+el+`]}`), nil) == nil {
			t.Errorf("accepted %s", el)
		}
	}
}

func TestCheckSVG(t *testing.T) {
	for _, s := range []string{
		`<svg>` + strings.Repeat(" ", MaxSVG-len(`<svg></svg>`)) + `</svg>`,
		`<svg xmlns="http://www.w3.org/2000/svg"><defs><style>@font-face{src:url(data:font/woff2;base64,YQ==)}</style></defs><g clip-path="url(#a)"><path d="M0 0"/><text>Look @import</text></g></svg>`,
		`<svg xmlns:xlink="http://www.w3.org/1999/xlink"><image xlink:href="data:image/png;base64,YQ=="/><use href="#a"/></svg>`,
	} {
		if err := CheckSVG([]byte(s)); err != nil {
			t.Fatal(err)
		}
	}
	for name, s := range map[string]string{
		"size":       "<svg>" + strings.Repeat(" ", 3<<20) + "</svg>",
		"xml":        "<svg>",
		"root":       "<g/>",
		"two":        "<svg/><svg/>",
		"tag":        "<svg><other/></svg>",
		"script":     "<svg><script/></svg>",
		"foreign":    "<svg><foreignObject/></svg>",
		"anchor":     "<svg><a/></svg>",
		"event":      `<svg onLoad="x"/>`,
		"href":       `<svg><image href="https://example.org"/></svg>`,
		"xlink":      `<svg xmlns:xlink="http://www.w3.org/1999/xlink"><use xlink:href="//other"/></svg>`,
		"fill":       `<svg fill="UrL( 'http://other' )"/>`,
		"font":       `<svg><style>@font-face{src:url(https://other)}</style></svg>`,
		"import":     `<svg><style>@IMPORT 'a'</style></svg>`,
		"escaped":    `<svg style="fill:u\72l(http://other)"/>`,
		"split":      `<svg><style>u<![CDATA[rl(//other)]]></style></svg>`,
		"base":       `<svg xml:base="https://other"/>`,
		"directive":  `<!DOCTYPE svg><svg/>`,
		"stylesheet": `<?xml-stylesheet href="a"?><svg/>`,
	} {
		t.Run(name, func(t *testing.T) {
			if CheckSVG([]byte(s)) == nil {
				t.Error("accepted invalid SVG")
			}
		})
	}
}

func TestEdit(t *testing.T) {
	b := []byte(scene)
	if Words(b) != "trước\nsau" {
		t.Error("missing reading order")
	}
	if len([]rune(Words([]byte(strings.Replace(scene, "sau", strings.Repeat("ệ", 20100), 1))))) != 20000 {
		t.Error("missing word limit")
	}
	out, err := Apply(b, []map[string]any{{"id": "n", "type": "rectangle", "x": 400., "text": "Pay"}, {"type": "arrow", "from": "r", "to": "n"}}, []map[string]any{{"id": "r", "text": "Log in"}}, []string{"t"})
	if err != nil {
		t.Fatal(err)
	}
	s := Short(out)
	for _, want := range []string{`r rectangle 40,40 260×90 "Log in"`, "r -> n", "Pay", "trước"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %s in %s", want, s)
		}
	}
	if strings.Contains(s, "sau") || !json.Valid(out) {
		t.Error("remove failed")
	}
	if _, err = Apply(b, nil, nil, []string{"missing"}); err == nil {
		t.Error("unknown id accepted")
	}
}

func FuzzCheck(f *testing.F) {
	f.Add([]byte(scene))
	f.Add([]byte("<svg/>"))
	f.Fuzz(func(t *testing.T, b []byte) {
		if Check(b, nil) == nil {
			Words(b)
			Short(b)
		}
		_ = CheckSVG(b)
	})
}

func TestDrawingLimits(t *testing.T) {
	tooMany := make([]string, 21)
	for i := range tooMany {
		tooMany[i] = strings.Repeat("a", 64)
	}
	if err := Check([]byte(scene), tooMany[:20]); err != nil {
		t.Errorf("20 inside files: %v", err)
	}
	if Check([]byte(scene), tooMany) == nil {
		t.Error("accepted 21 inside files")
	}
	files := map[string]any{}
	for i := range 21 {
		files[string(rune('a'+i))] = map[string]any{"dataURL": "file:" + tooMany[i]}
	}
	b, _ := json.Marshal(map[string]any{"type": "excalidraw", "elements": []any{}, "files": files})
	if Check(b, tooMany[:1]) == nil {
		t.Error("accepted 21 files")
	}
	for _, v := range []string{`{"type":"line","id":"a"},{"type":"line","id":"a"}`, `{"type":"rectangle","x":"NaN"}`, `{"type":"text","y":null}`, `{"type":"selection"}`, `{"type":"text","link":"https:example.org"}`} {
		if Check([]byte(`{"type":"excalidraw","elements":[`+v+`]}`), nil) == nil {
			t.Errorf("accepted %s", v)
		}
	}
	if CheckSVG([]byte(`<svg xmlns="urn:wrong"/>`)) == nil {
		t.Fatal("wrong namespace")
	}
	if CheckSVG([]byte(`<svg><style>body {background:image-set("https://example.org" 1x)}</style></svg>`)) == nil {
		t.Error("accepted outside CSS image")
	}
}

func TestApplyPreservesUnrelatedShapes(t *testing.T) {
	out, err := Apply([]byte(scene), nil, []object{{"id": "r", "x": 99.}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, els, err := parse(out)
	if err != nil {
		t.Fatal(err)
	}
	if els[0]["fontFamily"] != nil {
		t.Fatal("changed unrelated text")
	}
}

func TestDrawKeepsLabelStyle(t *testing.T) {
	b := []byte(`{"type":"excalidraw","elements":[{"id":"r","type":"rectangle","width":90,"height":30},{"id":"l","type":"text","containerId":"r","fontFamily":3,"fontSize":12,"text":"Before"}]}`)
	out, err := Apply(b, nil, []object{{"id": "r", "text": "After"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, els, err := parse(out)
	if err != nil {
		t.Fatal(err)
	}
	l := els[1]
	if l["fontFamily"] != 3. || l["fontSize"] != 12. || l["text"] != "After" {
		t.Error("label style changed")
	}
}

func TestDrawLines(t *testing.T) {
	b := []byte(`{"type":"excalidraw","elements":[{"id":"t","type":"text","text":"Old","originalText":"Old","width":33,"height":25}]}`)
	text := "Việt\nNam"
	out, err := Apply(b, []object{{"id": "new", "type": "text", "text": text}, {"id": "r", "type": "rectangle", "text": text}}, []object{{"id": "t", "text": text}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, els, err := parse(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range []int{0, 1, 3} {
		e := els[i]
		if e["width"] != 44. || e["height"] != 50. || e["text"] != text || e["originalText"] != text {
			t.Errorf("text %d: got %v×%v, want 44×50", i, e["width"], e["height"])
		}
	}
	if els[3]["y"] != 15. {
		t.Error("label not centered")
	}
}

func TestShortRoundsOnlyTheDescription(t *testing.T) {
	s, err := Read([]byte(`{"type":"excalidraw","elements":[{"id":"r","type":"rectangle","x":-1.8,"y":4.2,"width":495.00000000000006,"height":25.9}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Short(); got != "r rectangle -2,4 495×26\n" {
		t.Errorf("short: %s", got)
	}
	if s.elements[0]["width"] != 495.00000000000006 || s.elements[0]["height"] != 25.9 {
		t.Error("rounded the scene")
	}
}

// A field no drawing has is a mistake: stored without a word, it looks like a
// change that worked.
func TestAMisspelledFieldIsRefused(t *testing.T) {
	scene := []byte(`{"type":"excalidraw","elements":[{"id":"a1","type":"rectangle","x":10,"y":0,"width":200,"height":80,"plugin":{"n":1}}]}`)
	for _, tc := range []struct {
		name     string
		add, set []object
		want     []string
	}{
		{"set", nil, []object{{"id": "a1", "widht": 42.}}, []string{`"widht"`, "a1", "did you mean width?"}},
		{"add", []object{{"id": "b1", "type": "ellipse", "strokecolor": "#f00"}}, nil, []string{`"strokecolor"`, "b1", "did you mean strokeColor?"}},
		{"nothing close", nil, []object{{"id": "a1", "color": "#f00"}}, []string{`"color"`, "strokeColor", "backgroundColor"}},
	} {
		_, err := Apply(scene, tc.add, tc.set, nil)
		if err == nil {
			t.Errorf("%s: saved without a word", tc.name)
			continue
		}
		for _, want := range tc.want {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: %q lacks %q", tc.name, err, want)
			}
		}
	}
	// What the shape already has, and what Excalidraw knows, can be changed.
	if _, err := Apply(scene, nil, []object{{"id": "a1", "plugin": nil, "customData": map[string]any{"n": 1.}, "roundness": nil, "opacity": 50.}}, nil); err != nil {
		t.Errorf("refused fields a drawing has: %v", err)
	}
}
