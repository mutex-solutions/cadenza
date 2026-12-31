package publicpage

import (
	"encoding/json"
	"errors"
	"html/template"
	"os"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// testdata/page.html is the page as an html/template, which picks the
// escaping of every value by itself. The hand-written page (page.go) must
// give the same bytes for any view. To change the page, change both.

var reference = template.Must(template.New("page").Parse(func() string {
	b, err := os.ReadFile("testdata/page.html")
	if err != nil {
		panic(err)
	}
	return string(b)
}()))

// referencePage draws v with the template.
func referencePage(t testing.TB, v view) string {
	t.Helper()
	type refPart struct {
		Name, Href string
		Image      bool
		Slots      template.HTML
	}
	// The template gets the values this server made in html/template's own
	// trusted types, as the page did before.
	trusted := func(m markup) template.HTML { return template.HTML(m) } //nolint:gosec // see above
	data := map[string]any{
		"Title": v.Title, "Copy": v.Copy, "By": v.By, "Note": v.Note,
		"Style":   template.CSS(style), //nolint:gosec // a constant
		"Summary": trusted(v.Summary), "Post": v.Post, "Placed": v.Placed, "Base": v.Base, "Live": v.Live, "Drawn": v.Drawn, "After": v.After,
		"Message": v.Message, "Quote": v.Quote, "Referrer": v.referrer(), "Meta": v.Meta, "Form": v.Form, "Link": v.Link, "Or": v.Or, "Library": v.Library, "Stop": v.Stop, "Report": v.Report, "Leave": v.Leave, "Remove": v.Remove, "RemoveAs": v.RemoveAs,
	}
	parts := make([]refPart, 0, len(v.Parts))
	for _, p := range v.Parts {
		parts = append(parts, refPart{Name: p.Name, Href: p.Href, Image: p.Image, Slots: trusted(p.Slots)})
	}
	data["Parts"] = parts
	if v.App != nil {
		data["App"] = map[string]any{"Open": trustedAddress(v.App.Open), "Get": v.App.Get}
	}
	var b strings.Builder
	if err := reference.Execute(&b, data); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// trustedAddress is an address this server built, as the template got it.
func trustedAddress(s string) template.URL { return template.URL(s) } //nolint:gosec // the reference, in tests only

// nasty are texts that each escaping rule treats differently.
var nasty = []string{
	"", "Plan", hostile, "a+b & c < d > e \"q\" 'q'", "nul\x00byte", "bad utf8 \xff\xfe end", "línea ‑ 日本語 🎼",
	"javascript:alert(1)", "JavaScript:alert(1)", " javascript:alert(1)", "java\nscript:x", "data:text/html,<script>",
	"https://cadenza.test/p/abc?x=1&y=2#frag", "HTTPS://CADENZA.TEST/", "http://h/a b(c)'d\"", "mailto:a@b.test", "/p/abc/files/0f",
	"a/b:c", "cadenza://open?url=https%3A%2F%2Fh%2Fp", "%41%zz%", "100%", "back\\slash", "tab\there\r\n", "\u2028line\u2029sep",
	"<!-- c -->", "]]>", "</style><style>*{}", "{{.Title}}", "`tick`", "=x onmouseover=y", "null", "0", "$",
}

// views are the shapes of page the server draws, each with s in every field.
func views(s string) map[string]view {
	file := []library.AttachmentView{{File: &media.FileRef{Name: s, SHA256: s, Type: s}},
		{Template: s, Data: json.RawMessage(`{"slots":[]}`)}}
	plain := &form{Action: s, Token: s, CSRF: s, Button: s}
	named := &form{Action: s, CSRF: s, Button: s, As: s}
	check := &form{Action: "/i/" + s, Token: s, CSRF: s, Button: s, TurnstileKey: s + "k", TurnstileAction: s}
	cp := func(version int) *sharing.Copy {
		return &sharing.Copy{Content: sharing.CopyContent{Title: s, Version: version, Post: library.PostView{Lang: s}}}
	}
	parts := []part{{Image: true, Href: s, Name: s}, {Href: s + "x", Name: s}, {Name: s, Slots: markup("<div>" + s + "</div>")},
		{Image: true, Name: s}, {}}
	return map[string]view{
		"message":           {Title: s, Message: s},
		"message, empty":    {},
		"message, quoting":  {Title: s, Meta: s, Message: s, Quote: []string{s, s}},
		"message with link": {Title: s, Message: s, Link: &link{Href: s, Text: s}, Report: s},
		"form":              {Title: s, Message: s, Form: plain, Remove: s, RemoveAs: s},
		"form with check":   {Title: s, Message: s, Form: check, Link: &link{}, Report: s, Remove: s, RemoveAs: s},
		"form with a stop":  {Title: s, Message: s, Form: plain, Stop: s},
		"form with a name":  {Title: s, Form: named},
		"form on a phone":   {Title: s, Form: plain, App: &appBar{Open: s, Get: s}},
		"two ways on":       {Title: s, Message: s, Link: &link{Href: s, Text: s, Button: true}, Or: &link{Href: s, Text: s}},
		"door, signed out":  {Title: s, Meta: s, Message: s, Link: &link{Href: s, Text: s, Button: true}},
		"door":              {Title: s, Meta: s, Message: s, Form: &form{Action: s, Token: s, CSRF: s, Button: s, As: s, Decline: s}},
		"copy, bare":        {Copy: cp(0), Title: s},
		"copy": {Copy: cp(3), Title: s, By: s, Note: s, Base: s, Summary: markup("<p>" + s + "</p>"),
			Post: file, Parts: parts, Report: s, Leave: s, Remove: s, RemoveAs: s},
		"copy of a text with a picture": {Copy: cp(1), Title: s, Base: s, Summary: markup("<p>" + s + "</p>"), Placed: file},
		"copy for a person":             {Copy: cp(-1), Title: s, By: s, Note: s, Base: s, Live: s, Library: s, After: 41, Parts: parts[:1], Remove: s, RemoveAs: s},
		"copy on a phone": {Copy: cp(12), Title: s, Base: s, Live: s, Post: []library.AttachmentView{},
			App: &appBar{Open: s}, Leave: s},
		"copy with data that is not JSON": {Copy: cp(1), Title: s, Base: s,
			Post: []library.AttachmentView{{Template: s, Data: json.RawMessage(s + `</script><!-- */ <SCRIPT>`)}}},
	}
}

func comparePages(t *testing.T, s string) {
	t.Helper()
	for name, v := range views(s) {
		if got, want := pageHTML(v), referencePage(t, v); got != want {
			t.Errorf("%s page with %q differs from the template.\n got: %s\nwant: %s", name, s, got, want)
		}
	}
}

func TestPageMatchesTheTemplate(t *testing.T) {
	for _, s := range nasty {
		comparePages(t, s)
	}
	// Every byte, and every byte after a letter, a percent sign and a colon.
	for c := range 256 {
		for _, s := range []string{string([]byte{byte(c)}), "a" + string([]byte{byte(c)}) + "b", "%" + string([]byte{byte(c)}) + "1", "x:" + string([]byte{byte(c)})} {
			comparePages(t, s)
		}
	}
}

func FuzzPageMatchesTheTemplate(f *testing.F) {
	for _, s := range nasty {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) { comparePages(t, s) })
}

// Each escaper against the one html/template uses in the same place.
func TestEscapersMatchTheTemplate(t *testing.T) {
	places := map[string]struct {
		tmpl string
		esc  func(string) string
		data func(string) any
	}{
		"text":      {`<p>{{.}}</p>`, func(s string) string { return "<p>" + escText(s) + "</p>" }, func(s string) any { return s }},
		"title":     {`<title>{{.}}</title>`, func(s string) string { return "<title>" + escText(s) + "</title>" }, func(s string) any { return s }},
		"attribute": {`<i title="{{.}}">`, func(s string) string { return `<i title="` + escText(s) + `">` }, func(s string) any { return s }},
		"link":      {`<a href="{{.}}">`, func(s string) string { return `<a href="` + escLink(s) + `">` }, func(s string) any { return s }},
		"address":   {`<a href="{{.}}">`, func(s string) string { return `<a href="` + escAddress(s) + `">` }, func(s string) any { return trustedAddress(s) }},
		"json": {`<script type="application/json">{{.}}</script>`,
			func(s string) string {
				return `<script type="application/json">` + scriptJSON(jsonText(s)) + "</script>"
			},
			func(s string) any { return jsonText(s) }},
		"json that can't be written": {`<script type="application/json">{{.}}</script>`,
			func(s string) string { return `<script type="application/json">` + scriptJSON(noJSON(s)) + "</script>" },
			func(s string) any { return noJSON(s) }},
	}
	for name, p := range places {
		tmpl := template.Must(template.New(name).Parse(p.tmpl))
		for _, s := range append([]string{"1", "true", `"s"`, "[1]", "{}", "x y", "-1", "1e9", "*/</ScRiPt><script><!--"}, nasty...) {
			var want strings.Builder
			if err := tmpl.Execute(&want, p.data(s)); err != nil {
				t.Fatal(err)
			}
			if got := p.esc(s); got != want.String() {
				t.Errorf("%s of %q: got %s, want %s", name, s, got, want.String())
			}
		}
	}
}

// jsonText writes itself as JSON without a check, as a broken attachment
// would: whatever it holds must not leave the script element.
type jsonText string

func (j jsonText) MarshalJSON() ([]byte, error) { return []byte(j), nil }

// noJSON fails to write itself, with its text as the reason.
type noJSON string

func (n noJSON) MarshalJSON() ([]byte, error) { return nil, errors.New(string(n)) }
