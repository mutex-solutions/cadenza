package publicpage

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/template"
)

// The page draws a template attachment twice: here, as plain HTML that
// needs no script, and in the browser with the app's viewer
// (/viewer/viewer.js), which replaces it. Every value is escaped here; the
// only HTML kept is markdown this server rendered (sharing.Readable).

// viewData is a template attachment's data (internal/template View).
type viewData struct {
	Template string     `json:"template"`
	Slots    []viewSlot `json:"slots"`
	// Pages says which slots are on which page; none draws one list.
	Pages []viewPage `json:"pages"`
}

type viewSlot struct {
	Name  string          `json:"name"`
	Block string          `json:"block"`
	Label string          `json:"label"`
	Value json.RawMessage `json:"value"`
	// Heading is the part's own heading in a paged view, where Label also
	// carries the page's title for readers without pages.
	Heading string `json:"heading"`
	Folded  bool   `json:"folded"`
}

// title is what the part is called; of a filled block, what the block is called.
func (s viewSlot) title() string {
	own := ""
	if b := decode[pictureValue](s.Value).File.Block; b != nil {
		own = template.OwnTitle(media.BlockUse{Name: b.Name, Title: b.Title})
	}
	return template.PartTitle(s.Name, s.Label, template.Block(s.Block), own)
}

type viewPage struct {
	ID    string   `json:"id"`
	Title string   `json:"title"`
	Slots []string `json:"slots"`
}

// markdownValue is a markdown field: its source and this server's HTML.
type markdownValue struct {
	MD   string `json:"md"`
	HTML string `json:"html"`
}

