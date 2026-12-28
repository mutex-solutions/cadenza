package kernel

import (
	"strings"
	"testing"
	"time"
)

// A long text is read once: the marks on a letter are not read again for
// every sign that follows them.
func TestSeenSignsReadsALongTextOnce(t *testing.T) {
	const n = 8000
	marked := "a" + strings.Repeat("\u0301", n)
	for name, sign := range map[string]string{"a direction mark": "\u200e", "a joiner": "\u200d"} {
		text := marked + strings.Repeat(sign, n)
		best := time.Hour
		for range 3 {
			start := time.Now()
			seen, escaped := SeenSigns(text), EscapeUnseen(text)
			best = min(best, time.Since(start))
			if seen != marked || strings.Count(escaped, `\u`) != n {
				t.Fatalf("%s: %d bytes are seen, %d signs escaped", name, len(seen), strings.Count(escaped, `\u`))
			}
			if best < 100*time.Millisecond {
				break
			}
		}
		if best > 100*time.Millisecond {
			t.Errorf("%s: %d marks and %d signs took %v", name, n, n, best)
		}
	}
}
