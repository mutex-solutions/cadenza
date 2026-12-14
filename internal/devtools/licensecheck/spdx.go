package licensecheck

import (
	"fmt"
	"strings"
)

// Satisfies reports whether an SPDX licence expression such as
// "(MIT OR Apache-2.0)" or "MIT AND BSD-3-Clause" is met by the allowed
// licences: OR needs one side allowed, AND needs both. "X WITH exception" is
// judged by X.
func Satisfies(expr string, allowed func(id string) bool) (bool, error) {
	p := &spdxParser{tokens: tokenize(expr)}
	ok, err := p.or(allowed)
	if err != nil {
		return false, err
	}
	if p.pos != len(p.tokens) {
		return false, fmt.Errorf("licence expression %q: unexpected %q", expr, p.tokens[p.pos])
	}
	return ok, nil
}

func tokenize(expr string) []string {
	expr = strings.NewReplacer("(", " ( ", ")", " ) ").Replace(expr)
	return strings.Fields(expr)
}

type spdxParser struct {
	tokens []string
	pos    int
}

func (p *spdxParser) peek() string {
	if p.pos < len(p.tokens) {
		return p.tokens[p.pos]
	}
	return ""
}

func (p *spdxParser) or(allowed func(string) bool) (bool, error) {
	ok, err := p.and(allowed)
	for err == nil && strings.EqualFold(p.peek(), "OR") {
		p.pos++
		var right bool
		right, err = p.and(allowed)
		ok = ok || right
	}
	return ok, err
}

func (p *spdxParser) and(allowed func(string) bool) (bool, error) {
	ok, err := p.term(allowed)
	for err == nil && strings.EqualFold(p.peek(), "AND") {
		p.pos++
		var right bool
		right, err = p.term(allowed)
		ok = ok && right
	}
	return ok, err
}

func (p *spdxParser) term(allowed func(string) bool) (bool, error) {
	tok := p.peek()
	switch {
	case tok == "":
		return false, fmt.Errorf("licence expression ends early")
	case tok == "(":
		p.pos++
		ok, err := p.or(allowed)
		if err == nil && p.peek() != ")" {
			err = fmt.Errorf("licence expression: missing )")
		}
		p.pos++
		return ok, err
	case tok == ")" || strings.EqualFold(tok, "AND") || strings.EqualFold(tok, "OR"):
		return false, fmt.Errorf("licence expression: unexpected %q", tok)
	}
	p.pos++
	if strings.EqualFold(p.peek(), "WITH") {
		p.pos += 2
	}
	return allowed(strings.TrimSuffix(tok, "+")), nil
}
