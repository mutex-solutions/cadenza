package harness

import (
	"reflect"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestUnchangedSharedListDoesNotRereadEveryCopy(t *testing.T) {
	o := smallOptions(t)
	ctx := t.Context()
	s, err := open(ctx, o, o.Engines[0], "shared-list")
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	a, _ := byName("shared")
	read := func() spec.SharedList {
		t.Helper()
		var out spec.SharedList
		if _, err := s.w.c.Do(ctx, a.Call(s.w, 0), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	s.env.Counter.StartTrace()
	before := read()
	for _, st := range s.env.Counter.EndTrace() {
		if strings.Contains(st.SQL, "JOIN copy_heads h") && (strings.Contains(st.SQL, "c.content") || strings.Contains(st.SQL, "c.origin")) {
			t.Error("the first read loads entire copies instead of list fields")
		}
	}
	s.env.Counter.StartTrace()
	after := read()
	if len(before.Items) != o.Shape.Received || !reflect.DeepEqual(before, after) {
		t.Fatal("second read changed the shared list")
	}
	for _, st := range s.env.Counter.EndTrace() {
		if strings.Contains(st.SQL, "JOIN copy_heads h") {
			t.Error("reread all copy heads for an unchanged list")
		}
	}
}
