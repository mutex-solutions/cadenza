package publicpage

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

const hostile = `</script></title><script>alert(1)</script>"' onload='x`

func draw(t *testing.T, v view) string {
	t.Helper()
	s, err := pageHTML(v)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// hostileCopy has the hostile text in every field a copy's page shows.
func hostileCopy() view {
	return view{
		Title: hostile, By: hostile, Note: hostile, Base: hostile, Live: hostile, Report: hostile, Remove: hostile,
		Copy:  &sharing.Copy{Content: sharing.CopyContent{Title: hostile}},
		App:   &appBar{Open: hostile, Get: hostile},
		Post:  []library.AttachmentView{{File: &media.FileRef{Name: hostile}}},
		Parts: []part{{Image: true, Href: hostile, Name: hostile}, {Href: hostile, Name: hostile}},
	}
}

// Nothing in a view can start a tag, close an element or leave an attribute.
func TestPageEscapesEveryField(t *testing.T) {
	message := view{Title: hostile, Message: hostile, Link: &link{Href: hostile, Text: hostile},
		Form: &form{Action: hostile, Token: hostile, CSRF: hostile, Button: hostile, TurnstileKey: hostile, TurnstileAction: hostile}}
	for name, v := range map[string]view{"copy": hostileCopy(), "message": message} {
		got := draw(t, v)
		// Quotes are fine inside the attachments' JSON (the next test reads it).
		if before, rest, ok := strings.Cut(got, `id="cz-post">`); ok {
			_, after, _ := strings.Cut(rest, "</script>")
			got = before + after
		}
		for _, never := range []string{"<script>alert", `"' onload`, "' onload='", "</script></title>"} {
			if strings.Contains(got, never) {
				t.Errorf("%s page has %q:\n%s", name, never, got)
			}
		}
	}
}

// The viewer reads the attachments back exactly from the page.
func TestPageCarriesTheAttachmentsAsJSON(t *testing.T) {
	_, rest, _ := strings.Cut(draw(t, hostileCopy()), `id="cz-post">`)
	raw, _, _ := strings.Cut(rest, "</script>")
	var got []library.AttachmentView
	if err := json.Unmarshal([]byte(raw), &got); err != nil || len(got) != 1 || got[0].File.Name != hostile {
		t.Fatalf("attachments %+v, %v in %s", got, err, raw)
	}
}

// Links open pages, never scripts.
func TestPageLinksRefuseOtherSchemes(t *testing.T) {
	for in, want := range map[string]string{
		"/p/s/files/ab":                "/p/s/files/ab",
		"/report?url=https%3A%2F%2Fx":  "/report?url=https%3A%2F%2Fx",
		"https://cadenza.test/shared":  "https://cadenza.test/shared",
		"HTTP://cadenza.test/a:b":      "HTTP://cadenza.test/a:b",
		"mailto:a@b.c":                 "mailto:a@b.c",
		"javascript:alert(1)":          "#",
		" JavaScript:alert(1)":         "#",
		"java\nscript:alert(1)":        "#",
		"data:text/html,<script>":      "#",
		"cadenza://open?url=something": "#",
	} {
		if got := webURL(in); got != want {
			t.Errorf("webURL(%q) = %q, want %q", in, got, want)
		}
	}
	got := draw(t, view{Link: &link{Href: "javascript:alert(1)", Text: "Open"}})
	if !strings.Contains(got, `<a href="#">Open</a>`) {
		t.Errorf("page links to a script: %s", got)
	}
}