type fileValue struct {
	Block *struct {
		Name  string          `json:"name"`
		Title string          `json:"title"`
		Data  json.RawMessage `json:"data"`
	} `json:"block"`
	SHA256 string `json:"sha256"`
	Name   string `json:"name"`
	Type   string `json:"type"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// drawnPage is the page that parts are drawn on. base is its path, which
// serves the copy's files under base/files/.
type drawnPage struct {
	base string
	// chartCells is how many table cells its charts have so far.
	chartCells int
}

// slotsHTML draws a View's slots on the page. A view with pages draws them
// one after the other.
func slotsHTML(raw json.RawMessage, on *drawnPage) markup {
	var v viewData
	if json.Unmarshal(raw, &v) != nil {
		return ""
	}
	var b strings.Builder
	if !pagesHTML(&b, v, on) {
		for _, s := range v.Slots {
			fmt.Fprintf(&b, `<div class="slot" data-block="%s"><h2>%s</h2>`, esc(s.Block), esc(s.title()))
			blockHTML(&b, s.Block, s.Value, on)
			b.WriteString("</div>")
		}
	}
	return markup(b.String())
}

// drawer draws one block's value on the page.
type drawer func(b *strings.Builder, raw json.RawMessage, on *drawnPage)

// drawers are the blocks the page draws, by kind; an unknown kind draws
// nothing but its label.
var drawers = map[string]drawer{
	"text": func(b *strings.Builder, raw json.RawMessage, _ *drawnPage) {
		writeMarkdown(b, decode[markdownValue](raw))
	},
	"callout":   calloutHTML,
	"list":      listHTML,
	"checklist": checklistHTML,
	"image":     fileBlock(true),
	"video":     fileBlock(false),
	"file":      fileBlock(false),
	"webpage":   fileBlock(false),
	"gallery":   galleryHTML,
	"compare":   compareHTML,
	"chart":     chartHTML,
	"table":     tableHTML,
	"metrics":   func(b *strings.Builder, raw json.RawMessage, _ *drawnPage) { metricsHTML(b, raw) },
	"code": func(b *strings.Builder, raw json.RawMessage, _ *drawnPage) {
		c := decode[struct{ Code, Filename string }](raw)
		writeSource(b, c.Filename, c.Code)
	},
	"diff": func(b *strings.Builder, raw json.RawMessage, _ *drawnPage) {
		d := decode[struct{ Diff, Filename string }](raw)
		writeSource(b, d.Filename, d.Diff)
	},
	"diagram": func(b *strings.Builder, raw json.RawMessage, _ *drawnPage) {
		writeSource(b, "", decode[struct{ Mermaid string }](raw).Mermaid)
	},
	"links":   linksHTML,
	"choices": func(b *strings.Builder, raw json.RawMessage, _ *drawnPage) { choicesHTML(b, raw, "h3") },
}

func blockHTML(b *strings.Builder, block string, raw json.RawMessage, on *drawnPage) {
	if draw, ok := drawers[block]; ok {
		draw(b, raw, on)
	}
}

// decode reads a block's value, its numbers as they were written; a value of
// another shape reads as empty.
func decode[T any](raw json.RawMessage) T {
	var v T
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	_ = dec.Decode(&v)
	return v
}

func calloutHTML(b *strings.Builder, raw json.RawMessage, _ *drawnPage) {
	c := decode[struct {
		Tone string        `json:"tone"`
		Text markdownValue `json:"text"`
	}](raw)
	fmt.Fprintf(b, `<div class="callout tone-%s">`, esc(c.Tone))
	writeMarkdown(b, c.Text)
	b.WriteString("</div>")
}

func listHTML(b *strings.Builder, raw json.RawMessage, _ *drawnPage) {
	b.WriteString(`<ul class="list">`)
	for _, it := range decode[[]markdownValue](raw) {
		b.WriteString("<li>")
		writeMarkdown(b, it)
		b.WriteString("</li>")
	}
	b.WriteString("</ul>")
}

func checklistHTML(b *strings.Builder, raw json.RawMessage, _ *drawnPage) {
	b.WriteString(`<ul class="checklist">`)
	for _, it := range decode[[]struct {
		Text markdownValue `json:"text"`
		Done bool          `json:"done"`
	}](raw) {
		mark := "☐"
		if it.Done {
			mark = "☑"
		}
		fmt.Fprintf(b, `<li data-done="%t"><span class="check" aria-hidden="true">%s</span>`, it.Done, mark)
		writeMarkdown(b, it.Text)
		b.WriteString("</li>")
	}
	b.WriteString("</ul>")
}

func fileBlock(image bool) drawer {
	return func(b *strings.Builder, raw json.RawMessage, on *drawnPage) {
		v := decode[pictureValue](raw)
		if v.File.Block != nil {
			fmt.Fprintf(b, "<pre>%s</pre>", esc(template.CustomBlockText(v.File.Block.Data)))
			return
		}
		writeFile(b, v.File, v.Alt, image, on.base)
	}
}

// pictureValue is one picture, or another file: the file, and what a picture
// shows, for a reader who can't see it.
type pictureValue struct {
	File fileValue `json:"file"`
	Alt  string    `json:"alt"`
}

func galleryHTML(b *strings.Builder, raw json.RawMessage, on *drawnPage) {
	for _, it := range decode[[]struct {
		pictureValue
		Caption string `json:"caption"`
	}](raw) {
		b.WriteString("<figure>")
		writeFile(b, it.File, it.Alt, true, on.base)
		writeCaption(b, it.Caption)
		b.WriteString("</figure>")
	}
}

func compareHTML(b *strings.Builder, raw json.RawMessage, on *drawnPage) {
	c := decode[struct {
		Before  pictureValue `json:"before"`
		After   pictureValue `json:"after"`
		Caption string       `json:"caption"`
	}](raw)
	b.WriteString(`<figure class="compare"><div><span lang="en">Before</span>`)
	writeFile(b, c.Before.File, c.Before.Alt, true, on.base)
	b.WriteString(`</div><div><span lang="en">After</span>`)
	writeFile(b, c.After.File, c.After.Alt, true, on.base)
	b.WriteString("</div>")
	writeCaption(b, c.Caption)
	b.WriteString("</figure>")
}

func writeCaption(b *strings.Builder, caption string) {
	if caption != "" {
		fmt.Fprintf(b, "<figcaption>%s</figcaption>", esc(caption))
	}
}

func tableHTML(b *strings.Builder, raw json.RawMessage, _ *drawnPage) {
	t := decode[struct {
		Columns []string `json:"columns"`
		Rows    [][]any  `json:"rows"`
	}](raw)
	writeTable(b, t.Columns, t.Rows)
}

func linksHTML(b *strings.Builder, raw json.RawMessage, _ *drawnPage) {
	b.WriteString(`<ul class="list">`)
	for _, it := range decode[[]struct {
		Title string `json:"title"`
		URL   string `json:"url"`
	}](raw) {
		title := it.Title
		if title == "" {
			title = it.URL
		}
		if webLink(it.URL) {
			fmt.Fprintf(b, `<li><a href="%s" rel="nofollow noopener noreferrer">%s</a></li>`, esc(it.URL), esc(title))
		} else {
			fmt.Fprintf(b, "<li>%s</li>", esc(title))
		}
	}
	b.WriteString("</ul>")
}

// choicesHTML draws the choices, each named by a heading of the given level.
func choicesHTML(b *strings.Builder, raw json.RawMessage, heading string) {
	var items []struct {
		Title string        `json:"title"`
		Text  markdownValue `json:"text"`
		Pros  []string      `json:"pros"`
		Cons  []string      `json:"cons"`
	}
	_ = json.Unmarshal(raw, &items)
	for _, it := range items {
		fmt.Fprintf(b, `<div class="choice"><%[1]s>%[2]s</%[1]s>`, heading, esc(it.Title))
		writeMarkdown(b, it.Text)
		for _, pc := range []struct {
			name  string
			items []string
		}{{"Pros", it.Pros}, {"Cons", it.Cons}} {
			if len(pc.items) == 0 {
				continue
			}
			fmt.Fprintf(b, `<p class="meta">%s</p><ul class="list">`, pc.name)
			for _, s := range pc.items {
				fmt.Fprintf(b, "<li>%s</li>", esc(s))
			}
			b.WriteString("</ul>")
		}
		b.WriteString("</div>")
	}
}

// metricsHTML draws key numbers: label, value and unit, and the value before.
func metricsHTML(b *strings.Builder, raw json.RawMessage) {
	items := decode[[]struct {
		Label  string `json:"label"`
		Value  any    `json:"value"`
		Before any    `json:"before"`
		Unit   string `json:"unit"`
	}](raw)
	b.WriteString(`<dl class="metrics">`)
	for _, m := range items {
		fmt.Fprintf(b, `<div class="metric"><dt>%s</dt><dd><span class="value">%s</span>`, esc(m.Label), esc(cell(m.Value)))
		if m.Unit != "" {
			fmt.Fprintf(b, ` <span class="unit">%s</span>`, esc(m.Unit))
		}
		if m.Before != nil {
			fmt.Fprintf(b, ` <span class="before">was %s</span>`, esc(cell(m.Before)))
		}
		b.WriteString("</dd></div>")
	}
	b.WriteString("</dl>")
}

// chartHTML shows a chart's inline data until the viewer draws it: as a table,
// or as a list of each row's named values where the table is larger than
// template.MaxChartCells or than what the charts before it left of the page's.
func chartHTML(b *strings.Builder, raw json.RawMessage, on *drawnPage) {
	spec := decode[struct {
		Title any `json:"title"`
		Data  struct {
			Values []map[string]any `json:"values"`
		} `json:"data"`
	}](raw)
	if t, ok := spec.Title.(string); ok && t != "" {
		fmt.Fprintf(b, `<p class="meta">%s</p>`, esc(t))
	}
	var cols []string
	seen := map[string]bool{}
	for _, row := range spec.Data.Values {
		for _, k := range sortedKeys(row) {
			if !seen[k] {
				seen[k] = true
				cols = append(cols, k)
			}
		}
	}
	size := len(spec.Data.Values) * len(cols)
	if size > min(template.MaxChartCells, template.MaxChartsCells-on.chartCells) {
		b.WriteString(`<div class="chart">`)
		writeRows(b, spec.Data.Values)
		b.WriteString("</div>")
		return
	}
	on.chartCells += size
	rows := make([][]any, 0, len(spec.Data.Values))
	for _, row := range spec.Data.Values {
		r := make([]any, len(cols))
		for i, c := range cols {
			r[i] = row[c]
		}
		rows = append(rows, r)
	}
	b.WriteString(`<div class="chart">`)
	if len(rows) > 0 {
		writeTable(b, cols, rows)
	}
	b.WriteString("</div>")
}

// writeRows lists rows with the values they have, each with its name.
func writeRows(b *strings.Builder, rows []map[string]any) {
	b.WriteString("<ul>")
	for _, row := range rows {
		b.WriteString("<li>")
		for i, name := range sortedKeys(row) {
			if i > 0 {
				b.WriteString(" | ")
			}
			fmt.Fprintf(b, "%s: %s", esc(name), esc(cell(row[name])))
		}
		b.WriteString("</li>")
	}
	b.WriteString("</ul>")
}

func writeTable(b *strings.Builder, cols []string, rows [][]any) {
	b.WriteString(`<div class="table"><table><thead><tr>`)
	for _, c := range cols {
		fmt.Fprintf(b, "<th>%s</th>", esc(c))
	}
	b.WriteString("</tr></thead><tbody>")
	for _, r := range rows {
		b.WriteString("<tr>")
		for _, c := range r {
			fmt.Fprintf(b, "<td>%s</td>", esc(cell(c)))
		}
		b.WriteString("</tr>")
	}
	b.WriteString("</tbody></table></div>")
}

func writeSource(b *strings.Builder, name, text string) {
	if name != "" {
		fmt.Fprintf(b, `<p class="meta">%s</p>`, esc(name))
	}
	fmt.Fprintf(b, "<pre><code>%s</code></pre>", esc(text))
}

// picture is an image element; href and alt are escaped already. With the picture's
// size the browser keeps its place while it loads.
func picture(href, alt string, width, height int) string {
	size := ""
	if width > 0 && height > 0 {
		size = fmt.Sprintf(` width="%d" height="%d"`, width, height)
	}
	return fmt.Sprintf(`<img src="%s" alt="%s"%s>`, href, alt, size)
}

// writeFile draws a picture, or a link to another file. A picture that says
// nothing of what it shows has its name.
func writeFile(b *strings.Builder, f fileValue, alt string, image bool, base string) {
	if f.SHA256 == "" {
		return
	}
	href := base + "/files/" + url.PathEscape(f.SHA256)
	if image {
		if strings.TrimSpace(alt) == "" {
			alt = f.Name
		}
		b.WriteString(picture(esc(href), esc(alt), f.Width, f.Height))
		return
	}
	fmt.Fprintf(b, `<p><a href="%s" rel="noopener">%s</a></p>`, esc(href), esc(f.Name))
}

// writeMarkdown writes the HTML this server rendered from the field's
// markdown (sharing.Readable), never HTML from elsewhere.
func writeMarkdown(b *strings.Builder, m markdownValue) {
	fmt.Fprintf(b, `<div class="md">%s</div>`, nameChecks(scrollTables(m.HTML)))
}

var tableBox = strings.NewReplacer("<table>", `<div class="table"><table>`, "</table>", "</table></div>")

// scrollTables puts each table of this server's Markdown in a box that
// scrolls; the same words written as text are escaped there.
func scrollTables(html string) string { return tableBox.Replace(html) }

func cell(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case json.Number:
		return x.String()
	case bool:
		return strconv.FormatBool(x)
	}
	out, _ := json.Marshal(v)
	return string(out)
}

func webLink(u string) bool {
	p, err := url.Parse(u)
	return err == nil && (p.Scheme == "https" || p.Scheme == "http") && p.Host != ""
}

func esc(s string) string { return html.EscapeString(s) }

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
