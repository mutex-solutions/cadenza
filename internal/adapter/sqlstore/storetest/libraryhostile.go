package storetest

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/eventlog"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/library"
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
