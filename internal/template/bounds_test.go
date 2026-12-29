package template

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func items(n int, item string) string {
	return "[" + strings.TrimSuffix(strings.Repeat(item+",", n), ",") + "]"
}

// counting is a renderer that counts how often it ran.
type counting struct{ ran *int }

func (c counting) Render(md string) string { *c.ran++; return "<p>" + md + "</p>" }

// A View from elsewhere has the bounds of one written here: at a bound it is
// taken and drawn, over it it is refused, and drawn without that part.
func TestAViewFromElsewhereHasTheBoundsOfOneWrittenHere(t *testing.T) {
	letters := func(n int) string { return strings.Repeat("a", n) }
	for block, at := range map[Block]func(over int) string{
		BlockText:      func(o int) string { return `{"md":"` + letters(MaxDocumentChars+o) + `"}` },
		BlockCallout:   func(o int) string { return `{"text":{"md":"` + letters(MaxTextChars+o) + `"}}` },
		BlockList:      func(o int) string { return items(MaxListItems+o, `"b"`) },
		BlockChecklist: func(o int) string { return items(1, `{"text":{"md":"`+letters(MaxTextChars+o)+`"}}`) },
		BlockLinks:     func(o int) string { return items(MaxListItems+o, `{"title":"b","url":"https://a.test"}`) },
		BlockGallery:   func(o int) string { return items(MaxGalleryItems+o, `{"file":{}}`) },
		BlockMetrics:   func(o int) string { return items(MaxMetrics+o, `{"label":"b","value":1}`) },
		BlockChoices:   func(o int) string { return items(2, `{"title":"b","pros":`+items(maxPoints+o, `"p"`)+`}`) },
		BlockTable:     func(o int) string { return `{"columns":["b"],"rows":` + items(MaxTableRows+o, `["c"]`) + `}` },
		BlockCode:      func(o int) string { return `{"code":"` + letters(MaxCodeChars+o) + `"}` },
		BlockDiff:      func(o int) string { return `{"diff":"` + letters(MaxCodeChars+o) + `"}` },
		BlockDiagram:   func(o int) string { return `{"mermaid":"` + letters(MaxMermaidChars+o) + `"}` },
		BlockChart:     func(o int) string { return `{"a":"` + letters(MaxDataBytes-len(`{"x":{"a":""}}`)+o) + `"}` },
	} {
		for over := range 2 {
			view := json.RawMessage(fmt.Sprintf(`{"template":"t","slots":[{"name":"x","block":%q,"label":"X","value":%s},`+
				`{"added":true,"name":"y","block":"text","label":"Y","value":{"md":"beside"}}]}`, block, at(over)))
			if err := CheckBounds(view); (err != nil) != (over > 0) {
				t.Errorf("%s, %d over its bound: %v", block, over, err)
			}
			out, err := Rerender(view, upper{})
			if err != nil {
				t.Fatal(err)
			}
			if said := strings.Contains(string(out), strings.ToUpper(leftOut)); said != (over > 0) || !strings.Contains(string(out), "BESIDE") {
				t.Errorf("%s, %d over its bound: the part is left out: %v", block, over, said)
			}
		}
	}
	wide := json.RawMessage(`{"template":"t","slots":[{"name":"x","block":"table","value":{"columns":[],"rows":[` + items(MaxTableColumns+1, "1") + `]}}]}`)
	if CheckBounds(wide) == nil {
		t.Error("took a row wider than a table")
	}
}

// The number of parts is bounded too, and with it how often Markdown is drawn.
func TestAViewFromElsewhereHasAsManyPartsAsItsTemplate(t *testing.T) {
	part := `{"name":"x","block":"list","label":"X","value":["a","b"]}`
	view := func(n int) json.RawMessage {
		return json.RawMessage(`{"template":"t","slots":` + items(n, part) + `}`)
	}
	if err := CheckBounds(view(MaxSlots)); err != nil {
		t.Error(err)
	}
	if CheckBounds(view(MaxSlots+1)) == nil {
		t.Error("took more parts than a template has")
	}
	ran := 0
	out, err := Rerender(view(5000), counting{&ran})
	if err != nil {
		t.Fatal(err)
	}
	if want := 2*MaxSlots + 1; ran != want || !strings.Contains(string(out), leftOut) {
		t.Errorf("drew %d pieces of Markdown, want %d and a sentence for the rest", ran, want)
	}
}

func TestAddedPartsStopAtTheLayoutLimit(t *testing.T) {
	part := `{"added":true,"name":"added_1","block":"list","value":["a","b"]}`
	view := raw(`{"template":"t","slots":` + items(MaxLayoutBlocks+1, part) + `}`)
	if CheckBounds(view) == nil {
		t.Error("took more parts than a layout holds")
	}
	ran := 0
	out, err := Rerender(view, counting{&ran})
	if err != nil || ran != 2*MaxLayoutBlocks+1 || !strings.Contains(string(out), leftOut) {
		t.Errorf("drew %d pieces: %v", ran, err)
	}
}

