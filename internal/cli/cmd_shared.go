package cli

import (
	"context"
	"slices"
	"strconv"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/mcptools"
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

func (c *client) sharedWrite(ctx context.Context, name, id string, in, out any) error {
	v, err := c.version(ctx)
	if err != nil {
		return err
	}
	if !slices.Contains(v.Features, spec.FeatureMemberAgents) {
		return kernel.Invalid("this server (%s) is too old for agents to comment or save shared notes; nothing was sent", serverRelease(v.Server)).
			WithFix("ask the administrator to update the server")
	}
	err = c.call(ctx, name, map[string]string{"id": id}, nil, in, out)
	if kernel.Is(err, kernel.KindNotFound) && !slices.Contains(v.Features, spec.FeatureAgentNotes) {
		return olderForOwnNotes(id, v.Server)
	}
	return err
}

// olderForOwnNotes is "not found" from a server that knows only what other
// people shared: the artifact may be a note of the agent's own person.
func olderForOwnNotes(id, server string) error {
	err := kernel.NotFound("artifact %s not found among shared work; this server (%s) is too old for agents to comment on or save their human's own notes", id, serverRelease(server))
	if !hintID(id) {
		return err.WithFix("ask the administrator to update the server")
	}
	return err.WithFix("on your human's own note add a version with `cadenza post --artifact %s`, or ask the administrator to update the server", id)
}

func (c *client) comment(ctx context.Context, id string, in spec.SharedCommentInput) (any, error) {
	var out spec.SharedCommentOutput
	err := c.sharedWrite(ctx, "shared-comment", id, in, &out)
	return mcptools.CommentAnswer(out, in.Text), err
}

func (c *client) saveNote(ctx context.Context, id string, in spec.SharedNoteInput) (spec.NoteSaved, error) {
	var out spec.NoteSaved
	err := c.sharedWrite(ctx, "shared-note-save", id, in, &out)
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
