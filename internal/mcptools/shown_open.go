package mcptools

import "github.com/mutex-solutions/cadenza/internal/spec"

// ShownOpen is the current version returned by open. Only a local caller
// downloads files and gets the paths where they were saved.
type ShownOpen struct {
	Drawing  string             `json:"drawing,omitempty"`
	Status   string             `json:"status"`
	Artifact spec.ArtifactEntry `json:"artifact"`
	Version  int                `json:"version"`
	Post     *spec.PostView     `json:"post,omitempty"`
	// QuestionPost is a post after that version that is only a question.
	QuestionPost *spec.PostView `json:"question_post,omitempty"`
	Files        []string       `json:"files,omitempty"`
	// CanEdit: post adds a version. Decisions are what
	// your human already answered here: history, not a task.
	CanEdit *bool `json:"can_edit,omitempty"`
	// CanSaveNote is set on a shared note: whether note-save takes its text.
	CanSaveNote *bool           `json:"can_save_note,omitempty"`
	Decisions   []spec.Decision `json:"decisions,omitempty"`
	// DecisionsBefore gives the earlier ones: open with a cursor.
	DecisionsBefore string `json:"decisions_before,omitempty"`
	Next            string `json:"next,omitempty"`
}

// Shown selects the latest version and the last question after it. The CLI
// already drops older posts as it reads them; the remote tool keeps them all.
func (o Opened) Shown() ShownOpen {
	c := o.Content
	out := ShownOpen{Status: o.Status, Drawing: o.Drawing, Artifact: c.Artifact, Version: c.Version,
		CanEdit: &c.CanEdit, CanSaveNote: c.CanSaveNote, Decisions: c.Decisions, DecisionsBefore: c.DecisionsBefore, Next: o.Next}
	for i := len(c.Posts) - 1; i >= 0; i-- {
		p := &c.Posts[i]
		if !p.QuestionOnly {
			out.Post = p
			break
		}
		if out.QuestionPost == nil {
			out.QuestionPost = p
		}
	}
	// When there is no version yet, the question itself is the post.
	if out.Post == nil {
		out.Post, out.QuestionPost = out.QuestionPost, nil
	}
	return out
}
