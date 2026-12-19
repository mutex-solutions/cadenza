package kernel

import (
	"strings"
	"testing"
)

func TestCheckText(t *testing.T) {
	for v, ok := range map[string]bool{
		"":                     true,
		"t_abc":                true,
		"MÜN":                  true,
		"\xff":                 false,
		"a\x00b":               false,
		strings.Repeat("a", 8): true,
		strings.Repeat("a", 9): false,
		strings.Repeat("ü", 4): true, // 8 bytes
	} {
		err := CheckText("machine", v, 8)
		if ok != (err == nil) || (err != nil && !Is(err, KindInvalid)) {
			t.Errorf("CheckText(%q) = %v, want ok %v", v, err, ok)
		}
	}
}

func TestJSONHasNUL(t *testing.T) {
	for raw, want := range map[string]bool{
		`{"a":"b"}`:         false,
		`{"a":"\u0000"}`:    true,
		`{"a":"x\\u0000"}`:  false, // an escaped backslash, then text
		`{"a":"x\\\u0000"}`: true,
		"{\"a\":\"\x00\"}":  true,
		`{"a":"\u00001"}`:   true,
		`{"a":"\u0001"}`:    false,
		`\`:                 false,
	} {
		if got := JSONHasNUL([]byte(raw)); got != want {
			t.Errorf("JSONHasNUL(%q) = %v, want %v", raw, got, want)
		}
	}
}
