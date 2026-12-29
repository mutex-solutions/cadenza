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

func TestCheckCharsCountsCharacters(t *testing.T) {
	for v, ok := range map[string]bool{
		"":                     true,
		strings.Repeat("ế", 8): true, // 24 bytes
		strings.Repeat("🎹", 8): true,
		strings.Repeat("ế", 9): false,
		"\xff":                 false,
		"a\x00b":               false,
	} {
		err := CheckChars("title", v, 8)
		if ok != (err == nil) || (err != nil && !Is(err, KindInvalid)) {
			t.Errorf("CheckChars(%q) = %v, want ok %v", v, err, ok)
		}
	}
}

func TestClipCharsCutsBetweenCharacters(t *testing.T) {
	for _, c := range []struct {
		v     string
		limit int
		want  string
	}{{"ab", 5, "ab"}, {"ab", 2, "ab"}, {"héllo", 2, "hé"}, {"🎹🎹", 1, "🎹"}, {"a", 0, ""}} {
		if got := ClipChars(c.v, c.limit); got != c.want {
			t.Errorf("ClipChars(%q, %d) = %q, want %q", c.v, c.limit, got, c.want)
		}
	}
}

func TestNamesAreOneLineOfPlainText(t *testing.T) {
	for name, clean := range map[string]string{
		"":                       "",
		"Ana Lê":                 "Ana Lê",
		"محمد":                   "محمد",
		"Ana\r\n\r\nHello":       "Ana Hello",
		"Ana\tLe\x7f":            "Ana Le",
		"Ana\u2028Le":            "Ana Le",
		"\u202eAna\u2066 \u200f": "Ana",
	} {
		if HasName(name) != (clean != "") {
			t.Errorf("HasName(%q) disagrees with %q", name, clean)
		}
		if got := CleanName(name); got != clean {
			t.Errorf("CleanName(%q) = %q, want %q", name, got, clean)
		}
		if err := CheckName("name", name); (err == nil) != (name == clean) || err != nil && !Is(err, KindInvalid) {
			t.Errorf("CheckName(%q) = %v", name, err)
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

func TestShortNameKeepsEveryNameThatFits(t *testing.T) {
	// 200 letters, each with three accents of its own.
	long := strings.Repeat("\u03b1\u0313\u0300\u0345", 200)
	for in, want := range map[string]string{"": "", "Mai": "Mai", long: long,
		strings.Repeat("a ", 5000):      strings.Repeat("a ", maxNameBytes/2),
		"a" + strings.Repeat("ü", 5000): "a" + strings.Repeat("ü", maxNameBytes/2-1),
	} {
		if got := ShortName(in); got != want {
			t.Errorf("%d bytes became %d, want %d", len(in), len(got), len(want))
		}
	}
}
