//go:build linux || darwin

package control

import (
	"context"
	"os"
	"syscall"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/keyhelper/keytest"
)

// A connection waits and there is no file left for it: Serve goes on until it
// is told to end, or one bad moment would end every request.
func TestServeOutlivesAMomentWithoutRoom(t *testing.T) {
	l, path := socket(t)
	dial(t, path) // waits in the socket's queue
	ctx, cancel := context.WithTimeout(context.Background(), 3*acceptPause)
	defer cancel()

	var before syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &before); err != nil {
		t.Fatal(err)
	}
	free, err := os.Open(os.DevNull) // its number is the lowest free one
	if err != nil {
		t.Fatal(err)
	}
	none := before
	none.Cur = uint64(free.Fd())
	free.Close()
	if err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &none); err != nil {
		t.Fatal(err)
	}
	err = Serve(ctx, l, me(), &keytest.Handler{})
	if back := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &before); back != nil {
		t.Fatal(back)
	}
	if err != nil {
		t.Errorf("a moment without room ended the helper: %v", err)
	}
}
