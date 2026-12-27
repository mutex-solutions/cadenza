package sharing_test

import (
	"fmt"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// byAddress runs what for Bao's address and for one nobody has, and wants the
// owner to read the same after both.
func byAddress(t *testing.T, what func(t *testing.T, f *fixture, to string) string) {
	t.Helper()
	got := map[string]string{}
	for _, to := range []string{"bao@example.com", "nobody@example.com"} {
		f := setupOn(t, testkit.New(t))
		got[to] = what(t, f, to)
	}
	if got["bao@example.com"] != got["nobody@example.com"] {
		t.Errorf("the owner reads which address is whose:\n%q for Bao's\n%q for nobody's", got["bao@example.com"], got["nobody@example.com"])
	}
}

// takeBackAddress takes back the one invitation the artifact has.
func (f *fixture) takeBackAddress(t *testing.T) {
	t.Helper()
	c := library.Caller{Account: f.ana}
	x, err := f.Library.Resolve(ctx, c, f.artifact, librarydomain.RoleOwner)
	must(t, err)
	list, err := f.Sharing.Sharing(ctx, x)
	must(t, err)
	if len(list.People) != 1 || list.People[0].LinkID == "" {
		t.Fatalf("want one invited address: %+v", list.People)
	}
	_, err = f.Sharing.SetSharePerson(ctx, c, f.artifact, list.People[0].LinkID, sharing.PersonSet{Removed: true})
	must(t, err)
}

// ownWord has the owner write text on the artifact.
func (f *fixture) ownWord(t *testing.T, text string) {
	t.Helper()
	posts, err := f.Store.Library().ListPosts(ctx, f.ana, f.artifact)
	must(t, err)
	_, err = f.Library.AddReply(ctx, f.ana, library.ReplyInput{PostID: posts[0].ID, Kind: "note", Text: text})
	must(t, err)
	must(t, f.Sharing.ProcessMentions(ctx))
}

// Which people the owner allowed for mentions, and what their agent is told,
// stays the same when something sent to an address is taken back.
func TestTakingBackFromAnAddressKeepsWhoIsAllowed(t *testing.T) {
	for _, how := range []string{"invitation", "copy"} {
		t.Run(how, func(t *testing.T) {
			byAddress(t, func(t *testing.T, f *fixture, to string) string {
				f.askBao(t)
				f.answerBao(t, true)
				f.artifact = f.publish(t, "")
				if how == "copy" {
					must(t, f.Sharing.RemoveCopy(ctx, f.ana, f.send(t, to).ID))
				} else {
					f.gives(t, to, librarydomain.RoleView)
					f.takeBackAddress(t)
				}
				settings, err := f.Sharing.MentionSettings(ctx, f.ana)
				must(t, err)
				names := []string{}
				for _, p := range settings.Allowed {
					names = append(names, p.Handle)
				}
				f.artifact = f.publish(t, "")
				return fmt.Sprintf("allowed %v, agent told %v", names, f.Sharing.PostMentions(ctx, f.agent, f.mentionPost(t, "@bao")))
			})
		})
	}
}

// An open question about a @name stays, whichever address is invited beside it.
func TestInvitingAnAddressKeepsTheMentionQuestion(t *testing.T) {
	byAddress(t, func(t *testing.T, f *fixture, to string) string {
		f.askBao(t)
		f.gives(t, to, librarydomain.RoleView)
		page, err := f.Store.Library().LibraryPage(ctx, f.ana, library.PageQuery{Limit: 20})
		must(t, err)
		for _, row := range page {
			if row.ID == f.artifact {
				return fmt.Sprintf("review mentions %v, questions %d", row.ReviewMentions, len(f.mentionQuestions(t)))
			}
		}
		return "no row"
	})
}

// The owner's own @name does the same whether or not an address they took an
// invitation back from belongs to it.
func TestOwnMentionAfterTakingBackAnAddress(t *testing.T) {
	byAddress(t, func(t *testing.T, f *fixture, to string) string {
		f.gives(t, to, librarydomain.RoleView)
		f.takeBackAddress(t)
		f.ownWord(t, "Ask @bao")
		return fmt.Sprintf("listed %v, questions %d", f.listed(t), len(f.mentionQuestions(t)))
	})
}

// The owner reads "invited" for somebody who said no and for somebody who
// blocked them; their agent is told no more than that.
func TestAgentIsToldTheSameOfWhoBlockedTheOwner(t *testing.T) {
	told := map[bool]string{}
	for _, blocked := range []bool{false, true} {
		f := setupOn(t, testkit.New(t))
		f.askBao(t)
		f.answerBao(t, true)
		if blocked {
			must(t, f.Sharing.Block(ctx, f.bao, string(f.ana), true))
		} else {
			f.decides(t, f.bao, sharingdomain.ShareDecline)
		}
		f.artifact = f.publish(t, "")
		told[blocked] = fmt.Sprint(f.Sharing.PostMentions(ctx, f.agent, f.mentionPost(t, "@bao")))
	}
	if told[true] != told[false] {
		t.Errorf("the agent is told %s of who blocked, %s of who said no", told[true], told[false])
	}
}
