package library

import (
	"cmp"
	"context"
	"html"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// What the look before the first share reads beside the versions: the title,
// an agent's closing words, the replies and the questions, as somebody who is
// let in gets them (memberView). What that view leaves out is not looked at.

// saidPart is one reply or question, and the rule its words break.
type saidPart struct {
	at    time.Time
	where string
	kind  func() string
}

// inSaid looks at the words an agent finished with, then at those of the
// replies and questions, the newest first. A copy is without any of them.
func (l *secretLook) inSaid(ctx context.Context, closing string, replies []Reply, questions []Question) error {
	if kind := media.FirstSecret(closing); kind != "" {
		l.said = SecretCheck{State: CheckFound, Kind: kind, Where: SecretInReply}
		return nil
	}
	all := make([]saidPart, 0, len(replies)+len(questions))
	for i := range replies {
		all = append(all, saidPart{replies[i].CreatedAt, whereSaid(&replies[i]), func() string { return secretInReply(&replies[i]) }})
	}
	for i := range questions {
		all = append(all, saidPart{questions[i].CreatedAt, SecretInQuestion, func() string { return secretInQuestion(&questions[i]) }})
	}
	slices.SortStableFunc(all, func(a, b saidPart) int { return b.at.Compare(a.at) })
	for _, s := range all {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if kind := s.kind(); kind != "" {
			l.said = SecretCheck{State: CheckFound, Kind: kind, Where: s.where}
			return nil
		}
	}
	return nil
}

// inReplyFiles looks into the files of the replies, the newest first, once the
// versions and all words are clean.
func (l *secretLook) inReplyFiles(ctx context.Context, replies []Reply) error {
	if l.result().State != CheckClean {
		return nil
	}
	l.at, l.question = SecretCheck{}, false
	for i := len(replies) - 1; i >= 0 && l.at.State == ""; i-- {
		if err := l.inFiles(ctx, replies[i].Files, whereSaid(&replies[i])); err != nil {
			return err
		}
		l.saw(replies[i].Files)
	}
	return nil
}

// whereSaid: an answer stands with its question.
func whereSaid(r *Reply) string {
	if r.Kind == librarydomain.ReplyAnswer {
		return SecretInQuestion
	}
	return SecretInReply
}

func secretInReply(r *Reply) string {
	words := []string{r.Text, r.Choice, r.Note, r.AgentReply}
	if r.Spot != nil {
		words = append(words, r.Spot.Quote)
	}
	for _, f := range r.Files {
		if media.SecretFileName(f.Name) {
			return secretFileKind
		}
		words = append(words, f.Name)
	}
	return cmp.Or(firstSecretOf(words), media.FirstSecretInJSON(r.Extra))
}

func secretInQuestion(q *Question) string {
	d := &q.Detail
	words := slices.Concat(shownWords(q.TextHTML), shownWords(d.AskHTML), shownWords(d.ProposalHTML), q.Choices)
	return firstSecretOf(append(words, d.Group, d.Reason, d.Recommend, d.Key))
}

func firstSecretOf(words []string) string {
	for _, w := range words {
		if kind := media.FirstSecret(w); kind != "" {
			return kind
		}
	}
	return ""
}

// secretShown is the rule the first of these pieces of rendered Markdown
// breaks as it is shown.
func secretShown(rendered ...string) string {
	for _, r := range rendered {
		if kind := firstSecretOf(shownWords(r)); kind != "" {
			return kind
		}
	}
	return ""
}

var htmlAttr = regexp.MustCompile(`="([^"]*)"`)

// shownWords is what rendered Markdown shows: its text, and where its links
// go. Markdown that rendering left out is in neither. A long history is read
// with it, so tags are found without an expression.
func shownWords(rendered string) []string {
	var text strings.Builder
	var links []string
	for {
		before, rest, _ := strings.Cut(rendered, "<")
		tag, after, closed := strings.Cut(rest, ">")
		if !closed {
			text.WriteString(rendered)
			break
		}
		text.WriteString(before)
		if strings.Contains(tag, `="`) {
			for _, attr := range htmlAttr.FindAllStringSubmatch(tag, -1) {
				links = append(links, html.UnescapeString(attr[1]))
			}
		}
		rendered = after
	}
	return append([]string{html.UnescapeString(text.String())}, links...)
}
