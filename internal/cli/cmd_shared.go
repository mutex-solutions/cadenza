package cli

import (
	"context"
	"strconv"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func cmdComment(ctx context.Context, a *App, args []string) error {
	f, err := parseCommandFlags("comment", args)
	if err != nil {
		return err
	}
	if len(f.pos) != 2 {
		return kernel.Invalid("comment needs an artifact and text").WithFix(`cadenza comment ID "text"`)
	}
	c, err := a.agentClient(ctx, f)
	if err != nil {
		return err
	}
	out, err := c.comment(ctx, f.pos[0], spec.SharedCommentInput{Text: media.Redact(f.pos[1])})
	if err != nil {
		return err
	}
	return a.print(out)
}

func cmdNoteSave(ctx context.Context, a *App, args []string) error {
	f, err := parseCommandFlags("note-save", args)
	if err != nil {
		return err
	}
	if len(f.pos) != 3 {
		return kernel.Invalid("note-save needs an artifact, version and text").WithFix(`cadenza note-save ID VERSION "text"`)
	}
	v, err := strconv.Atoi(f.pos[1])
	if err != nil || v < 1 {
		return kernel.Invalid("version must be a positive number").WithFix("use the version from cadenza open ID")
	}
	c, err := a.agentClient(ctx, f)
	if err != nil {
		return err
	}
	body := media.Redact(f.pos[2])
	out, err := c.saveNote(ctx, f.pos[0], spec.SharedNoteInput{BaseVersion: v, Body: &body})
	if err != nil {
		return err
	}
	return a.print(out)
}

func (c *client) comment(ctx context.Context, id string, in spec.SharedCommentInput) (spec.SharedCommentOutput, error) {
	var out spec.SharedCommentOutput
	err := c.call(ctx, "shared-comment", map[string]string{"id": id}, nil, in, &out)
	return out, err
}

func (c *client) saveNote(ctx context.Context, id string, in spec.SharedNoteInput) (spec.NoteSaved, error) {
	var out spec.NoteSaved
	err := c.call(ctx, "shared-note-save", map[string]string{"id": id}, nil, in, &out)
	return out, err
}

func (b *localBackend) Comment(ctx context.Context, id string, in spec.SharedCommentInput) (any, error) {
	c, err := b.client(ctx)
	if err != nil {
		return nil, err
	}
	return c.comment(ctx, id, in)
}

func (b *localBackend) SaveNote(ctx context.Context, id string, in spec.SharedNoteInput) (any, error) {
	c, err := b.client(ctx)
	if err != nil {
		return nil, err
	}
	return c.saveNote(ctx, id, in)
}
