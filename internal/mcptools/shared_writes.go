package mcptools

import (
	"context"
	"encoding/json"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func registerShared(s tools, desc func(string, string) string) {
	add(s, "draw", "Change a drawing; ids and version from open. Example: "+spec.DrawExampleShort, func(ctx context.Context, b Backend, in struct {
		Artifact string `json:"artifact"`
		spec.DrawInput
	}) (any, error) {
		raw, err := json.Marshal(in.DrawInput)
		if err != nil {
			return nil, err
		}
		var changes spec.DrawInput
		if err := json.Unmarshal(media.RedactJSON(raw), &changes); err != nil {
			return nil, err
		}
		return b.Draw(ctx, in.Artifact, changes)
	})
	add(s, "people", desc("artifact-people", ""), func(ctx context.Context, b Backend, in struct {
		Artifact string `json:"artifact"`
	}) (any, error) {
		return b.People(ctx, in.Artifact)
	})
	add(s, "trace", desc("trace", ""), func(ctx context.Context, b Backend, in struct {
		Artifact string `json:"artifact"`
		Before   *int64 `json:"before,omitempty"`
	}) (any, error) {
		var before int64
		if in.Before != nil {
			before = *in.Before
			if before <= 0 {
				return nil, kernel.Invalid("before needs a positive number").WithFix(`use "next" from the previous trace, or omit "before" for the newest lines`)
			}
		}
		out, err := b.Trace(ctx, in.Artifact, before)
		if t, ok := out.(spec.Trace); ok {
			out = ShownTraceOf(t)
		}
		return out, err
	})
	add(s, "comment", desc("shared-comment", ""), func(ctx context.Context, b Backend, in struct {
		Artifact string `json:"artifact"`
		Text     string `json:"text"`
	}) (any, error) {
		return b.Comment(ctx, in.Artifact, spec.SharedCommentInput{Text: media.Redact(in.Text)})
	})
	add(s, "note-save", desc("shared-note-save", ""), func(ctx context.Context, b Backend, in struct {
		Artifact    string `json:"artifact"`
		BaseVersion int    `json:"base_version"`
		Body        string `json:"body"`
	}) (any, error) {
		body := media.Redact(in.Body)
		return b.SaveNote(ctx, in.Artifact, spec.SharedNoteInput{BaseVersion: in.BaseVersion, Body: &body})
	})
}
