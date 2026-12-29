package publicpage

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// Each block kind draws its values without script: what a reader must see
// is there, and nothing from the data is left unescaped.
func TestSlotsDrawEveryBlock(t *testing.T) {
	file := `{"sha256":"ab12","name":"shot.webp","type":"image/webp","size":3}`
	cases := []struct {
		block, value string
		want         []string
	}{
		{"text", `{"md":"Hi","html":"<p>Hi <strong>there</strong></p>"}`, []string{`<div class="md"><p>Hi <strong>there</strong></p></div>`}},
		{"callout", `{"tone":"warning","text":{"md":"Careful","html":"<p>Careful</p>"}}`, []string{`class="callout tone-warning"`, "<p>Careful</p>"}},
		{"checklist", `[{"text":{"md":"a","html":"<p>Write tests</p>"},"done":true},{"text":{"md":"b","html":"<p>Ship</p>"}}]`,
			[]string{`data-done="true"`, "☑", "Write tests", `data-done="false"`, "☐", "Ship"}},
		{"list", `[{"md":"One","html":"<p>One</p>"},{"md":"Two","html":"<p>Two</p>"}]`, []string{"<li><div class=\"md\"><p>One</p>", "<p>Two</p>"}},
		{"image", `{"file":` + file + `}`, []string{`<img src="/p/s/files/ab12" alt="shot.webp">`}},
		{"gallery", `[{"file":` + file + `,"caption":"Home"}]`, []string{`<img src="/p/s/files/ab12"`, "<figcaption>Home</figcaption>"}},
		{"image", `{"file":` + file + `,"alt":"The new <checkout>"}`, []string{`alt="The new &lt;checkout&gt;"`}},
		{"gallery", `[{"file":` + file + `,"alt":"The home screen"}]`, []string{`alt="The home screen"`}},
		{"compare", `{"before":{"file":` + file + `,"alt":"Two steps"},"after":{"file":` + file + `}}`, []string{`alt="Two steps"`, `alt="shot.webp"`}},
		{"compare", `{"before":{"file":` + file + `},"after":{"file":{"sha256":"cd34","name":"after.webp"}},"caption":"Promo"}`,
			[]string{"/p/s/files/ab12", "/p/s/files/cd34", "Promo", `lang="en">Before</span>`, `lang="en">After</span>`}},
		{"video", `{"file":{"sha256":"vv","name":"demo.mp4","type":"video/mp4"}}`, []string{`href="/p/s/files/vv"`, "demo.mp4"}},
		{"chart", `{"title":"Weekly signups","mark":"bar","data":{"values":[{"week":"W1","signups":120},{"week":"W2","signups":180}]}}`,
			[]string{"Weekly signups", "<th>signups</th>", "<th>week</th>", "<td>180</td>", "<td>W2</td>"}},
		{"table", `{"columns":["Region","Revenue"],"rows":[["EU",1250.5],["US",true]]}`,
			[]string{"<th>Region</th>", "<td>EU</td>", "<td>1250.5</td>", "<td>true</td>"}},
		{"metrics", `[{"label":"p95 latency","value":120,"before":340,"unit":"ms","good":"down"}]`,
			[]string{"<dt>p95 latency</dt>", `<span class="value">120</span>`, `<span class="unit">ms</span>`, "was 340"}},
		{"code", `{"language":"go","code":"if a < b {}","filename":"main.go"}`, []string{"main.go", "<pre><code>if a &lt; b {}</code></pre>"}},
		{"diff", `{"diff":"-old\n+new","filename":"x.go"}`, []string{"x.go", "-old\n+new"}},
		{"diagram", `{"mermaid":"graph TD; A-->B"}`, []string{"graph TD; A--&gt;B"}},
		{"file", `{"file":{"sha256":"ff","name":"report.pdf"}}`, []string{`<a href="/p/s/files/ff" rel="noopener">report.pdf</a>`}},
		{"webpage", `{"file":{"sha256":"ww","name":"demo.html"}}`, []string{`href="/p/s/files/ww"`, "demo.html"}},
		{"links", `[{"title":"Go spec","url":"https://go.dev/ref/spec"},{"title":"Bad","url":"javascript:alert(1)"}]`,
			[]string{`<a href="https://go.dev/ref/spec" rel="nofollow noopener noreferrer">Go spec</a>`, "<li>Bad</li>"}},
		{"choices", `[{"title":"River","text":{"md":"x","html":"<p>Postgres queue</p>"},"pros":["one database"],"cons":["new"]}]`,
			[]string{"<h3>River</h3>", "<p>Postgres queue</p>", "Pros", "<li>one database</li>", "Cons", "<li>new</li>"}},
	}
	covered := map[string]bool{}
	for _, c := range cases {
		covered[c.block] = true
		raw := fmt.Sprintf(`{"template":"t","slots":[{"name":"s","block":%q,"label":"Slot <b>","value":%s}]}`, c.block, c.value)
		got := string(slotsHTML(json.RawMessage(raw), &drawnPage{base: "/p/s"}))
		if !strings.Contains(got, `<h2>Slot &lt;b&gt;</h2>`) || !strings.Contains(got, fmt.Sprintf(`data-block="%s"`, c.block)) {
			t.Errorf("%s: label or block missing: %s", c.block, got)
		}
		for _, w := range c.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: want %q in %s", c.block, w, got)
			}
		}
		if strings.Contains(got, "javascript:") {
			t.Errorf("%s: a script link: %s", c.block, got)
		}
	}
	for _, b := range template.Blocks() {
		if !covered[string(b)] {
			t.Errorf("block %q has no case", b)
		}
	}
}

