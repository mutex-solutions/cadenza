package mcphttp

import (
	"context"
	"encoding/json"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// counted is a backend whose writes count against the session's minute, as
// the same calls do on the HTTP API. Asking for access is counted where open
// does it (opener.Request).
type counted struct{ *backend }

func (b *backend) countWrite() error {
	if b.d.AllowWrite == nil {
		return nil
	}
	return b.d.AllowWrite(b.p.SessionID)
}

func (b *backend) countAccount(endpoint string) error {
	if b.d.AllowAccount == nil {
		return nil
	}
	return b.d.AllowAccount(b.p.Owner, endpoint)
}

// Count the acknowledgement, not the read: empty inboxes and waits stay free.
func (b *backend) acknowledge(ctx context.Context, in spec.AckInput) error {
	if err := b.countWrite(); err != nil {
		return err
	}
	return b.d.Library.Acknowledge(ctx, b.actor(), specmap.AckInputFromSpec(in))
}

// write runs do if the session may write once more this minute.
func (c counted) write(do func() (any, error)) (any, error) {
	if err := c.countWrite(); err != nil {
		return nil, err
	}
	return do()
}

func (c counted) Show(ctx context.Context, in mcptools.ShowArgs) (any, error) {
	return c.write(func() (any, error) { return c.backend.Show(ctx, in) })
}

func (c counted) Ask(ctx context.Context, in spec.AskInput) (any, error) {
	return c.write(func() (any, error) { return c.backend.Ask(ctx, in) })
}

func (c counted) Withdraw(ctx context.Context, ids []string) (any, error) {
	return c.write(func() (any, error) { return c.backend.Withdraw(ctx, ids) })
}

func (c counted) Reply(ctx context.Context, id, text string) (any, error) {
	return c.write(func() (any, error) { return c.backend.Reply(ctx, id, text) })
}

func (c counted) Done(ctx context.Context, threadID, summary string) (any, error) {
	return c.write(func() (any, error) { return c.backend.Done(ctx, threadID, summary) })
}

func (c counted) Archive(ctx context.Context, id string) (any, error) {
	return c.write(func() (any, error) { return c.backend.Archive(ctx, id) })
}

func (c counted) Share(ctx context.Context, in mcptools.ShareArgs) (any, error) {
	return c.write(func() (any, error) { return c.backend.Share(ctx, in) })
}

func (c counted) MakeTemplate(ctx context.Context, def json.RawMessage) (any, error) {
	return c.write(func() (any, error) { return c.backend.MakeTemplate(ctx, def) })
}

func (c counted) Upload(ctx context.Context, refs []media.FileRef) (any, error) {
	return c.write(func() (any, error) { return c.backend.Upload(ctx, refs) })
}

func (c counted) Comment(ctx context.Context, id string, in spec.SharedCommentInput) (any, error) {
	return c.write(func() (any, error) { return c.backend.Comment(ctx, id, in) })
}

func (c counted) SaveNote(ctx context.Context, id string, in spec.SharedNoteInput) (any, error) {
	return c.write(func() (any, error) { return c.backend.SaveNote(ctx, id, in) })
}

func (c counted) Draw(ctx context.Context, id string, in spec.DrawInput) (any, error) {
	return c.write(func() (any, error) { return c.backend.Draw(ctx, id, in) })
}
