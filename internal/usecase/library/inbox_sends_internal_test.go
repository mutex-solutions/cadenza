package library

import (
	"strings"
	"testing"
	"unicode"
)

// replies makes unread replies from a pattern: each letter is one reply of
// that send, a dot one sent alone. A capital is a send with the same id by
// somebody else.
func replies(pattern string) []Reply {
	out := make([]Reply, len(pattern))
	for i, c := range pattern {
		if c != '.' {
			out[i].SendID = "send-" + strings.ToLower(string(c))
			if unicode.IsUpper(c) {
				out[i].Author = "o_mai"
			}
		}
	}
	return out
}

func TestInboxNeverGivesPartOfASend(t *testing.T) {
	page := strings.Repeat(".", inboxPage)
	cases := []struct {
		name, all string
		released  int
		want      int
	}{
		{"all released and fits", "..aaa.bb", 8, 8},
		{"the bus released half a send", "..aaa.", 4, 2},
		{"a send across the page's end", page[:198] + "aaaa", 202, 198},
		{"a send that ends with the page", page[:196] + "aaaa..", 202, 200},
		{"two sends, the second across the end", page[:190] + "aaaa" + strings.Repeat("b", 20), 214, 194},
		{"sends woven into each other", page[:195] + "abab" + "bbb", 202, 195},
		{"a send larger than a page comes alone", strings.Repeat("a", maxSend) + "..", maxSend + 2, maxSend},
		{"and waits until all of it is released", strings.Repeat("a", maxSend), 250, 0},
		{"two people's sends with one id, half released", "aA", 1, 1},
		{"the second of them across the page's end", strings.Repeat("a", 150) + strings.Repeat("A", 150), 300, 150},
		{"both larger than a page", strings.Repeat("a", 301) + strings.Repeat("A", 301), 602, 301},
		{"nothing released", "aa", 0, 0},
		{"plain replies fill a page", page + "...", 203, inboxPage},
	}
	for _, c := range cases {
		if got := wholeSends(replies(c.all), c.released); got != c.want {
			t.Errorf("%s: gives %d replies, want %d", c.name, got, c.want)
		}
	}
}
