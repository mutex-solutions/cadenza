//go:build !race

package template

import (
	"strings"
	"testing"
	"time"
)

func TestFillAtHTMLLimit(t *testing.T) {
	for _, shape := range []struct {
		name, start, unit, end string
		invalid                bool
	}{
		{"tags", "", "<b>", "", false},
		{"entities", `<p title="`, "&amp;", `">`, false},
		{"braces", "", "{ ", "{{", true},
		{"comments", "", "<br>", "<!--x-->", true},
		{"attributes", "<p", " a", ">", false},
		{"nested lists", "{{#rows}}", "{{#rows}}", "{{/rows}}", true},
	} {
		t.Run(shape.name, func(t *testing.T) {
			n := (64 << 10) - len(shape.start) - len(shape.end)
			b := exampleBlock(shape.start + strings.Repeat(shape.unit, n/len(shape.unit)) + strings.Repeat(" ", n%len(shape.unit)) + shape.end)
			best := time.Hour
			for range 3 {
				start := time.Now()
				_, err := Fill(b, b.Sample)
				best = min(best, time.Since(start))
				if (err != nil) != shape.invalid {
					t.Fatalf("unexpected fill result: %v", err)
				}
			}
			if best > 50*time.Millisecond {
				t.Errorf("64 KB fill took %v", best)
			}
		})
	}
}
