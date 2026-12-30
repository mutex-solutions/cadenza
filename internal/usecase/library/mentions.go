package library

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/kernel/mention"
	"github.com/mutex-solutions/cadenza/internal/template"
)

// Mention is a word written by By, not a grant. Resolving it is separate
// from saving, so neither an error nor response time can identify accounts.
type Mention struct {
	Owner             kernel.OwnerID
	ArtifactID, Place string
	By                TraceActor
	Handle, Excerpt   string
	DraftSeq          int64 // zero for words written directly on this save
	At                time.Time
}

// MaxMentionsWaiting is the most names of one writer account that wait to be looked up.
// Those past it are not looked up at all.
const MaxMentionsWaiting = 5000

// MentionWriter stores the words in the same transaction as the text.
type MentionWriter interface {
	MentionPreviousPost(context.Context, *Post) (*Post, error)
	// MentionsWaiting is how many of the writer's names wait to be looked up.
	// In a save it serializes additions until commit, after account and artifact locks.
	MentionsWaiting(ctx context.Context, writer kernel.OwnerID) (int, error)
	QueueMention(context.Context, Mention) error
}

// noMentions as a post's draftSeq: the names in its text are not looked up.
const noMentions = -1

func postMentions(ctx context.Context, r MentionWriter, p *Post, by TraceActor) error {
	if p.RestoredFrom != 0 || p.Question || p.draftSeq < 0 {
		return nil
	}
	texts := mentionTexts(p)
	if !hasAt(texts) {
		return nil
	}
	var before []string
	if p.Seq > 1 {
		old, err := r.MentionPreviousPost(ctx, p)
		if err != nil {
			return err
		}
		if old != nil {
			before = mentionTexts(old)
		}
	}
	return queueWords(ctx, r, Mention{Owner: p.Owner, ArtifactID: p.ThreadID, Place: p.ID, By: by, At: p.CreatedAt, DraftSeq: p.draftSeq}, texts, before)
}

func hasAt(texts []string) bool {
	for _, text := range texts {
		if strings.Contains(text, "@") {
			return true
		}
	}
	return false
}

// Never match labels, rendered HTML, file names, code or a template's
// defaults outside the two kinds of slots that can mention somebody.
func mentionTexts(p *Post) []string {
	out := []string{p.Summary}
	for _, a := range p.Attachments {
		var view template.View
		if !strings.Contains(string(a.View), "@") || json.Unmarshal(a.View, &view) != nil {
			continue
		}
		for _, slot := range view.Slots {
			obj, _ := slot.Value.(map[string]any)
			switch slot.Block {
			case template.BlockText:
				if text, ok := obj["md"].(string); ok {
					out = append(out, text)
				}
			case template.BlockTable:
				rows, _ := obj["rows"].([]any)
				for _, row := range append([]any{obj["columns"]}, rows...) {
					cells, _ := row.([]any)
					for _, cell := range cells {
						if text, ok := cell.(string); ok {
							out = append(out, text)
						}
					}
				}
			}
		}
	}
	return out
}

func replyMentions(ctx context.Context, r MentionWriter, by TraceActor, rep, previous *Reply) error {
	var before []string
	if previous != nil {
		before = []string{previous.Text, previous.Note}
	}
	return queueWords(ctx, replyWords{r, rep}, Mention{Owner: rep.Owner, ArtifactID: rep.ThreadID, Place: rep.ID, By: by, At: rep.CreatedAt}, []string{rep.Text, rep.Note}, before)
}

// Report only the submitted words. Matching remains off the save path.
type replyWords struct {
	MentionWriter
	reply *Reply
}

func (r replyWords) QueueMention(ctx context.Context, m Mention) error {
	if m.By.Kind == librarydomain.ActorPerson && m.By.ID == string(m.Owner) {
		r.reply.mentions = append(r.reply.mentions, m.Handle)
	}
	return r.MentionWriter.QueueMention(ctx, m)
}

func agentMentions(ctx context.Context, r MentionWriter, rep *Reply, a Actor, in replyText) error {
	return queueWords(ctx, r, Mention{Owner: rep.Owner, ArtifactID: rep.ThreadID, Place: rep.ID, By: byAgent(a), At: in.at}, []string{in.text}, []string{rep.AgentReply})
}

// maxNames is how many new names one save looks up, the first ones in the
// text. Each is a row written while the save holds the account.
const maxNames = mention.MaxNames

func queueWords(ctx context.Context, r MentionWriter, m Mention, texts, before []string) error {
	if m.By.Kind == librarydomain.ActorAgent && m.By.ForPerson != m.Owner {
		return nil
	}
	seen := map[string]bool{}
	queued := 0
	// An edit that only changes formatting (including removing code fences)
	// must not make somebody else's words the editor's instruction to share.
	for _, text := range before {
		mention.Remember(text, seen)
	}
	room := -1 // counted once, for the first name
	for _, text := range texts {
		for _, word := range mention.Find(text) {
			if seen[word.Handle] {
				continue
			}
			if queued == maxNames {
				return nil
			}
			queued++
			seen[word.Handle] = true
			if room < 0 {
				writer := m.Owner
				if m.By.Kind == librarydomain.ActorPerson {
					writer = kernel.OwnerID(m.By.ID)
				}
				waiting, err := r.MentionsWaiting(ctx, writer)
				if err != nil {
					return err
				}
				room = max(MaxMentionsWaiting-waiting, 0)
			}
			if room == 0 {
				return nil // the text is saved all the same
			}
			room--
			m.Handle = word.Handle
			m.Excerpt = mention.Excerpt(text, word)
			if err := r.QueueMention(ctx, m); err != nil {
				return err
			}
		}
	}
	return nil
}

// namesLeft says which names of p no one looked up because one text has more
// new ones than maxNames; "" when there are none. queueWords counts the same.
func namesLeft(ctx context.Context, r MentionWriter, p *Post) (string, error) {
	texts, at := mentionTexts(p), 0
	for _, text := range texts {
		at += strings.Count(text, "@")
	}
	if p.version() == 0 || at <= maxNames {
		return "", nil
	}
	seen := map[string]bool{}
	if p.Seq > 1 {
		old, err := r.MentionPreviousPost(ctx, p)
		if err != nil {
			return "", err
		}
		if old != nil {
			for _, text := range mentionTexts(old) {
				mention.Remember(text, seen)
			}
		}
	}
	names := 0
	for _, text := range texts {
		for _, word := range mention.Find(text) {
			if seen[word.Handle] {
				continue
			}
			if names == maxNames {
				return "@" + word.Handle + " and the names after it were not looked up: " + mention.OnlyFirst, nil
			}
			names++
			seen[word.Handle] = true
		}
	}
	return "", nil
}
