package compare

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/bench/result"
)

// nights makes one full-tier run per p99 of thread-view (library stays 7 ms).
func nights(p99s ...float64) []result.Run {
	var out []result.Run
	for _, p := range p99s {
		r := run(0, map[string][3]float64{"thread-view": {0.5, 0.9, p}, "library": {4, 6, 7}})
		r.Tier = "full"
		out = append(out, r)
	}
	return out
}

func TestNightlyCatchesAP99Regression(t *testing.T) {
	r := Judge(Inputs{Head: nights(9), History: nights(4, 5, 4.5, 6)})
	if len(r.Failures) != 1 || !strings.Contains(r.Failures[0], "thread-view p99 regressed since the last 4 nights: 9.00 ms (median 4.75, highest 6.00)") {
		t.Fatalf("failures %v", r.Failures)
	}
	if r.TailNights != 4 || !strings.Contains(r.Markdown(), "compared with the last 4 nights") {
		t.Fatalf("comment does not say what it compared:\n%s", r.Markdown())
	}
}

func TestNightlyToleratesNoise(t *testing.T) {
	cases := map[string]struct {
		tonight float64
		history []float64
	}{
		"within the range of recent nights": {9, []float64{4, 9.5, 5}},
		"above the range but not 50% over":  {6.5, []float64{4.5, 5, 4.8}},
		"50% over but not 2 ms":             {1.6, []float64{1, 1.1, 0.9}},
		"no history":                        {9, nil},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if r := Judge(Inputs{Head: nights(c.tonight), History: nights(c.history...)}); len(r.Failures) != 0 {
				t.Fatalf("failures %v", r.Failures)
			}
		})
	}
}

func TestQuickTierCommentSaysWhatGuardsP99(t *testing.T) {
	md := Compare(runs(5, 0.1, normal), runs(5, 0.1, normal)).Markdown()
	if !strings.Contains(md, "What guards p99: its budget, checked on every run") || !strings.Contains(md, "last 7 nights") {
		t.Fatalf("comment does not say what guards p99:\n%s", md)
	}
}
