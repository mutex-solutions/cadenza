package main

import (
	"slices"
	"testing"
)

func TestListedForSureLeavesOutWhatTheCutMayChange(t *testing.T) {
	list := func(ids ...string) []byte {
		body := `{"artifacts":[`
		for i, id := range ids {
			if i > 0 {
				body += ","
			}
			body += `{"id":"` + id + `","updated_at":` + map[byte]string{'n': "9", 'o': "5"}[id[0]] + `}`
		}
		return []byte(body + `]}`)
	}
	before, after := listedForSure(list("n2", "n1", "o1", "o2")), listedForSure(list("n1", "n2", "o4", "o3"))
	if want := []string{"n1", "n2"}; !slices.Equal(before, want) || !slices.Equal(after, want) {
		t.Errorf("before %v, after %v, want %v", before, after, want)
	}
	if got := listedForSure([]byte(`{"artifacts":[]}`)); len(got) != 0 {
		t.Errorf("an empty list: %v", got)
	}
}
