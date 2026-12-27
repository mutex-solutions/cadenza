package store

import (
	"reflect"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/keyuse"
)

// A store that embeds *repo costs the program a wrapper for each of its methods.
func TestTheKeyStoreHasOnlyItsPortsMethods(t *testing.T) {
	if has, needs := reflect.TypeFor[keyStore]().NumMethod(), reflect.TypeFor[keyuse.Store]().NumMethod(); has != needs {
		t.Errorf("the store for keys has %d methods and its port %d", has, needs)
	}
}
