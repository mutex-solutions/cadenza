package sharingdomain

import (
	"testing"
)

func TestHandleRules(t *testing.T) {
	for h, ok := range map[string]bool{"mai": true, "mai.tran": true, "m4i_t-n": true, "m": false, "Mai": false, ".mai": false,
		"mai tran": false, "mai@x": false, "maï": false, "abcdefghijklmnopqrstuvwxyz0123456": false} {
		if err := CheckHandle(h); (err == nil) != ok {
			t.Errorf("%q: %v, want ok=%v", h, err, ok)
		}
	}
}

func TestLooksLikeFlagsConfusableNames(t *testing.T) {
	contacts := []Profile{{Owner: "mai", Handle: "mai.tran", Name: "Mai Tran"}}
	for _, p := range []Profile{{Owner: "eve", Handle: "mai-tran"}, {Owner: "eve", Handle: "rnai.tran"}, {Owner: "eve", Handle: "x", Name: "Mai  Tran"},
		{Owner: "eve", Handle: "mal.tran"}} {
		if LooksLike(p, contacts) != "mai.tran" {
			t.Errorf("%+v should look like mai.tran", p)
		}
	}
	if got := LooksLike(Profile{Owner: "mai", Handle: "mai.tran"}, contacts); got != "" {
		t.Errorf("the contact itself is flagged: %q", got)
	}
	if got := LooksLike(Profile{Owner: "bao", Handle: "bao"}, contacts); got != "" {
		t.Errorf("an unlike name is flagged: %q", got)
	}
}

func TestLooksLikeReadsNamesAsTheyAreSeen(t *testing.T) {
	plain := Profile{Owner: "mai", Handle: "mai.tran", Name: "Mai Tran"}
	for _, name := range []string{"Mai Tran\u200b", "Mai\u2060 Tran", "\ufeffMai Tran", "Ma\u00adi Tran", "Mai \u200eTran"} {
		if got := LooksLike(Profile{Owner: "eve", Handle: "x1", Name: name}, []Profile{plain}); got != "mai.tran" {
			t.Errorf("%q beside a contact's Mai Tran: %q", name, got)
		}
		if got := LooksLike(Profile{Owner: "eve", Handle: "x1", Name: "Mai Tran"}, []Profile{{Owner: "mai", Handle: "m2", Name: name}}); got != "m2" {
			t.Errorf("a contact's %q beside Mai Tran: %q", name, got)
		}
	}
	if got := LooksLike(Profile{Owner: "eve", Handle: "x1", Name: "\u200b"}, []Profile{{Owner: "mai", Handle: "m2", Name: "\u2060"}}); got != "" {
		t.Errorf("two names with nothing to see are flagged: %q", got)
	}
	if Skeleton("mo\u200b") != "mo\u200b" {
		t.Error("the stored form changed")
	}
}

func TestLooksLikeReadsLettersDrawnAsLatinOnes(t *testing.T) {
	mai := []Profile{{Owner: "mai", Handle: "mai.tran", Name: "Mai Tran"}}
	for _, name := range []string{"\u039cai Tran", "\u041c\u0430\u0456 \u0422ran"} {
		if got := LooksLike(Profile{Owner: "eve", Handle: "x1", Name: name}, mai); got != "mai.tran" {
			t.Errorf("%q beside a contact's Mai Tran: %q", name, got)
		}
	}
	if got := LooksLike(Profile{Owner: "eve", Handle: "x1", Name: "Маша"}, mai); got != "" {
		t.Errorf("another name is flagged: %q", got)
	}
	if Skeleton("\u03bc") != "\u03bc" {
		t.Error("the stored form changed")
	}
}

// A sign a language may need between its letters, or a blank that is no
// plain space, is not seen either: the names still look the same.
func TestLooksLikeReadsNamesOfEveryScriptAsTheyAreSeen(t *testing.T) {
	for theirs, mine := range map[string]string{
		"สมชาย":    "สม\u200bชาย",
		"ສົມໄຊ":    "ສົມ\u200bໄຊ",
		"សុខា":     "សុ\u200bខា",
		"علی":      "عل\u200dی",
		"Mai Tran": "Mai\u00a0Tran",
		"Mai Tr":   "Mai\u3000Tr",
		"Mai T":    "Mai\u202fT\ufe0e",
	} {
		contact := Profile{Owner: "c", Handle: "real", Name: theirs}
		if got := LooksLike(Profile{Owner: "eve", Handle: "x1", Name: mine}, []Profile{contact}); got != "real" {
			t.Errorf("%q beside a contact's %q: %q", mine, theirs, got)
		}
		if got := LooksLike(contact, []Profile{{Owner: "eve", Handle: "x1", Name: mine}}); got != "x1" {
			t.Errorf("%q beside a contact's %q: %q", theirs, mine, got)
		}
	}
	if got := LooksLike(Profile{Owner: "eve", Handle: "x1", Name: "\u200d\u00a0"}, []Profile{{Owner: "c", Handle: "real", Name: "\u3000"}}); got != "" {
		t.Errorf("two names with nothing to see are flagged: %q", got)
	}
}
