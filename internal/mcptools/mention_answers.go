package mcptools

import (
	"github.com/mutex-solutions/cadenza/internal/kernel/mention"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// The CLI and both tool transports can explain a save, not confirm a name.
const inviteStep = "For names marked needs_owner, no invitation is confirmed. The owner can open the artifact and choose Invite in Share."

// PostAnswer preserves the agent’s per-name receipts, including successful invitations.
func PostAnswer(out spec.ShowOutput) spec.ShowOutput {
	for _, m := range out.Mentions {
		if m.State == "needs_owner" {
			out.Warnings = append(out.Warnings, inviteStep)
			break
		}
	}
	return out
}

// ReplyAnswer can report only what was written: the reply endpoint returns no matches.
func ReplyAnswer(text string) map[string]any {
	out := map[string]any{"ok": true}
	var names []spec.MentionResult
	for _, handle := range mention.Handles(text) {
		names = append(names, spec.MentionResult{Handle: handle, State: "needs_owner"})
	}
	if len(names) > 0 {
		out["mentions"], out["next"] = names, inviteStep
	}
	if len(names) > mention.MaxNames {
		out["warnings"] = []string{"not every name was looked up: " + mention.OnlyFirst}
	}
	return out
}

// CommentAnswer explains why a guest session always gets an empty list.
func CommentAnswer(out spec.SharedCommentOutput, text string) any {
	if len(mention.Find(text)) == 0 {
		return out
	}
	return struct {
		spec.SharedCommentOutput
		Next string `json:"next"`
	}{out, "A comment by a guest’s agent invites nobody. Only the owner can choose Invite in Share."}
}
