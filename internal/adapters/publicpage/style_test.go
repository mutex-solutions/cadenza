package publicpage

import (
	"regexp"
	"strings"
	"testing"
)

// A message, such as the door of a link, says whose page it is and is as wide as its buttons; a copy has the width of
// a page to read. Whatever takes the focus shows it.
func TestMessagePageIsOneNarrowColumnWithTheMark(t *testing.T) {
	door := pageHTML(view{Title: "Lan shares a note with you", Message: "You can view it."})
	for _, want := range []string{`<main class="door">`, `<p class="mark">Cadenza</p>`} {
		if !strings.Contains(door, want) {
			t.Errorf("no %s in %s", want, door)
		}
	}
	for _, want := range []string{".door{max-width:23.75rem}", "form{display:grid;gap:.625rem;max-width:23.75rem", "button:focus-visible{outline:2px solid var(--pencil)"} {
		if !strings.Contains(style, want) {
			t.Errorf("the style has no %s", want)
		}
	}
}

// Charts and diagrams take their colours from these names (theme-colors.ts in the viewer); one the page doesn't set
// would be drawn in the viewer's stand-in.
func TestPageStyleNamesEveryColourOfADrawing(t *testing.T) {
	light, dark, ok := strings.Cut(style, "@media (prefers-color-scheme:dark)")
	if !ok {
		t.Fatal("the pages have no dark colours")
	}
	for _, name := range []string{"bg", "surface", "line", "text", "muted", "accent", "good", "bad", "warn", "a1", "a2", "a3"} {
		m := regexp.MustCompile(`--cz-` + name + `:var\((--[a-z0-9]+)\)`).FindStringSubmatch(style)
		if m == nil {
			t.Errorf("--cz-%s is not set", name)
			continue
		}
		if !strings.Contains(light, m[1]+":#") || !strings.Contains(dark, m[1]+":#") {
			t.Errorf("--cz-%s is %s, which has no colour in light or dark", name, m[1])
		}
	}
}
