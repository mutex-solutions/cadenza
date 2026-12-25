package cli

import (
	"context"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestArchiveCommand(t *testing.T) {
	w := newWorld(t)
	w.login()
	w.writeFile("a.html", []byte("<p>hi</p>"))
	id, _ := w.mustRun("post", "--title", "Draft", "a.html")["thread"].(string)
	for _, args := range [][]string{{"archive"}, {"archive", ""}} {
		if _, code := w.run(args...); code != 1 {
			t.Fatalf("%q without an id: exit %d", args, code)
		}
	}
	if out := w.mustRun("archive", id); out["ok"] != true {
		t.Fatalf("archive: %v", out)
	}
	v, err := w.Library.ThreadView(context.Background(), w.owner, id)
	if err != nil || v.Thread.Status != spec.ThreadArchived {
		t.Fatalf("status %q %v", v.Thread.Status, err)
	}
	w.stderr.Reset()
	if _, code := w.run("archive", "t_missing"); code != 3 || !strings.Contains(w.stderr.String(), "not found") {
		t.Fatalf("a missing id: exit %d %s", code, w.stderr.String())
	}
}
