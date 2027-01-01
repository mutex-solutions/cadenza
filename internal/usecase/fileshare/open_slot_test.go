package fileshare

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// uploadedOnly are files that are all uploaded; nothing else of it is asked.
type uploadedOnly struct{ Files }

func (uploadedOnly) ConfirmKept(context.Context, kernel.OwnerID, media.FileRef) error { return nil }

// unreadable is storage that can't be read.
type unreadable struct {
	Blobs
	err error
}

func (u unreadable) ReadBlob(context.Context, string) (io.ReadCloser, error) { return nil, u.err }

// Opening a file waits for a place like an export does, and reads and stores
// nothing before it has one. Exports have places of their own.
func TestOpeningAFileWaitsForAPlace(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		full := errors.New("read")
		s := NewService(Deps{TempDir: t.TempDir(), Files: uploadedOnly{}, Blobs: unreadable{err: full}})
		var release func()
		for range maxPackingAccount {
			var err error
			if release, err = s.opening.take(t.Context(), "ana", nil); err != nil {
				t.Fatal(err)
			}
			if _, err := s.packing.take(t.Context(), "ana", nil); err != nil {
				t.Fatal(err)
			}
		}
		in := OpenFileInput{File: media.FileRef{SHA256: strings.Repeat("a", 64), Size: 1, Type: media.TypeOctetStream, Name: "a.cadenza"}}
		_, err := s.Open(t.Context(), "ana", in)
		left, _ := os.ReadDir(s.d.TempDir)
		if !kernel.Is(err, kernel.KindUnavailable) || !strings.Contains(err.Error(), "opening other files") || len(left) != 0 {
			t.Errorf("a third file of one account: %v, %d temporary files left", err, len(left))
		}
		release()
		for range maxPackingAccount + 1 {
			if _, err := s.Open(t.Context(), "ana", in); !errors.Is(err, full) {
				t.Errorf("with a place again: %v", err) // each gives its place back
			}
		}
	})
}