func TestFilledFieldLimits(t *testing.T) {
	for name, body := range map[string]string{
		"label":         `"label":"` + strings.Repeat("z", MaxShortChars+1) + `","block":"text","value":"body"`,
		"cell":          `"block":"table","value":{"columns":["x"],"rows":[["` + strings.Repeat("語", MaxCellChars+1) + `"]]}`,
		"column":        `"block":"table","value":{"columns":["` + strings.Repeat("a", MaxShortChars+1) + `"],"rows":[]}`,
		"title":         `"block":"links","value":[{"title":"` + strings.Repeat("a", MaxShortChars+1) + `","url":"https://example.org"}]`,
		"ordinary text": `"block":"text","value":{"md":"` + strings.Repeat("a", MaxTextChars+1) + `"}`,
		"data":          `"block":"list","value":` + items(14, `{"md":"`+strings.Repeat("x", MaxTextChars)+`"}`),
	} {
		raw := json.RawMessage(`{"template":"t","slots":[{"name":"x",` + body + `},{"name":"y","block":"text","value":"beside"}]}`)
		if CheckBounds(raw) == nil {
			t.Errorf("accepted oversized %s", name)
		}
		out, err := Rerender(raw, upper{})
		if err != nil || !strings.Contains(string(out), strings.ToUpper(leftOut)) || !strings.Contains(string(out), "BESIDE") || strings.Contains(string(out), strings.Repeat("z", MaxShortChars+1)) {
			t.Errorf("%s not replaced alone: %v", name, err)
		}
	}
}

func TestSourceDataIsSharedAcrossSlots(t *testing.T) {
	v := raw(`{"template":"t","slots":` + items(3, `{"name":"x","block":"code","value":{"code":"`+strings.Repeat("x", MaxCodeChars)+`"}}`) + `}`)
	if CheckBounds(v) == nil {
		t.Error("three full code blocks exceeded the data limit")
	}
}

func TestSourceCountsLiteralEscapesAndUTF8(t *testing.T) {
	for _, chars := range []string{`\\u2028`, "\u2028"} {
		prefix := `{"x":{"label":"` + strings.Repeat(chars, 1000)
		for extra := range 2 {
			data := prefix + strings.Repeat("a", MaxDataBytes+extra-len(prefix)-len(`"}}`)) + `"}}`
			view := raw(`{"template":"t","slots":[{"name":"x","block":"chart","value":` + data[5:len(data)-1] + `}]}`)
			if (CheckBounds(view) != nil) != (extra > 0) {
				t.Errorf("source starting %q at %d bytes", chars, len(data))
			}
		}
	}
}

func TestOnlyLayoutsCanFillSeveralPagesOfSlots(t *testing.T) {
	l, err := ParseLayout(raw(manyPages(2, MaxSlots, `{"block":"text","value":"x"}`)))
	if err != nil {
		t.Fatal(err)
	}
	data, err := l.Render(upper{})
	if err != nil {
		t.Fatal(err)
	}
	var v View
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	check := func(v View, ok bool) {
		t.Helper()
		raw, err := encode(v)
		if err != nil {
			t.Fatal(err)
		}
		if err = CheckBounds(raw); (err == nil) != ok {
			t.Errorf("%q, %d pages: want accepted %t, got %v", v.Template, len(v.Pages), ok, err)
		}
	}
	check(v, true)
	v.Template = "t"
	check(v, false)
	v.Template = LayoutName
	v.Pages[0].Slots = append(v.Pages[0].Slots, v.Pages[1].Slots[0])
	v.Pages[1].Slots = v.Pages[1].Slots[1:]
	check(v, false)
	v.Pages = nil
	check(v, false)
}

