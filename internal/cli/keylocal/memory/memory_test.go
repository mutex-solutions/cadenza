//go:build linux || darwin

package memory

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/cli/keylocal"
)

func room(t *testing.T, n int) keylocal.Secret {
	t.Helper()
	s, err := New(n)
	if err != nil {
		t.Fatalf("New(%d): %v", n, err)
	}
	t.Cleanup(s.Wipe)
	return s
}

func TestSecretHasTheSizeAskedFor(t *testing.T) {
	for _, n := range []int{1, 512, maxSize} {
		s := room(t, n)
		b := s.Bytes()
		if len(b) != n || cap(b) != n {
			t.Errorf("New(%d): %d bytes, room for %d", n, len(b), cap(b))
		}
		if !bytes.Equal(b, make([]byte, n)) {
			t.Errorf("New(%d) is not all zero", n)
		}
		s.Wipe() // some systems let a program lock two pages only
	}
	for _, n := range []int{-1, 0, maxSize + 1} {
		if s, err := New(n); !errors.Is(err, errSize) || s != nil {
			t.Errorf("New(%d): %v, %v, want a refusal", n, s, err)
		}
	}
}

func TestSecretsDoNotShareMemory(t *testing.T) {
	a, b := room(t, 8), room(t, 8)
	copy(a.Bytes(), "aaaaaaaa")
	copy(b.Bytes(), "bbbbbbbb")
	a.Wipe()
	if got := string(b.Bytes()); got != "bbbbbbbb" {
		t.Errorf("after the other was wiped: %q", got)
	}
}

func TestWipeOverwritesBeforeTheMemoryIsGivenUp(t *testing.T) {
	page := make([]byte, os.Getpagesize())
	given := 0
	s := hold(page, 8, func(p []byte) {
		given++
		if len(p) != len(page) || !bytes.Equal(p, make([]byte, len(page))) {
			t.Error("the memory was given up with something in it")
		}
	})
	copy(s.Bytes(), "a marker")
	page[len(page)-1] = 1 // the whole page is wiped, not only the value
	s.Wipe()
	s.Wipe()
	if given != 1 {
		t.Errorf("given up %d times, want once", given)
	}
	if b := s.Bytes(); b != nil {
		t.Errorf("a wiped secret still has %d bytes", len(b))
	}
}

func TestWipeAndBytesAtOnce(t *testing.T) {
	s := room(t, 32)
	start := make(chan struct{})
	var all sync.WaitGroup
	for range 8 {
		all.Go(func() { <-start; s.Wipe() })
		all.Go(func() { <-start; _ = s.Bytes() })
	}
	close(start)
	all.Wait()
	if s.Bytes() != nil {
		t.Error("not wiped")
	}
}

func TestSecretIsNotPrinted(t *testing.T) {
	s := room(t, 6)
	copy(s.Bytes(), "marker")
	sleepclock := struct{ Key keylocal.Secret }{s}
	var out strings.Builder
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%X", "%d", "%c"} {
		if got := fmt.Sprintf(verb, s); got != "[secret]" {
			t.Errorf("%s prints %s, want [secret]", verb, got)
		}
		fmt.Fprintf(&out, verb+"\n", sleepclock)
	}
	slog.New(slog.NewTextHandler(&out, nil)).Info("x", "key", s)
	slog.New(slog.NewJSONHandler(&out, nil)).Info("x", "key", s)
	j, err := json.Marshal(map[string]any{"key": s})
	if err != nil {
		t.Fatal(err)
	}
	out.Write(j)
	for _, shape := range []string{"marker", "109 97 114", "6d61726b6572", "6D61726B6572", "0x6d, 0x61", "m a r"} {
		if strings.Contains(out.String(), shape) {
			t.Errorf("the value is printed as %q:\n%s", shape, out.String())
		}
	}
}
