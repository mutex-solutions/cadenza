package mention_test

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel/mention"
)

type row struct {
	Why, Text string
	Names     []string
}

// The apps' tests can read the same file when they need the rule.
func rows(t testing.TB) []row {
	t.Helper()
	raw, err := os.ReadFile("testdata/names.json")
	if err != nil {
		t.Fatal(err)
	}
	var out []row
	if err := json.Unmarshal(raw, &out); err != nil || len(out) == 0 {
		t.Fatalf("%d rows: %v", len(out), err)
	}
	return out
}

func handles(text string) []string {
	out := []string{}
	for _, m := range mention.Find(text) {
		out = append(out, m.Handle)
	}
	return out
}

func TestWhatCountsAsAName(t *testing.T) {
	for _, r := range rows(t) {
		if got := handles(r.Text); !slices.Equal(got, r.Names) {
			t.Errorf("%s: %q has %q, want %q", r.Why, r.Text, got, r.Names)
		}
		checkFound(t, r.Text)
	}
}

func TestEmailStartsInRunningText(t *testing.T) {
	for text, want := range map[string][]string{
		"a|b|c\n-|-\n1 |x`@mail.de and @mai `":     {},
		"a|b|c\n-|-\n1 |x`@mail.de` and @mai `":    {"mai"},
		"a|b\n-|-\n2|3\n1 |x`@mail.de` and @mai `": {},
		"a\n2. [x]x`@mail.de and @mai `":           {},
		"- [foo @bao\n- x`@mail.de and @mai `":     {"bao", "mai"},
		"- [x]x`@mail.de and @mai `":               {"mai"},
		"- [x]x`@mail.de` and @mai `":              {},
		"[x]x`@mail.de and @mai `":                 {},
		"[x]x`@mail.de` and @mai `":                {"mai"},
		"a |x`@mail.de and @mai `":                 {},
		"a |x`@mail.de` and @mai `":                {"mai"},
		"[foo @bao x`@mail.de and @mai `":          {"bao"},
		"[foo @bao x`@mail.de` and @mai `":         {"bao", "mai"},
		"- first\n\n  [x]x`@mail.de and @mai `":    {},
		"- first\n\n  [x]x`@mail.de` and @mai `":   {"mai"},
		"> 1. [X]x`@mail.de and @mai `":            {"mai"},
		"> 1. [X]x`@mail.de` and @mai `":           {},
		"-\n  [ ]x`@mail.de and @mai `":            {"mai"},
		"-\n  [ ]x`@mail.de` and @mai `":           {},
		"- [x]x`@mail.de` @mai `":                  {},
		"- [x]@mai `note`":                         {},
		"- [x]x`@mail.de @mai":                     {"mai"},
		"a|b\n-|-\n1 |x`@mail.de` and @mai `":      {},
	} {
		if got := handles(text); !slices.Equal(got, want) {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
		if reason := wrong(text) + missed(text); reason != "" {
			t.Errorf("%q: %s", text, reason)
		}
	}
}

func TestEveryWordOfCodeIsNobody(t *testing.T) {
	for _, w := range []string{"media", "import", "keyframes", "supports", "param", "returns", "override", "deprecated", "dataclass", "ts-ignore", "2x"} {
		if got := handles("use @" + w + " here"); len(got) > 0 {
			t.Errorf("@%s names %q", w, got)
		}
	}
}

func TestBackticksInEmailsNameNobodyInCode(t *testing.T) {
	for why, text := range map[string]string{
		"an email of the most letters right before another": "a@b." + strings.Repeat("c", 63) + "x`@mail.de` @mai `",
		"a web address that seems to close a bracket":       "[ www.a.b/] x`@mail.de and @mai `",
	} {
		if got := handles(text); len(got) > 0 || wrong(text) != "" {
			t.Errorf("%s: %q names %q", why, text, got)
		}
	}
}

func TestWhereANameIs(t *testing.T) {
	text := "Chào\r\n\r\n> - _@mai_ và\r\n>   **@lan.**"
	got := mention.Find(text)
	if len(got) != 2 || text[got[0].Start:got[0].End] != "@mai" || text[got[1].Start:got[1].End] != "@lan" {
		t.Fatalf("found %+v", got)
	}
}

// Texts made to take long: each repeats something whose end is looked for.
func TestNoTextTakesLong(t *testing.T) {
	const size = 1 << 18
	for _, part := range []string{
		"@mai ", "@mai|", "[@mai", "[a](b \"", "![", "![a](b", "[a]: b \"\n", "<a b=\"", "<a b='x' ", "<!-- ", "<x@", "`a``b```",
		"> ", "- ", "1. ", "_@mai", "([{*_~", "[a][b", "]", "|-|\n@mai|", "\n- a\n", "\t", "<div>\n", "\\", "[a](b)![",
	} {
		text := "[z]: y\n\n@a " + strings.Repeat(part, size/len(part))
		start := time.Now()
		mention.Find(text)
		if took := time.Since(start); took > 10*time.Second {
			t.Errorf("%q took %v", part, took)
		}
	}
}

// checkFound: every name is written where it says, in order, and is a handle.
func checkFound(t *testing.T, text string) {
	t.Helper()
	end := 0
	for _, m := range mention.Find(text) {
		if m.Start < end || m.End > len(text) || text[m.Start:m.End] != "@"+m.Handle {
			t.Fatalf("%q: %+v is not written there", text, m)
		}
		if err := sharingdomain.CheckHandle(m.Handle); err != nil {
			t.Fatalf("%q: %v", text, err)
		}
		end = m.End
	}
}

func TestRememberEmphasisInsideCode(t *testing.T) {
	seen := map[string]bool{}
	mention.Remember("`_@bao_` `__@chi__.` `@baolan`", seen)
	for _, name := range []string{"bao", "bao_", "chi", "chi__", "baolan"} {
		if !seen[name] {
			t.Errorf("forgot %q: %v", name, seen)
		}
	}
	if seen["baol"] {
		t.Error("remembered only a prefix")
	}
}
