//go:build unix

package cli

import (
	"os"
	"strings"
	"testing"
)

// What a program leaves running keeps its environment when the command is
// over: a server it started, a build tool that stays for the next build. It
// must still be able to start Node then. And the folder of the certificates
// is gone by then: where that folder was made in /tmp, anybody on the
// computer can make it again, and what they put there would run in each Node
// the person's program starts.
func TestWhatStaysAfterAKeyCanStillStartNode(t *testing.T) {
	left := certFolder(t)
	handlerAt(t, aHelper())
	h := newKeyHome(t, stateServer("waiting", "no"))
	if code := h.key(t, useSh(`printf %s "$NODE_OPTIONS"`)...); code != 0 || left() != 0 {
		t.Fatalf("exit %d, %d folders left: %s", code, left(), &h.errOut)
	}
	for option := range strings.FieldsSeq(h.out.String()) {
		file, ok := strings.CutPrefix(option, "--require=")
		if !ok {
			continue
		}
		if _, err := os.Stat(file); err != nil {
			t.Errorf("Node is told to run %s first, and it is gone when the command is over", file)
		}
	}
}
