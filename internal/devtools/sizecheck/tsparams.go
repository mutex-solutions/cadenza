package sizecheck

import (
	"bytes"
	"regexp"
)

// countParams counts the parameters in a TypeScript parameter list, ignoring
// a `this` parameter (a type annotation, not an argument).
func countParams(list []byte) int {
	n, depth, segStart := 0, 0, 0
	flush := func(end int) {
		if seg := bytes.TrimSpace(list[segStart:end]); len(seg) > 0 && !isThisParam(seg) {
			n++
		}
	}
	for i, ch := range list {
		if ch == '>' && i > 0 && list[i-1] == '=' {
			continue // the arrow of a function type, not a closing bracket
		}
		depth += bracketDelta(ch)
		if ch == ',' && depth == 0 {
			flush(i)
			segStart = i + 1
		}
	}
	flush(len(list))
	return n
}

var thisParam = regexp.MustCompile(`^this\s*(?::|$)`)

func isThisParam(seg []byte) bool { return thisParam.Match(seg) }

// bracketDelta is +1 for an opening bracket (angle brackets included), -1
// for a closing one and 0 otherwise.
func bracketDelta(ch byte) int {
	switch ch {
	case '(', '[', '{', '<':
		return 1
	case ')', ']', '}', '>':
		return -1
	}
	return 0
}
