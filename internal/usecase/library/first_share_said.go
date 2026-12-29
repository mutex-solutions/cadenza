package library

import (
	"cmp"
	"context"
	"html"
	"regexp"
	"slices"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// What the look before the first share reads beside the versions: the title,
// the replies and the questions, as somebody who is let in gets them
// (memberView). What that view leaves out is not looked at.

// saidPart is one reply or question, and the rule its words break.
type saidPart struct {
	at    time.Time
	where string
	kind  func() string
}

// inSaid looks at the words of the replies and questions, the newest first.
func (l *secretLook) inSaid(ctx context.Context, replies []Reply, questions []Question) error {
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
	return firstSecretOf(append(words, d.Group, d.Reason, d.Recommend))
}

func firstSecretOf(words []string) string {
	for _, w := range words {
		if kind := media.FirstSecret(w); kind != "" {
			return kind
		}
	}
	return ""
}

var (
	htmlTag  = regexp.MustCompile(`<[^>]*>`)
	htmlAttr = regexp.MustCompile(`="([^"]*)"`)
)

// shownWords is what rendered Markdown shows: its text, and where its links
// go. Markdown that rendering left out is in neither.
func shownWords(rendered string) []string {
	out := []string{html.UnescapeString(htmlTag.ReplaceAllString(rendered, ""))}
	for _, tag := range htmlTag.FindAllString(rendered, -1) {
		for _, attr := range htmlAttr.FindAllStringSubmatch(tag, -1) {
			out = append(out, html.UnescapeString(attr[1]))
		}
	}
	return out
}
