package markdown

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/mutex-solutions/cadenza/internal/kernel/mention"
)

// whole is a name in one piece, as the apps look for one in a drawn page.
var whole = regexp.MustCompile(`(?:^|[^A-Za-z0-9])@([a-z0-9][a-z0-9_.-]*)`)

// names are those in one piece in the running text of page.
func names(t *testing.T, page string) []string {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && slices.Contains([]atom.Atom{atom.A, atom.Code, atom.Pre}, n.DataAtom) {
			return
		}
		if n.Type == html.TextNode {
			for _, m := range whole.FindAllStringSubmatch(n.Data, -1) {
				out = append(out, m[1])
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return out
}

func checkNames(t *testing.T, text string) {
	t.Helper()
	var want []string
	for _, m := range mention.Find(text) {
		want = append(want, m.Handle)
	}
	r := New()
	for how, page := range map[string]string{"text": r.Render(text), "note": r.RenderNote(text, nil)} {
		got := names(t, page)
		for i, w := range want { // the page can hold a sentence's dot behind the name
			if i < len(got) && strings.HasPrefix(got[i], w) && strings.Trim(got[i][len(w):], "._-") == "" {
				got[i] = w
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: %q invites %q and shows %q:\n%s", how, text, want, got, page)
		}
	}
}

// The page holds a name in one piece, for the apps to light, exactly where
// that name invites.
func TestThePageShowsTheNamesThatInvite(t *testing.T) {
	raw, err := os.ReadFile("../../kernel/mention/testdata/names.json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct{ Text string }
	if err := json.Unmarshal(raw, &rows); err != nil || len(rows) == 0 {
		t.Fatalf("%d rows: %v", len(rows), err)
	}
	for _, r := range rows {
		checkNames(t, r.Text)
	}
	for _, text := range []string{
		"[@mai](javascript:x) and [@lan](/settings)", "![a photo of @mai](javascript:x)", "@mai \\@lan @thu, &commat;bao\n\\@hoa  \n@anh",
		"foo\\@mai and x&commat;lan", "\\&commat;mai &amp;commat;lan",
	} {
		checkNames(t, text)
	}
}

// The words of a page are the same with the comments in it, and in code and
// links there are none.
func TestAnAtThatNamesNobodyKeepsItsWords(t *testing.T) {
	for in, want := range map[string]string{
		"\\@tam and @mai":               "<p>@<!-- -->tam and @mai</p>\n",
		"&commat;bao":                   "<p>@<!-- -->bao</p>\n",
		"*word*@anh":                    "<p><em>word</em>@<!-- -->anh</p>\n",
		"`@media` icon@2x @ 5pm @Ana.":  "<p><code>@media</code> icon@2x @ 5pm @Ana.</p>\n",
		"[ask @mai](https://a.example)": "<p><a href=\"https://a.example\" rel=\"noopener noreferrer nofollow\" target=\"_blank\">ask @mai</a></p>\n",
	} {
		if got := New().Render(in); got != want {
			t.Errorf("%q:\n got %q\nwant %q", in, got, want)
		}
	}
}

// The apps read brackets behind brackets as a link, and those before a colon
// as the address of one. A page with a name keeps such brackets apart.
func TestBracketsThatAreNoLinkHideNoName(t *testing.T) {
	for in, want := range map[string]string{
		"@mai [@thu][ref]: x @lan":    "<p>@mai [@<!-- -->thu][<!-- -->ref]: x @lan</p>\n",
		"([@thu]\\[ref])":             "<p>([@thu][<!-- -->ref])</p>\n",
		"([@thu]\\(see below))":       "<p>([@thu](<!-- -->see below))</p>\n",
		"@mai [x][\ny]":               "<p>@mai [x][\ny]</p>\n",
		"[x][ref] and [y](see below)": "<p>[x][ref] and [y](see below)</p>\n",
		"@mai `[a][ref]`":             "<p>@mai <code>[a][ref]</code></p>\n",
	} {
		if got := New().Render(in); got != want {
			t.Errorf("%q:\n got %q\nwant %q", in, got, want)
		}
	}
}
