package sizecheck

import "sort"

// groupingCalls take a callback that only groups others (a test suite). They
// are not measured; the callbacks inside them are.
var groupingCalls = map[string]bool{"describe": true}

// topLevelCallbacks returns the anonymous functions that no named function
// and no other measured callback contains, named after the call they are
// passed to: `it:callback`, `forEach:callback`, or `callback` when there is
// no call.
func (t *tsText) topLevelCallbacks(named, anon []fn) []fn {
	sort.Slice(anon, func(i, j int) bool { return anon[i].open < anon[j].open })
	var out []fn
	for _, a := range anon {
		if enclosed(named, a) || enclosed(out, a) {
			continue
		}
		callee := t.calleeOf(a.open)
		if groupingCalls[callee] {
			continue
		}
		a.name = "callback"
		if callee != "" {
			a.name = callee + ":callback"
		}
		out = append(out, a)
	}
	return out
}

// enclosed reports whether a function in list contains a, by lines.
func enclosed(list []fn, a fn) bool {
	for _, f := range list {
		if f.end > 0 && f.open != a.open && f.start <= a.start && a.end <= f.end {
			return true
		}
	}
	return false
}

// calleeOf returns the name of the call whose argument list holds offset i,
// or "" when i is not inside a call's parentheses.
func (t *tsText) calleeOf(i int) string {
	depth := 0
	for k := i - 1; k >= 0; k-- {
		switch t.c[k] {
		case ')', ']', '}':
			depth++
		case '[', '{':
			if depth == 0 {
				return ""
			}
			depth--
		case '(':
			if depth == 0 {
				word, _ := t.wordBefore(k)
				return word
			}
			depth--
		}
	}
	return ""
}
