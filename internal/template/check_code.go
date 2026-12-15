// Checks for the code blocks: code, diff and diagram.

package template

import (
	"strings"
)

func checkCode(c *checker, where string, v any) any {
	shape := specs[BlockCode].shape
	m, ok := c.obj(where, v, specs[BlockCode].noun, shape, "language", "code", "filename")
	if !ok {
		return nil
	}
	out := map[string]any{}
	if b, ok := c.field(m, where, "code", shape); ok {
		if s, ok := c.str(where+` field "code"`, b, MaxCodeChars, true); ok {
			out["code"] = s
		}
	}
	c.optStr(m, out, where, "language")
	c.optStr(m, out, where, "filename")
	return out
}

func checkDiff(c *checker, where string, v any) any {
	shape := specs[BlockDiff].shape
	m, ok := c.obj(where, v, specs[BlockDiff].noun, shape, "diff", "filename")
	if !ok {
		return nil
	}
	out := map[string]any{}
	if b, ok := c.field(m, where, "diff", shape); ok {
		if s, ok := c.str(where+` field "diff"`, b, MaxCodeChars, true); ok {
			if !looksLikeDiff(s) {
				c.add(where+` field "diff" is not a unified diff (no "@@" hunk line)`,
					"pass unified diff text, e.g. the output of git diff")
			} else {
				out["diff"] = s
			}
		}
	}
	c.optStr(m, out, where, "filename")
	return out
}

// looksLikeDiff reports whether s has at least one unified-diff hunk header.
func looksLikeDiff(s string) bool {
	for line := range strings.SplitSeq(s, "\n") {
		if strings.HasPrefix(line, "@@") {
			return true
		}
	}
	return false
}

func checkDiagram(c *checker, where string, v any) any {
	shape := specs[BlockDiagram].shape
	m, ok := c.obj(where, v, specs[BlockDiagram].noun, shape, "mermaid")
	if !ok {
		return nil
	}
	b, ok := c.field(m, where, "mermaid", shape)
	if !ok {
		return nil
	}
	s, ok := c.str(where+` field "mermaid"`, b, MaxMermaidChars, true)
	if !ok {
		return nil
	}
	return map[string]any{"mermaid": s}
}
