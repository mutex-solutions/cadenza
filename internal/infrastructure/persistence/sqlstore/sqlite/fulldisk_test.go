package sqlite

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

type codeErr int

func (e codeErr) Error() string { return fmt.Sprintf("disk I/O error (%d)", int(e)) }
func (e codeErr) Code() int     { return int(e) }

// A database that didn't open for want of room says which disk is full. SQLite's
// I/O error alone (4874: its shared memory file couldn't grow) doesn't say so:
// the room that is left does.
func TestWhyNotOpenNamesTheFullDisk(t *testing.T) {
	dir := t.TempDir()
	for _, tt := range []struct {
		err    error
		little bool
		full   bool
	}{
		{codeErr(13), false, true},
		{codeErr(4874), true, true},
		{codeErr(4874), false, false},
		{errors.New("permission denied"), true, false},
	} {
		looks := func(at string, room uint64) bool {
			if at != dir || room != leastRoom {
				t.Errorf("looked for %d bytes in %s", room, at)
			}
			return tt.little
		}
		cause := fmt.Errorf("open sqlite: %w", tt.err)
		err := whyNotOpen(filepath.Join(dir, "cadenza.db"), cause, looks)
		if !errors.Is(err, tt.err) {
			t.Errorf("%v, little room %v: the cause is gone: %v", tt.err, tt.little, err)
		}
		full := kernel.Is(err, kernel.KindUnavailable) && strings.HasPrefix(err.Error(), "the disk that holds "+dir+" is full")
		if full != tt.full || !full && err != cause { //nolint:errorlint // the very same error
			t.Errorf("%v, little room %v: got %v", tt.err, tt.little, err)
		}
	}
}

// What another reason than a full disk stops keeps its words.
func TestOpenKeepsOtherErrors(t *testing.T) {
	_, err := Open(context.Background(), filepath.Join(t.TempDir(), "gone", "cadenza.db"))
	if err == nil || strings.Contains(err.Error(), "is full") {
		t.Fatalf("got %v", err)
	}
}