func TestLocalViewsFitOnArrival(t *testing.T) {
	check := func(v json.RawMessage, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if err := CheckBounds(v); err != nil {
			t.Error(err)
		}
		out, err := Rerender(v, upper{})
		if err != nil || strings.Contains(string(out), strings.ToUpper(leftOut)) {
			t.Errorf("local view cut: %v", err)
		}
	}
	l, err := ParseLayout(raw(manyPages(4, MaxLayoutBlocks/4, `{"block":"list","value":`+items(MaxListItems, `"x"`)+`}`)))
	if err != nil {
		t.Fatal(err)
	}
	check(l.Render(upper{}))
	d := Definition{Name: "t"}
	values := map[string]any{}
	for i := range MaxSlots {
		name := fmt.Sprintf("s%d", i)
		d.Slots = append(d.Slots, Slot{Name: name, Block: BlockList})
		values[name] = strings.Fields(strings.Repeat("x ", MaxListItems))
	}
	data, _ := encode(values)
	v, err := d.Render(data, upper{})
	check(v, err)
	added := json.RawMessage(`{"template":"t","slots":[{"name":"x","block":"text","value":"x"}]}`)
	for i := MaxSlots; i < MaxLayoutBlocks; i++ {
		v, err = EditView(v, added, true, i)
		if err != nil {
			t.Fatal(err)
		}
	}
	check(v, nil)
	note := Definition{Name: "note", Slots: []Slot{{Name: "body", Block: BlockText, Max: MaxDocumentChars}}}
	v, err = note.Render(raw(`{"body":"`+strings.Repeat("語", MaxDocumentChars)+`"}`), upper{})
	check(v, err)
	check(EditView(v, added, true, 1))
	table := Definition{Name: "t", Slots: []Slot{{Name: "x", Block: BlockTable}}}
	check(table.Render(raw(`{"x":{"columns":["`+strings.Repeat("x", MaxShortChars)+`"],"rows":[["`+strings.Repeat("語", MaxCellChars)+`"]]}}`), upper{}))
	// The source just fits. The filled view includes a default and rendered HTML.
	list := Definition{Name: "t", Slots: []Slot{{Name: "x", Block: BlockChecklist}}}
	shape := `{"x":` + items(16, `"`+strings.Repeat("a", 16000)+`"`) + `}`
	shape = strings.Replace(shape, `"]`, `","`+strings.Repeat("x", MaxDataBytes-len(shape)-3)+`"]`, 1)
	check(list.Render(raw(shape), upper{}))
	// A single custom block is filled without a surrounding slot name.
	block := exampleBlock("{{title}}")
	single := SingleBlock(block.Name, 1, func(string) (*CustomBlock, int, bool) { return &block, 1, true })
	rows := `{"rows":` + items(16, `{"line":"`+strings.Repeat("x", 16000)+`"}`) + `,"title":""}`
	rows = strings.Replace(rows, `""}`, `"`+strings.Repeat("t", MaxDataBytes-len(rows))+`"}`, 1)
	check(single.Render(raw(rows), upper{}))
	// Stored file types may be longer than the type an agent supplied.
	withFile := Definition{Name: "t", Slots: []Slot{{Name: "file", Block: BlockFile}, {Name: "chart", Block: BlockChart}}}
	source := `{"file":{"file":` + strings.ReplaceAll(ref("text/plain", "a.txt"), " ", "") + `},"chart":{"a":""}}`
	source = strings.Replace(source, `""}}`, `"`+strings.Repeat("x", MaxDataBytes-len(source))+`"}}`, 1)
	check(withFile.Render(raw(source), upper{}))
}

func TestLocalBlockLimitsOnArrival(t *testing.T) {
	short := strings.Repeat("a", MaxShortChars)
	image := `{"file":` + webp + `,"alt":"` + short + `"}`
	choices := make([]string, MaxChoices)
	for i := range choices {
		choices[i] = fmt.Sprintf(`{"title":"%d","pros":%s}`, i, items(maxPoints, `"`+strings.Repeat("x", MaxCellChars)+`"`))
	}
	for b, value := range map[Block]string{
		BlockText:      `"` + strings.Repeat("x", MaxTextChars) + `"`,
		BlockCallout:   `{"text":"` + strings.Repeat("x", MaxTextChars) + `"}`,
		BlockList:      items(MaxListItems, `"item"`),
		BlockChecklist: items(MaxListItems, `"item"`),
		BlockImage:     image,
		BlockVideo:     `{"file":` + mp4 + `}`,
		BlockWebpage:   `{"file":` + html + `}`,
		BlockFile:      `{"file":` + pdf + `}`,
		BlockCompare:   `{"before":` + image + `,"after":` + image + `,"caption":"` + short + `"}`,
		BlockGallery:   items(MaxGalleryItems, image),
		BlockChart:     `{"a":"` + strings.Repeat("x", MaxDataBytes-len(`{"x":{"a":""}}`)) + `"}`,
		BlockTable:     `{"columns":` + items(MaxTableColumns, `"x"`) + `,"rows":` + items(MaxTableRows, items(MaxTableColumns, `"y"`)) + `}`,
		BlockMetrics:   items(MaxMetrics, `{"label":"`+short+`","value":"`+short+`"}`),
		BlockCode:      `{"code":"` + strings.Repeat("x", MaxCodeChars) + `","language":"` + short + `"}`,
		BlockDiff:      `{"diff":"@@` + strings.Repeat("x", MaxCodeChars-2) + `"}`,
		BlockDiagram:   `{"mermaid":"` + strings.Repeat("x", MaxMermaidChars) + `"}`,
		BlockLinks:     items(MaxListItems, `{"title":"`+short+`","url":"https://a.test/`+strings.Repeat("x", 2*MaxCellChars-len("https://a.test/"))+`"}`),
		BlockChoices:   `[` + strings.Join(choices, ",") + `]`,
	} {
		t.Run(string(b), func(t *testing.T) {
			v, err := oneSlot(b).Render(raw(`{"x":`+value+`}`), upper{})
			if err != nil {
				t.Fatal(err)
			}
			if err := CheckBounds(v); err != nil {
				t.Fatal(err)
			}
			out, err := Rerender(v, upper{})
			if err != nil || strings.Contains(string(out), strings.ToUpper(leftOut)) {
				t.Errorf("local block cut: %v", err)
			}
		})
	}
}
