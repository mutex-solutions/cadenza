package specmap

import (
	"unicode/utf16"

	"github.com/mutex-solutions/cadenza/internal/kernel/mention"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// MentionSettingsToSpec maps the owner's mention settings.
func MentionSettingsToSpec(settings sharing.MentionSettings) spec.MentionSettings {
	out := spec.MentionSettings{Level: settings.Level}
	for _, p := range settings.Allowed {
		out.Allowed = append(out.Allowed, spec.MentionPermission{ID: p.ID, Handle: p.Handle, Name: p.Name})
	}
	return out
}

// MentionQuestionsToSpec keeps the account and the words together.
func MentionQuestionsToSpec(rows []sharing.MentionQuestion) spec.MentionQuestions {
	items := make([]spec.MentionQuestion, 0, len(rows))
	for _, q := range rows {
		items = append(items, spec.MentionQuestion{Person: PersonToSpec(q.Person), ByKind: q.By.Kind, ByID: q.By.ID, Place: q.Place, Excerpt: q.Excerpt, Remember: q.Remember, Level: q.Level})
	}
	return spec.MentionQuestions{Items: items}
}

// Keep the Markdown decision on the server. Translate byte offsets in one
// pass per field, including when the same name occurs many times.
func replyMentions(v library.ReplyView) []spec.ReplyMention {
	var out []spec.ReplyMention
	add := func(field, text string) {
		at, offset := 0, 0
		for _, m := range mention.Find(text) {
			for _, r := range text[at:m.Start] {
				offset += utf16.RuneLen(r)
			}
			end := offset + m.End - m.Start // handles are ASCII
			out = append(out, spec.ReplyMention{Field: field, Start: offset, End: end})
			at, offset = m.End, end
		}
	}
	add("text", v.Text)
	add("note", v.Note)
	add("agent_reply", v.AgentReply)
	return out
}
