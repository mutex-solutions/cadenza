//go:build !race

package template

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/testkit/pace"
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
			block := func(size int) CustomBlock {
				n := size - len(shape.start) - len(shape.end)
				return exampleBlock(shape.start + strings.Repeat(shape.unit, n/len(shape.unit)) + strings.Repeat(" ", n%len(shape.unit)) + shape.end)
			}
			fill := func(b CustomBlock) {
				_, err := Fill(b, b.Sample)
				if (err != nil) != shape.invalid {
					t.Fatalf("%d bytes: unexpected fill result: %v", len(b.HTML), err)
				}
			}
			parts, limit := 8, 2.5 // Equal bytes cost 1x for linear growth and 8x for quadratic growth.
			if shape.name == "entities" {
				// At 8 KiB blockAttr uses a different regexp algorithm. Compare 16 to 64 KiB instead.
				parts, limit = 4, 1.8 // Two doublings instead of three: just below 2.5^(2/3).
			}
			small, large := block(64<<10/parts), block(64<<10)
			ratio := pace.SerialGrowth(9, parts, limit, func() { fill(small) }, func() { fill(large) })
			t.Logf("64 KiB vs %d fills of %d KiB: %.2fx", parts, 64/parts, ratio)
			if ratio > limit {
				t.Errorf("fill time grew disproportionately: %.2fx for the same bytes", ratio)
			}
		})
	}
}
