package template

import (
	"encoding/json"
	"strings"
	"testing"
)

// ParseBlock checks a definition including a complete fill of its sample.
func ParseBlock(raw json.RawMessage) (CustomBlock, error) {
	b, _, err := BlockSample(raw, 0)
	return b, err
}

func exampleBlock(markup string) CustomBlock {
	return CustomBlock{Name: "week-card", HTML: markup, Fields: []Field{{Name: "title", Type: "text"}, {Name: "url", Type: "link"}, {Name: "rows", Type: "list", Fields: []Field{{Name: "line", Type: "text"}}}}, Sample: json.RawMessage(`{"title":"Week"}`)}
}

func TestBlockSampleFitsBothCharacterLimits(t *testing.T) {
	b := exampleBlock("{{title}}")
	b.UseFor = strings.Repeat("é", 200)
	b.Fields[0].Max = 4
	raw, _ := json.Marshal(b)
	if _, err := ParseBlock(raw); err != nil {
		t.Fatal(err)
	}
}

func TestBlockSampleKeptWhenItJustFits(t *testing.T) {
	b := exampleBlock("{{title}}")
	raw, _ := json.Marshal(b)
	want, err := Fill(b, b.Sample)
	if err != nil {
		t.Fatal(err)
	}
	_, got, err := BlockSample(raw, len(want))
	if err != nil || string(got) != string(want) {
		t.Fatalf("sample: %q, %v", got, err)
	}
}

func TestBlockGuideAllowsLinesButNotControlCharacters(t *testing.T) {
	block := exampleBlock("{{title}}")
	block.Guide = "First line\r\n\tSecond line"
	raw, _ := json.Marshal(block)
	if _, err := ParseBlock(raw); err != nil {
		t.Fatal(err)
	}
	block.Guide += "\x00"
	raw, _ = json.Marshal(block)
	if _, err := ParseBlock(raw); err == nil {
		t.Error("accepted a NUL in a block guide")
	}
}

func TestBlockPlaces(t *testing.T) {
	for _, html := range []string{`<p style="{{title}}">`, `<a href="{{title}}">`, `<a href="javascript:{{url}}">`, `<p onclick="{{title}}">`, `<script>{{title}}</script>`, `<style>{{title}}</style>`, `<iframe srcdoc="{{title}}">`, `<{{title}}>`, `{{#rows}}{{missing}}{{/rows}}`, `<meta HTTP-EQUIV=refresh>`, `<base href=x>`, `{{{title}}}`} {
		raw, _ := json.Marshal(exampleBlock(html))
		if _, err := ParseBlock(raw); err == nil {
			t.Errorf("accepted %s", html)
		}
	}
	b := exampleBlock(`<a href="{{url}}">{{title}}</a>{{#rows}}<i>{{line}}</i>{{/rows}}{{^title}}empty{{/title}}`)
	for _, bad := range []string{`{"url":"javascript:run()"}`, `{"rows":[{"line":false}]}`, `{"title":42}`, `{"other":"no"}`} {
		if _, err := Fill(b, []byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	html, err := Fill(b, []byte(`{"rows":[{"line":"A"},{"line":"B"}]}`))
	if err != nil || !strings.Contains(string(html), "<i>A</i><i>B</i>empty") {
		t.Fatal(string(html), err)
	}
}

func FuzzFill(f *testing.F) {
	for _, v := range []string{`</script><b>`, `" onload="run()`, `&quot;`, `{{title}}`, "\u2028"} {
		f.Add(v)
	}
	f.Fuzz(func(t *testing.T, v string) {
		if len(v) > 10000 {
			return
		}
		data, _ := json.Marshal(map[string]string{"title": v})
		out, err := Fill(exampleBlock(`<p title={{title}}>{{title}}</p>`), data)
		if err != nil {
			t.Fatal(err)
		}
		s := string(out)
		if strings.Count(s, "<") != strings.Count(`<p></p><script></script>`, "<") || strings.Count(strings.Split(s, "</p>")[0], `"`) != 2 {
			t.Fatalf("unsafe output %s", s)
		}
	})
}

func TestBlockPlaceLimits(t *testing.T) {
	for _, n := range []int{300, 301} {
		raw, _ := json.Marshal(exampleBlock(strings.Repeat("{{title}}", n)))
		_, err := ParseBlock(raw)
		if (err != nil) != (n > 300) {
			t.Errorf("%d places: %v", n, err)
		}
	}
	rows := []byte(`{"rows":[` + strings.Repeat(`{},`, 99) + `{}]}`)
	for _, n := range []int{199, 201} {
		b := exampleBlock("{{#rows}}" + strings.Repeat("{{line}}", n) + "{{/rows}}")
		_, err := Fill(b, rows)
		if (err != nil) != (n > 200) {
			t.Errorf("%d places per row: %v", n, err)
		}
	}
}

func TestBlockLimitsIdentifyFieldAndNumber(t *testing.T) {
	for _, tc := range []struct {
		field, number string
		change        func(*CustomBlock)
	}{
		{"CSS", "32", func(b *CustomBlock) { b.CSS = strings.Repeat("x", (32<<10)+1) }},
		{"script", "64", func(b *CustomBlock) { b.Script = strings.Repeat("x", (64<<10)+1) }},
		{"title", "4", func(b *CustomBlock) { b.Fields[0].Max = 4; b.Sample = json.RawMessage(`{"title":"Monday"}`) }},
		{"rows", "100", func(b *CustomBlock) { b.Fields[2].Max = 101 }},
		{"rows", "1", func(b *CustomBlock) { b.Fields[2].Max = 1; b.Sample = json.RawMessage(`{"rows":[{},{}]}`) }},
		{"line", "200", func(b *CustomBlock) { b.Fields[2].Fields[0].Label = strings.Repeat("x", 201) }},
	} {
		b := exampleBlock("{{title}}")
		tc.change(&b)
		raw, err := json.Marshal(b)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ParseBlock(raw); err == nil || !strings.Contains(err.Error(), tc.field) || !strings.Contains(err.Error(), tc.number) {
			t.Errorf("want %s and %s, got %v", tc.field, tc.number, err)
		}
	}
}
