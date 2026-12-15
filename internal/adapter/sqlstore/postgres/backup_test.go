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

// A snapshot's tables must be exactly the schema's (review of #42, M3).
func TestSameTables(t *testing.T) {
	schema := []string{"events", "threads"}
	if err := sameTables([]string{"threads", "events"}, schema); err != nil {
		t.Fatal(err)
	}
	for name, snap := range map[string][]string{"missing": {"events"}, "extra": {"events", "threads", "pg_authid"},
		"twice": {"events", "events"}, "path": {"events", "../threads"}} {
		if err := sameTables(snap, schema); err == nil {
			t.Errorf("%s: accepted %v", name, snap)
		}
	}
}
