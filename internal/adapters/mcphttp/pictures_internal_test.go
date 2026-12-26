package mcphttp

import (
	"context"
	"io"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// noPictures is for waits whose answers have no pictures to make.
func noPictures(context.Context, any) {}

// slowBlobs counts the reads that began and holds each until release.
type slowBlobs struct {
	*testkit.Blobs
	reads   *atomic.Int32
	release chan struct{}
}

func (b slowBlobs) ReadBlob(ctx context.Context, sha string) (io.ReadCloser, error) {
	b.reads.Add(1)
	<-b.release
	return b.Blobs.ReadBlob(ctx, sha)
}

// The server reads and decodes one picture at a time, whoever asks, and one
// that waits for its turn ends with its client.
func TestOnePictureIsDecodedAtATime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e := testkit.New(t)
		owner, _ := e.Owner(t)
		slow := slowBlobs{Blobs: e.Blobs, reads: &atomic.Int32{}, release: make(chan struct{})}
		d := Deps{Files: files.NewService(e.Store.Files(), slow, e.Clock)}
		ref := e.Upload("one.webp", media.TypeWebP, []byte("no picture"))
		if err := e.Files.Confirm(t.Context(), owner, []media.FileRef{ref}); err != nil {
			t.Fatal(err)
		}
		decoding := newDecoding()
		ended := make(chan error, 3)
		ask := func(client context.Context) {
			b := &backend{d: d, p: &accessdomain.Principal{Owner: owner}, client: client, decoding: decoding}
			_, _, err := b.Picture(context.WithoutCancel(client), spec.ResponseFile{FileRef: ref})
			ended <- err
		}
		leaving, leave := context.WithCancel(t.Context())
		go ask(t.Context())
		synctest.Wait()
		go ask(t.Context())
		go ask(leaving)
		synctest.Wait()
		if n := slow.reads.Load(); n != 1 {
			t.Errorf("%d pictures are read at once", n)
		}
		leave()
		synctest.Wait()
		if len(ended) != 1 {
			t.Errorf("%d calls ended when one client left", len(ended))
		}
		close(slow.release)
		synctest.Wait()
		if n := slow.reads.Load(); n != 2 || len(ended) != 3 {
			t.Errorf("%d reads, %d calls ended", n, len(ended))
		}
	})
}

// An account with many calls takes one place in the line, so another account's
// picture comes after one of its pictures, not after all.
func TestOneAccountsPicturesDontHoldUpAnothers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newDecoding()
		got := make(chan kernel.OwnerID, 6)
		next := make(chan struct{})
		ask := func(owner kernel.OwnerID) {
			done, err := d.turn(t.Context(), owner)
			if err != nil {
				t.Error(err)
				return
			}
			got <- owner
			<-next
			done()
		}
		for range 5 {
			go ask("many")
			synctest.Wait()
		}
		go ask("one")
		synctest.Wait()
		var order []kernel.OwnerID
		for range 6 {
			order = append(order, <-got)
			next <- struct{}{}
			synctest.Wait()
		}
		if order[1] != "one" {
			t.Errorf("the pictures were made for %v, want the other account second", order)
		}
		if len(d.accounts) != 0 {
			t.Errorf("%d accounts are kept after their calls", len(d.accounts))
		}
	})
}

// A call that ends while it waits, for its own account's turn or for the
// server's, leaves the line free.
func TestACallThatEndsLeavesItsPlaceInTheLine(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newDecoding()
		done, err := d.turn(t.Context(), "first")
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		ended := make(chan error, 2)
		for range 2 {
			go func() {
				_, err := d.turn(ctx, "second")
				ended <- err
			}()
		}
		synctest.Wait()
		cancel()
		for range 2 {
			if err := <-ended; err == nil {
				t.Error("a call that ended got a place")
			}
		}
		done()
		if done, err = d.turn(t.Context(), "second"); err != nil {
			t.Fatal(err)
		}
		done()
		if len(d.accounts) != 0 {
			t.Errorf("%d accounts are kept", len(d.accounts))
		}
	})
}
