package mcphttp

import (
	"context"
	"io"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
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
		decoding := make(chan struct{}, 1)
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
