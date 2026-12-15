package storetest

import (
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// testLibraryHostile sends the library what a hostile or careless client
// might, through the service as the HTTP API does. Text no engine can hold
// (invalid UTF-8, NUL, over-long ids) is refused as invalid, never a server
// error; odd but valid text (quotes, wildcards, search syntax) is searched
// for literally and finds nothing it should not.
func testLibraryHostile(t *testing.T, s Store) {
	fx := buildLibraryFixture(t, s)
	svc := library.NewService(library.Deps{Store: s.Library(), Publisher: eventlog.NewBus(0), Clock: kernel.NewFakeClock(t0)})
	long := strings.Repeat("m", kernel.MaxIDBytes+1)
	cursor := func(id string) string { return library.Cursor{UpdatedAt: 1, ID: id}.String() }
	for name, q := range map[string]spec.LibraryQuery{
		"machine not UTF-8": {Machine: "\xff"},
		"machine with NUL":  {Machine: "m\x00"},
		"machine too long":  {Machine: long},
		"session not UTF-8": {Session: "s\xfe"},
		"cursor not UTF-8":  {Cursor: cursor("t_\xff")},
		"cursor with NUL":   {Cursor: cursor("t_\x00")},
		"cursor too long":   {Cursor: cursor(long)},
		"search not UTF-8":  {Q: "check\xff"},
		"search too long":   {Q: strings.Repeat("a ", kernel.MaxParamBytes)},
	} {
		if _, err := svc.Library(ctx, owner, q); !kernel.Is(err, kernel.KindInvalid) {
			t.Errorf("%s: want invalid, got %v", name, err)
		}
	}
	for _, q := range []string{`"`, `a"b`, `o'brien`, `100%`, `_`, `*`, `)(`, `NEAR(a b)`, `a OR b`, `-x`, `:*`, `\`, `'':*`} {
		page, err := svc.Library(ctx, owner, spec.LibraryQuery{Q: q, Archived: true})
		if err != nil {
			t.Fatalf("search %q: %v", q, err)
		}
		f := library.Filter{Words: library.SearchWords(q), Archived: true}
		if want, _ := fx.expect(f); len(page.Items) != len(want) {
			t.Errorf("search %q: %d items, want %d", q, len(page.Items), len(want))
		}
	}
	for _, id := range []string{`m'1`, `m"1`, `%`, `_`} {
		page, err := svc.Library(ctx, owner, spec.LibraryQuery{Machine: id, Session: id})
		if err != nil || len(page.Items) != 0 {
			t.Errorf("machine %q: %d items, %v", id, len(page.Items), err)
		}
	}
}

// hostileWords are search words no client can send (the service keeps only
// letters and digits), given to the store directly: the store must still
// hold them as data, never as search syntax.
var hostileWords = []string{
	`"`, `""`, `'`, `''`, `a"b`, `o'brien`, `fix"*`, `fix' | 'login`, `NEAR(fix checkout)`, `NEAR`,
	`title:fix`, `block_names:x`, `{title}:fix`, `- title : fix`, `*`, `fix*`, `^fix`, `^`, `(`, `)`, `)(`, `(fix`,
	`fix AND login`, `fix OR login`, `NOT fix`, `!fix`, `fix & login`, `fix | login`, `fix <-> login`, `fix:*`, `:*`,
	`%`, `_`, `\`, `\'`, `fix\`, `?`, `$1`, `;`, `--`,
	strings.Repeat("checkout ", 20*1024/len("checkout ")),
}

// testLibraryHostileWords checks the store treats any word as text to
// search for: no error, and every row found holds the word's letters and
// digits (a word with none finds nothing), even with NUL or invalid UTF-8,
// which no engine can hold.
func testLibraryHostileWords(t *testing.T, s Store) {
	fx := buildLibraryFixture(t, s)
	check := func(w string) {
		f := library.Filter{Words: []string{w}, Archived: true}
		rows, err := s.Library().LibraryPage(ctx, owner, library.PageQuery{Filter: f, Limit: 100})
		_, cerr := s.Library().LibraryCounts(ctx, owner, f)
		if err != nil || cerr != nil {
			t.Errorf("word %.40q: %v, %v", w, err, cerr)
		}
		allowed, _ := fx.expect(library.Filter{Words: library.SearchWords(w), Archived: true})
		if len(library.SearchWords(w)) == 0 {
			allowed = nil
		}
		for _, r := range rows {
			if !slices.Contains(allowed, r.ID) {
				t.Errorf("word %.40q found %s (%s)", w, r.ID, r.Title)
			}
		}
	}
	// Syntax around a word is ignored, not a reason to find nothing.
	want, _ := fx.expect(library.Filter{Words: []string{"fix"}, Archived: true})
	for _, w := range []string{`^fix`, `"fix"`, `(fix)`, "fix\x00", "fix\xff"} {
		rows, err := s.Library().LibraryPage(ctx, owner, library.PageQuery{Filter: library.Filter{Words: []string{w}, Archived: true}, Limit: 100})
		if err != nil || len(rows) != len(want) || len(want) == 0 {
			t.Errorf("word %q: %d rows, want %d, %v", w, len(rows), len(want), err)
		}
	}
	for _, w := range append(hostileWords, "fix\x00", "\x00", "fix\xff", "\xc3") {
		check(w)
		check(strings.ToUpper(w))
	}
}
