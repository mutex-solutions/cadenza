// A fresh download URL can point at the same file, but a new hash cannot.
package cli

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestPickupDoesNotRestoreAChangedFile(t *testing.T) {
	old := responseFile(shaA, "report.html", "")
	old.Path = "saved.html"
	got := pickedUp{id: "r_1", files: []spec.ResponseFile{old}, done: true}
	answer := spec.Response{ID: "r_1", Files: []spec.ResponseFile{responseFile(shaB, "report.html", "https://example.test/new")}}
	got.restore(&answer)
	if got.done || answer.Files[0].Path != "" || answer.Files[0].SHA256 != shaB {
		t.Error("restored a changed file")
	}
}
