package mcptools

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func registerSharedWrites(s *mcp.Server, b Backend, desc func(string, string) string) {
	add(s, "comment", desc("shared-comment", ""), func(ctx context.Context, in struct {
		Artifact string `json:"artifact"`
		Text     string `json:"text"`
	}) (any, error) {
		return b.Comment(ctx, in.Artifact, spec.SharedCommentInput{Text: media.Redact(in.Text)})
	})
	add(s, "note-save", desc("shared-note-save", ""), func(ctx context.Context, in struct {
		Artifact    string `json:"artifact"`
		BaseVersion int    `json:"base_version"`
		Body        string `json:"body"`
	}) (any, error) {
		body := media.Redact(in.Body)
		return b.SaveNote(ctx, in.Artifact, spec.SharedNoteInput{BaseVersion: in.BaseVersion, Body: &body})
	})
}
