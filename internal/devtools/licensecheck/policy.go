package licensecheck

import (
	"bufio"
	"fmt"
	"io"
	"sort"
	"strings"
)

// Policy is the list of allowed licences and of packages reviewed by hand.
type Policy struct {
	Allowed    map[string]bool
	Exceptions map[string]string // "<ecosystem> <name>@<version>" → the reviewed licence and why
}

// ParsePolicy reads a policy file:
//
//	allow <SPDX id>
//	exception <go|npm> <name>@<version> <licence>: <why>
//
// An exception names one version: an upgrade is reviewed again. `#` starts
// a comment.
func ParsePolicy(r io.Reader) (Policy, error) {
	p := Policy{Allowed: map[string]bool{}, Exceptions: map[string]string{}}
	sc := bufio.NewScanner(r)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Fields(line)
		switch {
		case f[0] == "allow" && len(f) == 2:
			p.Allowed[f[1]] = true
		case f[0] == "exception" && len(f) >= 4 && (f[1] == "go" || f[1] == "npm") && strings.LastIndex(f[2], "@") > 0:
			p.Exceptions[f[1]+" "+f[2]] = strings.Join(f[3:], " ")
		default:
			return p, fmt.Errorf("licence policy line %d: want `allow <id>` or `exception <go|npm> <name>@<version> <licence>: <why>`, got %q", n, line)
		}
	}
	return p, sc.Err()
}

// Dep is one dependency and its declared or detected licence.
type Dep struct {
	Ecosystem string // "go" or "npm"
	Name      string
	Version   string
	License   string // an SPDX expression, or Unknown
	Dir       string // where pnpm put an npm package, if it said
}

// Check returns one problem per dependency whose licence the policy doesn't
// allow, and per exception that no longer matches a dependency.
func (p Policy) Check(deps []Dep) []string {
	var problems []string
	used := map[string]bool{}
	for _, d := range deps {
		key := d.Ecosystem + " " + d.Name + "@" + d.Version
		if _, ok := p.Exceptions[key]; ok {
			used[key] = true
			continue
		}
		ok, err := Satisfies(d.License, func(id string) bool { return p.Allowed[id] })
		if err != nil || !ok {
			problems = append(problems, fmt.Sprintf(
				"%s %s@%s: licence %q is not on the Apache-2.0-compatible list. Replace the dependency, or if its licence is fine after review, add `exception %s %s@%s <licence>: <why>` to the policy.",
				d.Ecosystem, d.Name, d.Version, d.License, d.Ecosystem, d.Name, d.Version))
		}
	}
	for key := range p.Exceptions {
		if !used[key] {
			problems = append(problems, fmt.Sprintf("exception %q matches no dependency any more: remove it from the policy.", key))
		}
	}
	sort.Strings(problems)
	return problems
}
