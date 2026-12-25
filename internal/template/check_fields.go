// The checker's field helpers: strings, objects, arrays and numbers.

package template

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// need records that where holds the wrong kind of value.
func (c *checker) need(where, noun, shape string) {
	c.add(where+" needs "+noun, "pass "+shape)
}

// str checks a string field: type, emptiness and length in characters.
func (c *checker) str(where string, v any, limit int, required bool) (string, bool) {
	s, ok := v.(string)
	if !ok {
		c.add(where+" must be a string", `pass a JSON string, e.g. "..."`)
		return "", false
	}
	if required && strings.TrimSpace(s) == "" {
		c.add(where+" is empty", "write some text there")
		return "", false
	}
	if n := utf8.RuneCountInString(s); n > limit {
		c.add(fmt.Sprintf("%s is %d characters; the limit is %d", where, n, limit),
			lengthFix(c.block, limit))
		return "", false
	}
	return s, true
}

// DocumentFix is what to do with text no post holds. A version replaces the
// one before, so the parts are artifacts of their own.
var DocumentFix = fmt.Sprintf("split it into parts of at most %d characters and post each as its own artifact, "+
	"with the part in the title (a new version would replace the part before); or post it as a PDF or one HTML page", MaxDocumentChars)

// lengthFix is what to do with text over limit.
func lengthFix(b Block, limit int) string {
	switch {
	case b == BlockCode || b == BlockDiff:
		return "shorten it, or attach the full file"
	case b == BlockDiagram:
		return "shorten it, or split it into smaller diagrams"
	case limit == MaxTextChars:
		return fmt.Sprintf("shorten it, or post the full text on its own: a Markdown file, or the note template, holds %d characters", MaxDocumentChars)
	case limit == MaxDocumentChars:
		return DocumentFix
	}
	return "shorten it"
}

// obj checks that v is an object with no keys outside allowed.
func (c *checker) obj(where string, v any, noun, shape string, allowed ...string) (map[string]any, bool) {
	m, ok := v.(map[string]any)
	if !ok {
		c.need(where, noun, shape)
		return nil, false
	}
	good := true
	for _, k := range sortedKeys(m) {
		if !slices.Contains(allowed, k) {
			c.add(fmt.Sprintf("%s has unknown field %q", where, k), "use only: "+strings.Join(allowed, ", "))
			good = false
		}
	}
	return m, good
}

// arr checks that v is a non-empty array of at most max items.
func (c *checker) arr(where string, v any, noun, shape string, limit int) ([]any, bool) {
	a, ok := v.([]any)
	if !ok {
		c.need(where, noun, shape)
		return nil, false
	}
	if len(a) == 0 {
		c.add(where+" is empty", "add at least one item, or leave the slot out")
		return nil, false
	}
	if len(a) > limit {
		c.add(fmt.Sprintf("%s has %d items; the limit is %d", where, len(a), limit),
			fmt.Sprintf("keep the %d most important", limit))
		return nil, false
	}
	return a, true
}

// field returns a required field of m, recording a problem when it is missing.
func (c *checker) field(m map[string]any, where, key, shape string) (any, bool) {
	v, ok := m[key]
	if !ok || v == nil {
		c.add(fmt.Sprintf("%s needs field %q", where, key), "pass "+shape)
		return nil, false
	}
	return v, true
}

// optStr copies an optional short string field of m into out.
func (c *checker) optStr(m, out map[string]any, where, key string) {
	v, ok := m[key]
	if !ok || v == nil {
		return
	}
	if s, ok := c.str(fmt.Sprintf("%s field %q", where, key), v, MaxShortChars, false); ok {
		out[key] = s
	}
}

// texts checks that the named fields of m are strings where they are given.
func (c *checker) texts(where string, m map[string]any, keys ...string) bool {
	good := true
	for _, k := range keys {
		if _, ok := m[k].(string); !ok && m[k] != nil {
			c.add(fmt.Sprintf("%s field %q must be a string", where, k), `pass a JSON string, e.g. "..."`)
			good = false
		}
	}
	return good
}

// numOrStr accepts a JSON number or a short non-empty string such as "1.2 s".
func (c *checker) numOrStr(where string, v any) (any, bool) {
	switch x := v.(type) {
	case json.Number:
		return x, true
	case string:
		if strings.TrimSpace(x) != "" && utf8.RuneCountInString(x) <= MaxShortChars {
			return x, true
		}
	}
	c.add(where+" must be a number or a short string", `pass e.g. 120 or "1.2 s"`)
	return nil, false
}

func item(where string, i int) string { return fmt.Sprintf("%s item %d", where, i+1) }
