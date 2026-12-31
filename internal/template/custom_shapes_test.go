//go:build !race

package template

import (
	"slices"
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
			block := func(size int) CustomBlock {
				n := size - len(shape.start) - len(shape.end)
				return exampleBlock(shape.start + strings.Repeat(shape.unit, n/len(shape.unit)) + strings.Repeat(" ", n%len(shape.unit)) + shape.end)
			}
			measure := func(b CustomBlock, count int) time.Duration {
				start := time.Now()
				for range count {
					_, err := Fill(b, b.Sample)
					if (err != nil) != shape.invalid {
						t.Fatalf("%d bytes: unexpected fill result: %v", len(b.HTML), err)
					}
				}
				return time.Since(start)
			}

			// Compare equal byte counts. Alternate the order and take the median
			// so a scheduling pause in either measurement carries little weight.
			small, large := block(8<<10), block(64<<10)
			var ratios [9]float64
			for i := range ratios {
				var parts, whole time.Duration
				if i%2 == 0 {
					parts = measure(small, 8)
					whole = measure(large, 1)
				} else {
					whole = measure(large, 1)
					parts = measure(small, 8)
				}
				ratios[i] = float64(whole) / float64(parts)
			}
			slices.Sort(ratios[:])
			ratio := ratios[len(ratios)/2]
			t.Logf("64 KiB vs eight 8 KiB fills: median %.2fx", ratio)
			if ratio > 2.5 { // Linear growth gives 1x, quadratic growth gives 8x.
				t.Errorf("fill time grew disproportionately: %.2fx for the same bytes", ratio)
			}
		})
	}
}
