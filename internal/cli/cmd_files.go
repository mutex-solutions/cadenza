package cli

import (
	"context"
	"io"
	"os"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/pkg/smallpicture"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// cmdFiles saves the files of a reply again, where `cadenza wait` and
// `cadenza inbox` saved them.
func cmdFiles(ctx context.Context, a *App, args []string) error {
	f, err := parseCommandFlags("files", args)
	if err != nil {
		return err
	}
	if len(f.pos) != 1 || f.pos[0] == "" {
		return kernel.Invalid("files needs one reply id").WithFix("cadenza files r_…: the id of an answer, comment or note from `cadenza wait` or `cadenza inbox`")
	}
	c, err := a.agentClient(ctx, f)
	if err != nil {
		return err
	}
	out, err := c.replyFiles(ctx, f.pos[0])
	if err != nil {
		return err
	}
	return a.print(out)
}

func (c *client) replyFiles(ctx context.Context, id string) (spec.ReplyFiles, error) {
	var out spec.ReplyFiles
	err := c.call(ctx, "files", map[string]string{"id": id}, nil, nil, &out)
	if kernel.Is(err, kernel.KindNotFound) {
		// A server from before this call answers "not found" to it as well.
		if v, verr := c.version(ctx); verr == nil && !slices.Contains(v.Features, spec.FeatureReplyFiles) {
			return out, kernel.Invalid("this server (%s) is too old to give a reply's files again", serverRelease(v.Server)).
				WithFix("update the server, or ask your human to send the files again")
		}
	}
	if err != nil {
		return out, err
	}
	r := spec.Response{ID: out.ReplyID, Files: out.Files}
	return out, c.saveResponseFiles(ctx, &r)
}

func (b *localBackend) Files(ctx context.Context, id string) (any, error) {
	c, err := b.client(ctx)
	if err != nil {
		return nil, err
	}
	return c.replyFiles(ctx, id)
}

// Picture is a picture this command saved, small enough for a model.
func (b *localBackend) Picture(_ context.Context, f spec.ResponseFile) (data []byte, contentType string, err error) {
	if f.Path == "" {
		return nil, "", kernel.NotFound("the picture was not saved")
	}
	file, err := os.Open(b.a.abs(f.Path))
	if err != nil {
		return nil, "", err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, media.MaxBytes(media.TypeWebP)))
	if err != nil {
		return nil, "", err
	}
	return smallpicture.Make(raw)
}
