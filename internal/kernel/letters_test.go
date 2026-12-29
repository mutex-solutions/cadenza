package kernel

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

const family = "👨\u200d👩\u200d👧\u200d👦"

func letterRows(t *testing.T) []struct {
	Why, Text string
	Letters   []string
} {
	t.Helper()
	raw, err := os.ReadFile("testdata/letters.json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		Why, Text string
		Letters   []string
	}
	if err := json.Unmarshal(raw, &rows); err != nil || len(rows) == 0 {
		t.Fatalf("%d rows: %v", len(rows), err)
	}
	return rows
}

func TestCharactersAreCountedAsPeopleSeeThem(t *testing.T) {
	for _, r := range letterRows(t) {
		got := []string{}
		for s := r.Text; s != ""; {
			end := letterEnd(s)
			got, s = append(got, s[:end]), s[end:]
		}
		if !slices.Equal(got, r.Letters) || SeenLength(r.Text) != len(r.Letters) {
			t.Errorf("%s: %+q has %+q, want %+q", r.Why, r.Text, got, r.Letters)
		}
	}
}

func TestATextIsCutBetweenCharactersPeopleSee(t *testing.T) {
	for _, r := range letterRows(t) {
		whole := []string{""}
		for _, l := range r.Letters {
			whole = append(whole, whole[len(whole)-1]+l)
		}
		for limit := range len(r.Text) + 2 {
			if want := whole[min(limit, len(r.Letters))]; len(want) <= limit*titleBytes && ClipTitle(r.Text, limit) != want {
				t.Errorf("%s: a title of %d is %+q, want %+q", r.Why, limit, ClipTitle(r.Text, limit), want)
			}
			// A first character that is larger than all there is room for is the only one cut.
			chars, bytes := ClipChars(r.Text, limit), ClipBytes(r.Text, limit)
			if utf8.RuneCountInString(chars) > limit || !slices.Contains(whole, chars) && !strings.HasPrefix(r.Letters[0], chars) {
				t.Errorf("%s: %d characters are %+q", r.Why, limit, chars)
			}
			if len(bytes) > limit || !slices.Contains(whole, bytes) && !strings.HasPrefix(r.Letters[0], bytes) {
				t.Errorf("%s: %d bytes are %+q", r.Why, limit, bytes)
			}
		}
	}
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func TestATitleIsAsLongAsPeopleSeeIt(t *testing.T) {
	for v, want := range map[string]string{
		strings.Repeat(family, 29):     "",
		strings.Repeat("🇻🇳", 101):      "",
		strings.Repeat("👍🏽", 200):      "",
		strings.Repeat("a", 200):       "",
		strings.Repeat("🎹", 200):       "",
		strings.Repeat("a", 201):       "title is too long (201 characters; the limit is 200)",
		strings.Repeat("🇻🇳", 201):      "title is too long (201 characters; the limit is 200)",
		"a" + strings.Repeat("́", 1e4): "title is too long (20001 bytes; the limit is 3200)",
		"\xff":                         "title is not valid UTF-8 (fix: send title as UTF-8 text)",
		"a\x00":                        "title contains a NUL byte (fix: remove the NUL byte from title)",
	} {
		err := CheckTitle("title", v, 200)
		if got := errorText(err); got != want {
			t.Errorf("CheckTitle(%.20q) = %q, want %q", v, got, want)
		}
		if want != "" && utf8.ValidString(v) && !strings.Contains(v, "\x00") {
			if err := CheckTitle("title", ClipTitle(v, 200), 200); err != nil {
				t.Errorf("a clipped title is refused: %v", err)
			}
		}
	}
}
