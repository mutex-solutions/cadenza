package mcphttp

import (
	"context"
	"errors"
	"sync"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/pkg/smallpicture"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Files gets the files of a reply again, with new links.
func (b *backend) Files(ctx context.Context, replyID string) (any, error) {
	return specmap.Result(specmap.ReplyFilesToSpec)(b.d.Library.ReplyFiles(ctx, b.actor(), replyID))
}

// Picture is a file of an answer this call hands over, small enough for a
// model. One with too many pixels is given as its preview. The server decodes
// one picture at a time, so many calls at once don't take its memory. It ends
// with the client, too.
func (b *backend) Picture(ctx context.Context, f spec.ResponseFile) (data []byte, contentType string, err error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(b.client, cancel)() //nolint:contextcheck // see backend.client
	done, err := b.decoding.turn(ctx, b.p.Owner)
	if err != nil {
		return nil, "", err
	}
	defer done()
	data, contentType, err = b.small(ctx, f.SHA256)
	if errors.Is(err, smallpicture.ErrTooLarge) && f.PreviewSHA256 != "" {
		return b.small(ctx, f.PreviewSHA256)
	}
	return data, contentType, err
}

func (b *backend) small(ctx context.Context, sha256 string) ([]byte, string, error) {
	raw, err := b.d.Files.Read(ctx, b.p.Owner, sha256, media.MaxBytes(media.TypeWebP))
	if err != nil {
		return nil, "", err
	}
	data, contentType, err := smallpicture.Make(raw)
	if errors.Is(err, smallpicture.ErrNotPicture) {
		return nil, "", kernel.Invalid("the file is no picture")
	}
	return data, contentType, err
}

// decoding gives the server's one place for decoding a picture. Of an account
// only one picture at a time is decoded or waits for the place, so an account
// with many calls holds others up by one picture, not by all of its own.
type decoding struct {
	place chan struct{}

	mu       sync.Mutex
	accounts map[kernel.OwnerID]*accountTurn
}

// accountTurn is whose turn it is among the calls of one account.
type accountTurn struct {
	place chan struct{}
	calls int // those that hold it or wait for it; the last one removes it
}

func newDecoding() *decoding {
	return &decoding{place: make(chan struct{}, 1), accounts: map[kernel.OwnerID]*accountTurn{}}
}

// turn waits until owner may decode a picture, or until ctx ends. The caller
// calls done after it.
func (d *decoding) turn(ctx context.Context, owner kernel.OwnerID) (done func(), err error) {
	mine := d.join(owner)
	if err := take(ctx, mine.place); err != nil {
		d.leave(owner, mine)
		return nil, err
	}
	if err := take(ctx, d.place); err != nil {
		<-mine.place
		d.leave(owner, mine)
		return nil, err
	}
	return func() {
		<-d.place
		<-mine.place
		d.leave(owner, mine)
	}, nil
}

func (d *decoding) join(owner kernel.OwnerID) *accountTurn {
	d.mu.Lock()
	defer d.mu.Unlock()
	a := d.accounts[owner]
	if a == nil {
		a = &accountTurn{place: make(chan struct{}, 1)}
		d.accounts[owner] = a
	}
	a.calls++
	return a
}

func (d *decoding) leave(owner kernel.OwnerID, a *accountTurn) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if a.calls--; a.calls == 0 {
		delete(d.accounts, owner)
	}
}

func take(ctx context.Context, place chan struct{}) error {
	select {
	case place <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