// Plain-text values from the data are escaped wherever they appear.
func TestSlotsEscapeValues(t *testing.T) {
	evil := `<img src=x onerror=alert(1)>`
	q, _ := json.Marshal(evil)
	raw := fmt.Sprintf(`{"slots":[{"name":"a","block":"table","label":"T","value":{"columns":[%[1]s],"rows":[[%[1]s]]}},`+
		`{"name":"b","block":"metrics","label":"M","value":[{"label":%[1]s,"value":%[1]s,"unit":%[1]s}]},`+
		`{"name":"c","block":"code","label":"C","value":{"code":%[1]s,"filename":%[1]s}},`+
		`{"name":"d","block":"callout","label":"D","value":{"tone":"\"><script>","text":{"md":"","html":""}}}]}`, q)
	got := string(slotsHTML(json.RawMessage(raw), &drawnPage{base: "/p/s"}))
	if strings.Contains(got, "<img") || strings.Contains(got, "<script") || !strings.Contains(got, "&lt;img src=x onerror=alert(1)&gt;") {
		t.Fatalf("unescaped: %s", got)
	}
	if slotsHTML(json.RawMessage(`not json`), &drawnPage{base: "/p/s"}) != "" {
		t.Fatal("data that isn't a view drew something")
	}
}

func TestCustomBlockFieldsWithoutScript(t *testing.T) {
	view := json.RawMessage(`{"slots":[{"name":"one","label":"Totals","block":"webpage","value":{"file":{
        "sha256":"abc","name":"private.html","block":{"name":"weekly","version":1,
        "data":{"week":"Monday","items":[{"name":"<Tea>","value":2.50}]}}}}}]}`)
	got := string(slotsHTML(view, &drawnPage{base: "/p/s"}))
	if !strings.Contains(got, "items: &lt;Tea&gt; 2.50\nweek: Monday") || strings.Contains(got, "private.html") {
		t.Fatalf("custom fields: %s", got)
	}
}

func TestPageNamesPartsNotKeys(t *testing.T) {
	raw := `{"template":"weekly","slots":[` +
		`{"name":"added_1","block":"webpage","label":"","value":{"file":{"name":"n.html","type":"text/html","block":{"name":"weekly-numbers","data":{"title":"Seven"}}}}},` +
		`{"name":"added_2","block":"metrics","label":"","value":[]},` +
		`{"name":"value","block":"table","label":"","value":{}},` +
		`{"name":"block","block":"webpage","label":"","value":{"file":{"name":"n.html","type":"text/html","block":{"name":"<b>x"}}}}]}`
	got := string(slotsHTML(json.RawMessage(raw), &drawnPage{base: "/p/s"}))
	for _, want := range []string{"<h2>Weekly numbers</h2>", "<h2>Key numbers</h2>", "<h2>Table</h2>", "<h2>&lt;b&gt;x</h2>"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %s in %s", want, got)
		}
	}
	for _, key := range []string{">added_", ">value<", ">block<"} {
		if strings.Contains(got, key) {
			t.Errorf("shows the key %s: %s", key, got)
		}
	}
}

