package store

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// The server program has a size budget (internal/bench/budget). Two things
// that took 4.6 MB of it must not come back: a copy of this package and of
// sqlc's Go for each engine, and a store that embeds *repo.

func TestTheEnginesShareOneCopyOfTheQueries(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		files, err := filepath.Glob(filepath.Join("..", engine, "*.go"))
		if err != nil || len(files) == 0 {
			t.Fatalf("%s: %d files, %v", engine, len(files), err)
		}
		if made, _ := filepath.Glob(filepath.Join("..", engine, "*", "*.go")); len(made) > 0 {
			t.Errorf("%s has Go of its own below it: %v; run `make gen`, which leaves sqlc's Go only in store/db", engine, made)
		}
		for _, path := range files {
			f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
			if err != nil {
				t.Fatal(err)
			}
			for _, i := range f.Imports {
				if strings.HasSuffix(strings.Trim(i.Path.Value, `"`), "/db") {
					t.Errorf("%s runs sqlc's queries itself; they belong in package store, once for both engines", path)
				}
			}
		}
	}
}

func TestAStoreHasOnlyItsPortsMethods(t *testing.T) {
	for _, c := range []struct{ store, port reflect.Type }{
		{reflect.TypeFor[accessStore](), reflect.TypeFor[access.Store]()},
		{reflect.TypeFor[accountStore](), reflect.TypeFor[account.Store]()},
		{reflect.TypeFor[libraryStore](), reflect.TypeFor[library.Store]()},
		{reflect.TypeFor[permissionStore](), reflect.TypeFor[permission.Store]()},
		{reflect.TypeFor[sharingStore](), reflect.TypeFor[sharing.Store]()},
	} {
		if has, needs := c.store.NumMethod(), c.port.NumMethod(); has != needs {
			t.Errorf("%s has %d methods and its port %d: embed the port's Repo, not *repo, whose methods all get a wrapper each",
				c.store, has, needs)
		}
	}
}
