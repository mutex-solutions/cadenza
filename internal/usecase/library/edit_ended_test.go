package library_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A session whose key ran out unused has ended, as one that was revoked: it
// picks nothing up, so nothing is sent to it and it is not offered.
func TestNothingIsSentToASessionWhoseKeyRanOut(t *testing.T) {
	for name, editor := range map[string]bool{"the maker": false, "an editor": true} {
		f := setupTogether(t)
		f.allowEdit(t, f.ed)
		who := f.a
		if editor {
			who = f.ed
			_, err := f.post(f.ed, "two", 1)
			mustOK(t, err)
		}
		q, err := f.Library.Ask(ctx, who, library.AskInput{ThreadID: f.art, Text: "OK?", RetryID: "qq"})
		mustOK(t, err)
		v, err := f.Library.ThreadView(ctx, f.owner, f.art)
		mustOK(t, err)
		f.Clock.Advance(accessdomain.SessionKeyIdleTTL + 1)
		_, err = f.Library.Answer(ctx, f.owner, q.QuestionID, library.AnswerInput{Text: "yes"})
		if !kernel.Is(err, kernel.KindConflict) {
			t.Errorf("%s: an answer: %v, want conflict", name, err)
		}
		_, err = f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: v.Posts[len(v.Posts)-1].ID, Kind: librarydomain.ReplyNote, Text: "look"})
		if !kernel.Is(err, kernel.KindConflict) {
			t.Errorf("%s: a comment: %v, want conflict", name, err)
		}
		_, err = f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: v.Posts[len(v.Posts)-1].ID, Kind: librarydomain.ReplyNote, Text: "look", SessionID: who.SessionID})
		if !kernel.Is(err, kernel.KindInvalid) {
			t.Errorf("%s, chosen by the owner: %v, want invalid", name, err)
		}
	}
}
