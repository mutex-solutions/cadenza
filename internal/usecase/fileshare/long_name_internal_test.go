package fileshare

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/cadenzafile"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit/memuse"
)

// A file somebody made by hand may name its sender and its artifact at any length.
func TestAFilesVeryLongNamesAreRefusedAtLittleCost(t *testing.T) {
	for what, m := range map[string]cadenzafile.Manifest{
		"sender": {Sender: cadenzafile.Sender{Name: strings.Repeat("a ", 1<<20)}},
		"title":  {Sender: cadenzafile.Sender{Name: "Alex"}, Artifact: cadenzafile.Artifact{Title: strings.Repeat("e\u0302\u0301", 1<<18)}},
	} {
		var err error
		if n := memuse.Of(func() { _, err = checkManifest(m) }); !kernel.Is(err, kernel.KindInvalid) || n > 1<<19 {
			t.Errorf("%s: %d KB, %v", what, n>>10, err)
		}
	}
}
