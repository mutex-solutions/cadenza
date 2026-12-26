package publicpage

import (
	"regexp"
	"strings"
	"testing"
)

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
