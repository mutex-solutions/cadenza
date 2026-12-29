package sharing_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// Blocking the sender from a copy ends what else the two share, and Undo lifts
// only the block: the copy is back, no artifact opens again.
func TestABlockFromACopyEndsWhatWasShared(t *testing.T) {
	f := setup(t)
	f.gives(t, "@bao", librarydomain.RoleEdit)
	f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
	theirs := f.work(t, f.bao)
	must(t, f.Store.Sharing().SaveSharePerson(ctx, sharing.SharePerson{Owner: f.bao, ArtifactID: theirs, Person: f.ana, Role: librarydomain.RoleView,
		State: librarydomain.ShareIn, CameBy: sharing.CameByHandle, CreatedAt: f.Clock.Now(), AcceptedAt: f.Clock.Now()}))
	copied := f.sharedFor(t, f.bao)
	_, err := f.Sharing.Decide(ctx, f.bao, copied, sharingdomain.ShareBlock)
	must(t, err)
	closed := func(when string) {
		t.Helper()
		wants(t, when+", Ana's list", f.listed(t), []string{})
		wants(t, when+", Bao reads", f.reads(t, f.bao), "")
		if _, err := f.Library.Resolve(ctx, library.Caller{Account: f.ana}, theirs, librarydomain.RoleView); !kernel.Is(err, kernel.KindNotFound) {
			t.Errorf("%s, Ana still opens Bao's: %v", when, err)
		}
		if edit, err := f.Store.Sharing().OthersCanEdit(ctx, f.ana, f.artifact, f.Clock.Now()); err != nil || edit {
			t.Errorf("%s, somebody else can still edit: %v", when, err)
		}
	}
	closed("blocked")
	_, err = f.Sharing.Undo(ctx, f.bao, copied)
	must(t, err)
	closed("after Undo")
	if got := f.shared(t, f.bao); len(got) != 1 || got[0].ID != copied {
		t.Errorf("Undo brings the copy back: %+v", got)
	}
}

// The new handle of somebody who blocked the owner is nobody's in a mention
// too, for the owner's agent as for the owner.
func TestAnAgentsMentionOfWhoMovedAway(t *testing.T) {
	told := map[string]string{}
	for _, handle := range []string{"quiet.place", "somewhere.else"} {
		f := setupOn(t, testkit.New(t))
		f.previously(t, f.bao, false)
		must(t, f.Store.Sharing().AllowMentions(ctx, f.ana, f.bao))
		must(t, f.Sharing.Block(ctx, f.bao, string(f.ana), true))
		must(t, f.choose(f.bao, handle))
		post := f.mentionPost(t, "Ask @quiet.place")
		first := f.Sharing.PostMentions(ctx, f.agent, post)
		questions := len(f.mentionQuestions(t))
		told[handle] = fmt.Sprint(first, questions, f.Sharing.PostMentions(ctx, f.agent, post), f.listed(t), len(f.words(t, f.Sharing, f.artifact)))
	}
	if told["quiet.place"] != told["somewhere.else"] {
		t.Errorf("told %s of who moved, %s of nobody", told["quiet.place"], told["somewhere.else"])
	}
}

// An invitation is no longer open once one of the two blocked the other, and
// its page then names nobody.
func TestAnInvitationClosesWithABlock(t *testing.T) {
	for _, what := range []string{"artifact", "copy"} {
		for _, by := range []string{"the sender", "who has the address", "nobody"} {
			t.Run(what+", "+by, func(t *testing.T) {
				f := setup(t)
				if what == "copy" {
					f.send(t, "new@acme.dev")
				} else {
					f.gives(t, "new@acme.dev", librarydomain.RoleView)
				}
				f.Sharing.FinishMail()
				token := tokenIn(t, f.Mail.Last().Text)
				nam := f.joins(t, "new@acme.dev", "Nam")
				switch by {
				case "the sender":
					must(t, f.Sharing.Block(ctx, f.ana, string(nam), true))
				case "who has the address":
					must(t, f.Sharing.Block(ctx, nam, string(f.ana), true))
				}
				must(t, f.choose(f.ana, "quiet.place"))
				look, err := f.Sharing.LookInvite(ctx, "", token)
				if by == "nobody" {
					if err != nil || look.From.Handle != "quiet.place" {
						t.Errorf("without a block: %+v %v", look, err)
					}
					return
				}
				wantKind(t, err, kernel.KindNotFound, "after the block")
				if look != (sharing.InviteLook{}) || !strings.Contains(err.Error(), "this invite is no longer open") {
					t.Errorf("it says %+v, %v", look, err)
				}
			})
		}
	}
}

// Whom the owner told about a page is the handle they typed, and no account.
func TestTheTraceOfATellHasNoAccount(t *testing.T) {
	p := hereOnly(t)
	c := p.make(t, sharing.PublishInput{})
	p.tell(t, c.ID, "@bao")
	out, err := p.Sharing.Trace(ctx, library.Caller{Account: p.ana}, p.artifact, 0, 1)
	must(t, err)
	l := out.Lines[0]
	if l.About == nil || l.About.Handle != "bao" || l.LinkID != c.ID || l.SubjectKind != librarydomain.SubjectPerson {
		t.Fatalf("the line lost whom or which page: %+v", l)
	}
	if l.SubjectID != "" || l.About.ID != "" {
		t.Errorf("it names the account: subject %q, about %q", l.SubjectID, l.About.ID)
	}
}
