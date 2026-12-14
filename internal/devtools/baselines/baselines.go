// Package baselines keeps the repository's baselines shrink-only: the size
// baseline, the complexity exclusions in .golangci.yml, the Prettier ignore
// list and the web bundle baseline may lose or lower entries, never gain or raise one. It compares
// each file with its version at the merge base; the command is
// cmd/cadenza-check.
package baselines

import (
	"bufio"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/devtools/sizecheck"
)

// Entries maps an entry to the size it allows (0 when it has no size).
type Entries map[string]int

// Kind reads one kind of baseline file.
type Kind struct {
	Path  string
	Parse func(text string) (Entries, error)
}

// Kinds are the baselines this repository keeps.
var Kinds = []Kind{
	{Path: "scripts/size-baseline.txt", Parse: SizeEntries},
	{Path: ".golangci.yml", Parse: ComplexityEntries},
	{Path: "web/.prettierignore", Parse: LineEntries},
	{Path: "web/size-baseline.txt", Parse: KeyedEntries},
}

// SizeEntries reads the size baseline.
func SizeEntries(text string) (Entries, error) {
	b, err := sizecheck.ParseBaseline(strings.NewReader(text))
	if err != nil {
		return nil, err
	}
	out := Entries{}
	for k, v := range b.Entries {
		out[k] = v
	}
	for p := range b.Generated {
		out["generated "+p] = 0
	}
	return out, nil
}

var (
	rulePath    = regexp.MustCompile(`^\s*- path: (\S+)\s*$`)
	cycloFuncs  = regexp.MustCompile("^\\s*text: 'of func `\\((.*)\\)` is high'\\s*$")
	cycloLinter = regexp.MustCompile(`^\s*linters: \[gocyclo\]\s*$`)
)

// ComplexityEntries reads the gocyclo exclusions of .golangci.yml: one entry
// per file and function. It expects the layout the file uses: `- path:`,
// then `linters: [gocyclo]`, then the `text:` alternatives.
func ComplexityEntries(text string) (Entries, error) {
	out := Entries{}
	path, cyclo := "", false
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		line := sc.Text()
		if m := rulePath.FindStringSubmatch(line); m != nil {
			path, cyclo = m[1], false
			continue
		}
		if cycloLinter.MatchString(line) {
			cyclo = true
			continue
		}
		if m := cycloFuncs.FindStringSubmatch(line); m != nil && cyclo {
			for _, f := range strings.Split(m[1], "|") {
				out[path+" "+f] = 0
			}
		}
	}
	return out, sc.Err()
}

// LineEntries reads a list with one entry per line; `#` starts a comment.
func LineEntries(text string) (Entries, error) {
	out := Entries{}
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			out[line] = 0
		}
	}
	return out, nil
}

// KeyedEntries reads "<key> <size>" lines, such as the web bundle baseline's
// "assets/chart.js 219"; `#` starts a comment.
func KeyedEntries(text string) (Entries, error) {
	out := Entries{}
	for i, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		size, err := strconv.Atoi(fields[len(fields)-1])
		if len(fields) != 2 || err != nil {
			return nil, fmt.Errorf("line %d: want \"<key> <size>\", got %q", i+1, line)
		}
		out[fields[0]] = size
	}
	return out, nil
}

// Grown returns the entries of now that are new or larger than in before.
func Grown(before, now Entries) []string {
	var out []string
	for k, v := range now {
		old, ok := before[k]
		switch {
		case !ok:
			out = append(out, fmt.Sprintf("added: %s", k))
		case v > old:
			out = append(out, fmt.Sprintf("raised from %d to %d: %s", old, v, k))
		}
	}
	sort.Strings(out)
	return out
}

// Renamed returns the entries with each renamed file's old path replaced by
// its new one, so moving a listed file (renames maps old path to new) is not
// seen as adding an entry. A path appears in a key as a field of its own,
// either plain (the size baseline) or as the regular expression
// .golangci.yml uses (`internal/cli/client\.go$`).
func (e Entries) Renamed(renames map[string]string) Entries {
	if len(renames) == 0 {
		return e
	}
	fields := map[string]string{}
	for old, now := range renames {
		fields[old] = now
		fields[regexp.QuoteMeta(old)+"$"] = regexp.QuoteMeta(now) + "$"
	}
	out := Entries{}
	for k, v := range e {
		parts := strings.Split(k, " ")
		for i, p := range parts {
			if now, ok := fields[p]; ok {
				parts[i] = now
			}
		}
		out[strings.Join(parts, " ")] = v
	}
	return out
}
