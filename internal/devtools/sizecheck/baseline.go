package sizecheck

import (
	"bufio"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
)

// Baseline lists what was already over a hard limit, with its size then, and
// files that are generated but don't carry the marker.
type Baseline struct {
	Entries   map[string]int  // Measure.Key() → the size allowed
	Generated map[string]bool // paths skipped as generated
}

// NewBaseline returns an empty baseline.
func NewBaseline() Baseline {
	return Baseline{Entries: map[string]int{}, Generated: map[string]bool{}}
}

// ParseBaseline reads a baseline file. Lines are `generated <path>` or
// `<metric> <path> [<function>] <size>`; `#` starts a comment.
func ParseBaseline(r io.Reader) (Baseline, error) {
	b := NewBaseline()
	sc := bufio.NewScanner(r)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Fields(line)
		if f[0] == "generated" && len(f) == 2 {
			b.Generated[f[1]] = true
			continue
		}
		if !knownMetric(Metric(f[0])) || len(f) < 3 || len(f) > 4 {
			return b, fmt.Errorf("baseline line %d: want `<metric> <path> [<function>] <size>`, got %q", n, line)
		}
		size, err := strconv.Atoi(f[len(f)-1])
		if err != nil {
			return b, fmt.Errorf("baseline line %d: size %q is not a number", n, f[len(f)-1])
		}
		b.Entries[strings.Join(f[:len(f)-1], " ")] = size
	}
	return b, sc.Err()
}

func knownMetric(m Metric) bool { return m == FileLines || m == FuncLines || m == Args }

// baselineHeader explains the file to whoever opens it.
const baselineHeader = `# Size baseline: files and functions that were already over the hard limits of
# the code guidelines (§4) when the check started. It may only shrink: a listed
# entry may not grow, and when one shrinks or is split, lower or remove it with
#   make size-baseline
# which never adds or raises an entry. New code must fit the limits.
# Format: <metric> <path> [<function>] <size>, or: generated <path>
`

// Write writes the baseline in a stable order.
func (b Baseline) Write(w io.Writer) error {
	var lines []string
	for p := range b.Generated {
		lines = append(lines, "generated "+p)
	}
	for k, v := range b.Entries {
		lines = append(lines, fmt.Sprintf("%s %d", k, v))
	}
	sort.Strings(lines)
	_, err := io.WriteString(w, baselineHeader+"\n"+strings.Join(lines, "\n")+"\n")
	return err
}

// Shrink returns the baseline lowered to today's sizes: entries now within
// the limit or gone are dropped. It never adds or raises an entry.
func (b Baseline) Shrink(measures []Measure) Baseline {
	now := map[string]Measure{}
	for _, m := range measures {
		now[m.Key()] = m
	}
	out := NewBaseline()
	for p := range b.Generated {
		out.Generated[p] = true
	}
	for k, size := range b.Entries {
		m, ok := now[k]
		if !ok || m.Value <= m.Limit.Hard {
			continue
		}
		out.Entries[k] = min(size, m.Value)
	}
	return out
}

// Seed returns a baseline of everything over a hard limit. It is for
// creating the file once; after that the baseline only shrinks.
func Seed(measures []Measure, generated map[string]bool) Baseline {
	out := NewBaseline()
	for p := range generated {
		out.Generated[p] = true
	}
	for _, m := range measures {
		if m.Value > m.Limit.Hard {
			out.Entries[m.Key()] = m.Value
		}
	}
	return out
}
