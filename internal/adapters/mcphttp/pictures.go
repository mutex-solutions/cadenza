package mcphttp

import (
	"context"
	"errors"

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
	select {
	case b.decoding <- struct{}{}:
		defer func() { <-b.decoding }()
	case <-ctx.Done():
		return nil, "", ctx.Err()
	}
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
