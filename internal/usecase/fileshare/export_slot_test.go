package fileshare

import (
	"context"
	"crypto/ed25519"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/cadenzafile"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func TestExportsWaitForAPlace(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newPacking("with other exports")
		take := func(owner kernel.OwnerID) (func(), error) { return p.take(t.Context(), owner, time.After(packingWait)) }
		must := func(owner kernel.OwnerID) func() {
			t.Helper()
			release, err := take(owner)
			if err != nil {
				t.Fatal(err)
			}
			return release
		}
		first := must("ana")
		must("ana")
		if _, err := take("ana"); !kernel.Is(err, kernel.KindUnavailable) {
			t.Errorf("a third export of one account: %v", err)
		}
		must("bao")
		must("chi")
		if _, err := take("dan"); !kernel.Is(err, kernel.KindUnavailable) {
			t.Errorf("a fifth export on the server: %v", err)
		}
		got := make(chan error)
		go func() {
			_, err := take("dan")
			got <- err
		}()
		synctest.Wait()
		first()
		if err := <-got; err != nil {
			t.Errorf("an export that waited for its place: %v", err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := p.take(ctx, "eve", nil); err == nil {
			t.Error("an export whose caller left still waits")
		}
	})
}

// An export that finds both places of its account taken reads no file and
// writes none until it has one.
func TestAnExportReadsNothingBeforeItHasAPlace(t *testing.T) {
	s := NewService(Deps{TempDir: t.TempDir()})
	for range maxPackingAccount {
		if _, err := s.packing.take(t.Context(), "ana", nil); err != nil {
			t.Fatal(err)
		}
	}
	read := 0
	src := func(context.Context, string) (io.ReadCloser, error) {
		read++
		return nil, errors.New("read without a place")
	}
	m := cadenzafile.Manifest{Artifact: cadenzafile.Artifact{ID: "t_1", Title: "Plan", Kind: "files",
		Files: []media.FileRef{{SHA256: strings.Repeat("a", 64), Size: 1, Type: media.TypeOctetStream, Name: "a.txt"}}}}
	ctx, cancel := context.WithCancel(t.Context())
	cancel() // the caller left while it waited
	_, err := s.pack(ctx, "ana", ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize)), m, library.Exported{}, src)
	left, _ := os.ReadDir(s.d.TempDir)
	if !errors.Is(err, context.Canceled) || read != 0 || len(left) != 0 {
		t.Errorf("an export without a place: %v, %d files read, %d temporary files left", err, read, len(left))
	}
}
