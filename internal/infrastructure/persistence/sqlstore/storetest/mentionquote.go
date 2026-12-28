package storetest

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// publicAccounts is a Public server where nobody is suspended.
type publicAccounts struct{ sharing.Accounts }

func (publicAccounts) Public() bool                  { return true }
func (publicAccounts) Suspended(kernel.OwnerID) bool { return false }

// testMentionQuote reads the questions of excerpts kept as earlier servers cut
// them: 120 bytes each side, inside a word, with the Markdown.
func testMentionQuote(t *testing.T, s Store) {
	withAccounts(t, s)
	w := newFileWorld(s)
	id, _ := w.artifact(t, w.stored(t, "a"))
	r := s.Sharing()
	must(t, r.SaveProfile(ctx, handled(owner, "ana")))
	must(t, r.SaveProfile(ctx, handled(guest, "eve")))
	must(t, r.SaveProfile(ctx, handled("o_third", "chi")))
	must(t, r.SetMentionLevel(ctx, owner, "edit", t0))

	left := "ch" + strings.Repeat(" ra", 33) + "\n\n## Prices\n\nAsk "
	left = strings.Repeat("x", 120-len(left)) + left
	right := " about **them**.\n\n- Tuesday: "
	right += strings.Repeat("test ", 40)[:117-len(right)] // up to 3 less than 120, when that is inside a character
	word := library.Mention{Owner: owner, ArtifactID: id, Place: "post", By: library.TraceActor{Kind: "agent", ID: "writer", ForPerson: owner},
		Handle: "eve", Excerpt: left + "@eve" + right, At: t0}
	must(t, r.StoreMention(ctx, sharing.Mention{Mention: word, Person: guest, State: "asked"}))
	own := word
	own.By, own.Handle, own.Excerpt = library.ByPerson(owner), "chi", "# Plan\n\nAsk **@chi**. "
	must(t, s.Library().QueueMention(ctx, own))
	jobs, err := r.PendingMentions(ctx, sharing.MentionTurn{})
	must(t, err)
	if len(jobs) != 1 {
		t.Fatalf("jobs: %+v", jobs)
	}
	_, err = r.ClaimMention(ctx, jobs[0].Seq)
	must(t, err)
	must(t, r.KeepOwnerPrompt(ctx, jobs[0].Seq, own.Excerpt))

	service := sharing.NewService(sharing.Deps{Store: s.Sharing(), Artifacts: w.lib, Accounts: publicAccounts{}, Clock: w.clock})
	got, err := service.MentionQuestions(ctx, library.Caller{Account: owner}, id)
	must(t, err)
	want := map[string]string{
		"chi": "Plan Ask @chi.",
		"eve": "…" + strings.TrimSpace(strings.Repeat("ra ", 33)) + " Prices Ask @eve about them. Tuesday:" + strings.Repeat(" test", 17) + "…",
	}
	if len(got) != len(want) {
		t.Fatalf("questions: %+v", got)
	}
	for _, q := range got {
		if q.Excerpt != want[q.Person.Handle] {
			t.Errorf("@%s\ngot  %q\nwant %q", q.Person.Handle, q.Excerpt, want[q.Person.Handle])
		}
		if (q.Level == "edit") != q.Remember || q.Remember != (q.Person.Handle == "eve") {
			t.Errorf("@%s: remember %v at level %q", q.Person.Handle, q.Remember, q.Level)
		}
	}
}