func TestPageCallsABlockByItsTitle(t *testing.T) {
	got := string(slotsHTML([]byte(`{"template":"note","slots":[{"name":"added_1","block":"webpage","label":"","value":{"file":{"name":"n.html","type":"text/html","block":{"name":"the-tuan","title":"Thẻ <tuần>","data":{"day":"Hai"}}}}}]}`), &drawnPage{base: "/p/x"}))
	if !strings.Contains(got, "<h2>Thẻ &lt;tuần&gt;</h2>") || strings.Contains(got, "The tuan") {
		t.Errorf("the page shows %s", got)
	}
}

// A chart whose table would be large, most of it empty, lists what each row has.
func TestChartListsTheValuesOfALargeTable(t *testing.T) {
	drawn := func(n int) string {
		rows := make([]string, n)
		for i := range rows {
			rows[i] = fmt.Sprintf(`{"<k%d>":"<%d>","n":1.5}`, i, i)
		}
		return string(slotsHTML(json.RawMessage(`{"slots":[{"name":"s","block":"chart","value":{"title":"Orders","data":{"values":[`+strings.Join(rows, ",")+`]}}}]}`), &drawnPage{base: "/p/s"}))
	}
	got := drawn(4000)
	if len(got) > 300_000 || strings.Contains(got, "<table>") || !strings.Contains(got, "Orders") ||
		!strings.Contains(got, `<div class="chart"><ul><li>&lt;k0&gt;: &lt;0&gt; | n: 1.5</li>`) || !strings.Contains(got, "<li>&lt;k3999&gt;: &lt;3999&gt; | n: 1.5</li></ul></div>") {
		t.Errorf("%d bytes: %.300s", len(got), got)
	}
	if got := drawn(121); !strings.Contains(got, "<table>") || strings.Contains(got, "<ul>") { // 121 rows of 122 names
		t.Errorf("a table below the limit: %.300s", got)
	}
	if got := drawn(122); strings.Contains(got, "<table>") {
		t.Errorf("a table above the limit: %.300s", got)
	}
}

// The charts of one page share their cells in order: a page of many small ones
// stays bounded, and one that finds no room lists what each row has.
func TestChartsOfAPageShareTheirCells(t *testing.T) {
	chart := func(rows, cols int) string {
		values := make([]string, rows)
		for r := range values {
			row := make([]string, cols)
			for c := range row {
				row[c] = fmt.Sprintf(`"c%d":%d`, c, r)
			}
			values[r] = "{" + strings.Join(row, ",") + "}"
		}
		return `{"name":"s","block":"chart","value":{"data":{"values":[` + strings.Join(values, ",") + `]}}}`
	}
	view := func(charts ...string) library.AttachmentView {
		return library.AttachmentView{Template: "t", Data: json.RawMessage(`{"slots":[` + strings.Join(charts, ",") + `]}`)}
	}
	large, small := chart(500, 30), chart(2, 2)
	content := sharing.CopyContent{Post: library.PostView{Attachments: []library.AttachmentView{
		view(large, large), view(large, chart(499, 30), chart(500, 1), small, chart(13, 2)), view(small)}}}
	v := copyView(&sharing.Copy{}, content, "/p/s", "")
	var got []string
	cells := 0
	for _, p := range v.Parts {
		drawn := string(p.Slots)
		cells += strings.Count(drawn, "<td>")
		for _, one := range strings.Split(drawn, `<div class="chart">`)[1:] {
			got = append(got, one[:4])
		}
	}
	// 30 cells are left after the fourth: the fifth has more, the next two have 30 together.
	if want := "<div <div <div <div <ul> <div <div <ul>"; strings.Join(got, " ") != want || cells != template.MaxChartsCells {
		t.Errorf("got %s with %d cells, want %s with %d", got, cells, want, template.MaxChartsCells)
	}
}
