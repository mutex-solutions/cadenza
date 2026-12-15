package postgres

import (
	"slices"
	"testing"
)

func TestSortByDeps(t *testing.T) {
	got := sortByDeps([]string{"a_child", "b", "c_parent"}, map[string][]string{"a_child": {"c_parent"}, "c_parent": {"b"}})
	if want := []string{"b", "c_parent", "a_child"}; !slices.Equal(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
	if got := sortByDeps([]string{"x", "y"}, map[string][]string{"x": {"y"}, "y": {"x"}}); len(got) != 2 {
		t.Fatalf("a cycle must still list each table once: %v", got)
	}
}
