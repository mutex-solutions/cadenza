package library

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/testkit/pace"
)

// gallery is a gallery of n files whose hashes start at from.
func gallery(from, n int) string {
	items := make([]string, n)
	for i := range items {
		items[i] = fmt.Sprintf(`{"file":{"sha256":"%064x"}}`, from+i)
	}
	return "[" + strings.Join(items, ",") + "]"
}

// The files of a filled template are listed once each, those of its view first,
// and the time that takes grows with their number.
func TestABlocksFilesAreListedOnceInStep(t *testing.T) {
	block := func(n int) (data, view json.RawMessage) {
		return json.RawMessage(`{"pics":` + gallery(n/2, n) + `}`),
			json.RawMessage(`{"template":"x","slots":[{"name":"pics","block":"gallery","value":` + gallery(0, n) + `}]}`)
	}
	data, view := block(4)
	refs := blockRefs(data, view)
	for i, r := range refs {
		if r.SHA256 != fmt.Sprintf("%064x", i) {
			t.Errorf("file %d is %s", i, r.SHA256)
		}
	}
	if len(refs) != 6 {
		t.Errorf("%d files, want 6", len(refs))
	}

	data, view = block(30_000)
	start := time.Now()
	refs = blockRefs(data, view)
	if took, limit := time.Since(start), pace.Within(time.Second); took > limit || len(refs) != 45_000 {
		t.Errorf("%d files listed in %v, want 45000 in at most %v", len(refs), took.Round(time.Millisecond), limit)
	}
}
