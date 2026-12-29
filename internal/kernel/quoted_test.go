package kernel

import (
	"strings"
	"testing"
)

// Every sign some program takes for the start of a new line.
const breaks = "\n\r\v\f\x1c\x1d\x1e\u0084\u0085\u008d\u2028\u2029"

func TestEveryLineOfQuotedTextIsMarked(t *testing.T) {
	for _, r := range breaks + "\x1b\u009b\a" {
		if got := Quoted("a" + string(r) + "b"); got != "a\n> b" {
			t.Errorf("%U: %q", r, got)
		}
	}
	if got := Quoted(" a\tb\r\n\nc "); got != "a\tb\n> \n> c" {
		t.Errorf("%q", got)
	}
}

func TestOneLine(t *testing.T) {
	for _, r := range breaks {
		if got := OneLine(string(r)+"a"+string(r)+string(r)+"b"+string(r), 0); got != "a b" {
			t.Errorf("%U: %q", r, got)
		}
	}
	for in, want := range map[string]string{
		"Giá  vàng\t✓": "Giá  vàng\t✓", "a\x1b[2Kb": "a\ufffd[2Kb", "a\u202eb\u2066": "a\ufffdb\ufffd", "a\u200bb\U000e0041": "ab", "می\u200cخواهم": "می\u200cخواهم", "": "",
	} {
		if got := OneLine(in, 0); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	if got := OneLine(strings.Repeat("é", 9), 8); got != "ééééééé…" {
		t.Errorf("cut: %q", got)
	}
	if got := OneLine("12345678", 8); got != "12345678" {
		t.Errorf("not cut: %q", got)
	}
}
