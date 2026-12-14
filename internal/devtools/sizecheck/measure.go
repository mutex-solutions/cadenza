package sizecheck

import (
	"bytes"
	"fmt"
	"regexp"
)

// Measure is one counted thing: a file's lines, or a function's lines or
// arguments.
type Measure struct {
	Metric Metric
	Path   string // slash-separated, relative to the repository root
	Name   string // function name; empty for a file
	Value  int
	Limit  Limit
}

// Key identifies a measure in the baseline.
func (m Measure) Key() string {
	if m.Name == "" {
		return fmt.Sprintf("%s %s", m.Metric, m.Path)
	}
	return fmt.Sprintf("%s %s %s", m.Metric, m.Path, m.Name)
}

// fn is a function found in a source file.
type fn struct {
	name       string
	start, end int // 1-based lines; end is 0 when only arguments are known
	args       int
	open       int // offset of the parameter list (TypeScript only)
}

// generatedHeader is the standard marker for generated files
// (https://go.dev/s/generatedcode), used for TypeScript too.
var generatedHeader = regexp.MustCompile(`^// Code generated .* DO NOT EDIT\.$`)

// headerLines is how far from the top the generated marker is looked for.
const headerLines = 10

// IsGenerated reports whether a file carries the generated-code marker near
// its top.
func IsGenerated(src []byte) bool {
	lines := bytes.SplitN(src, []byte("\n"), headerLines+1)
	for i, line := range lines {
		if i == headerLines {
			break
		}
		if generatedHeader.Match(bytes.TrimRight(line, "\r")) {
			return true
		}
	}
	return false
}

// countLines counts lines the way an editor shows them.
func countLines(src []byte) int {
	if len(src) == 0 {
		return 0
	}
	n := bytes.Count(src, []byte("\n"))
	if src[len(src)-1] != '\n' {
		n++
	}
	return n
}

// MeasureFile returns the measures of one file. It returns nothing for
// languages it doesn't know.
func MeasureFile(name string, src []byte, limits Limits) ([]Measure, error) {
	var fns []fn
	switch LanguageOf(name) {
	case Go:
		var err error
		if fns, err = goFuncs(name, src); err != nil {
			return nil, err
		}
	case TypeScript:
		fns = tsFuncs(src)
	default:
		return nil, nil
	}
	out := []Measure{{Metric: FileLines, Path: name, Value: countLines(src), Limit: limits.fileLimit(name)}}
	for _, f := range uniqueNames(fns) {
		if f.end > 0 {
			out = append(out, Measure{Metric: FuncLines, Path: name, Name: f.name,
				Value: f.end - f.start + 1, Limit: limits.funcLimit(name, f.name)})
		}
		out = append(out, Measure{Metric: Args, Path: name, Name: f.name, Value: f.args, Limit: limits.Args})
	}
	return out, nil
}

// uniqueNames suffixes repeated function names (#2, #3) so every function has
// its own baseline key.
func uniqueNames(fns []fn) []fn {
	seen := map[string]int{}
	out := make([]fn, len(fns))
	for i, f := range fns {
		seen[f.name]++
		if n := seen[f.name]; n > 1 {
			f.name = fmt.Sprintf("%s#%d", f.name, n)
		}
		out[i] = f
	}
	return out
}
