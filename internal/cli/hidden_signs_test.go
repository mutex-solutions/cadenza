package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

// Words of every language and emoji look the same on a terminal, in both kinds of output.
var ordinaryWords = map[string]string{
	"Arabic":         "مرحبا بالعالم",
	"Persian":        "می\u200cخواهم",
	"Hebrew":         "שלום עולם",
	"Sinhala":        "ශ\u0dca\u200dරී",
	"Vietnamese":     "Chia sẻ và quyền",
	"a family":       "👩\u200d👩\u200d👧 ok",
	"a red heart":    "❤\ufe0f done",
	"England's flag": "\U0001f3f4\U000e0067\U000e0062\U000e0065\U000e006e\U000e0067\U000e007f",
}

func listed(t *testing.T, title string) (person string, raw string) {
	t.Helper()
	f := newFakeAPI(t)
	f.answer("GET /api/v1/artifacts", map[string]any{"artifacts": []map[string]any{{"id": "t_1", "title": title}}})
	person, raw = f.runText("list").out.String(), f.run("", "list").out.String()
	var out struct{ Artifacts []struct{ Title string } }
	if err := json.Unmarshal([]byte(raw), &out); err != nil || len(out.Artifacts) != 1 || out.Artifacts[0].Title != title {
		t.Errorf("of %+q a program reads %+v %v", title, out, err)
	}
	return person, raw
}

// A person reads a title without the signs nobody sees and those that turn
// text around; JSON has them as escapes, so a program reads the same title.
func TestOutputHasNoSignsNobodySees(t *testing.T) {
	for name, sign := range map[string]string{
		"left-to-right mark": "\u200e", "right-to-left mark": "\u200f", "Arabic letter mark": "\u061c",
		"zero width space": "\u200b", "joiner": "\u200d", "non-joiner": "\u200c", "word joiner": "\u2060",
		"byte order mark": "\ufeff", "soft hyphen": "\u00ad", "Hangul filler": "\u3164", "tag": "\U000e0061", "variation selector": "\U000e0100",
	} {
		person, raw := listed(t, "safe"+sign+"text")
		if !strings.Contains(person, "safetext") {
			t.Errorf("%s: a person reads %+q", name, person)
		}
		if strings.Contains(raw, sign) {
			t.Errorf("%s: it is in the JSON as it is: %+q", name, raw)
		}
	}
}

func TestOutputKeepsOrdinaryWordsAndEmoji(t *testing.T) {
	for name, words := range ordinaryWords {
		person, raw := listed(t, words)
		if !strings.Contains(person, words) || !strings.Contains(raw, words) {
			t.Errorf("%s: %+q and %+q, want %+q in both", name, person, raw, words)
		}
	}
	if person, _ := listed(t, "שלום\u200f!"); !strings.Contains(person, "שלום!") {
		t.Errorf("Hebrew with a direction mark: %+q", person)
	}
}
