package titleslug_test

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/pkg/titleslug"
)

// The apps show the name before saving: their test reads the same file.
func TestATitleGivesTheNameTheAppsShow(t *testing.T) {
	raw, err := os.ReadFile("testdata/names.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct{ Why, Title, Name string }
	if err := json.Unmarshal(raw, &cases); err != nil || len(cases) == 0 {
		t.Fatalf("%d cases: %v", len(cases), err)
	}
	for _, c := range cases {
		if got := titleslug.Of(c.Title); got != c.Name {
			t.Errorf("%s: %+q is named %+q, want %+q", c.Why, c.Title, got, c.Name)
		}
	}
}
