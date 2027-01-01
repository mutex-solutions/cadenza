package sharemail

import (
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// The ways something is shared by email: to somebody with an account by their
// handle or address, and to an address nobody has.
var ways = map[string]func(*testing.T, *scene){
	"give handle":  func(t *testing.T, x *scene) { x.gives(t, "@"+x.baoName) },
	"give address": func(t *testing.T, x *scene) { x.gives(t, x.baoMail()) },
	"give new":     func(t *testing.T, x *scene) { x.gives(t, x.fresh) },
	"copy handle":  func(t *testing.T, x *scene) { x.sends(t, "@"+x.baoName) },
	"copy address": func(t *testing.T, x *scene) { x.sends(t, x.baoMail()) },
	"copy new":     func(t *testing.T, x *scene) { x.sends(t, x.fresh) },
	"page handle":  func(t *testing.T, x *scene) { x.tells(t, "@"+x.baoName) },
	"page address": func(t *testing.T, x *scene) { x.tells(t, x.baoMail()) },
	"give handle by a mention": func(t *testing.T, x *scene) {
		x.to, x.link = "@"+x.baoName, ""
		posts, err := x.store.Library().ListPosts(t.Context(), x.ana, x.artifact)
		must(t, err)
		_, err = x.library.AddReply(t.Context(), x.ana, library.ReplyInput{PostID: posts[0].ID, Kind: "note", Text: x.to})
		must(t, err)
		must(t, x.sharing.ProcessMentions(t.Context()))
	},
	"page new": func(t *testing.T, x *scene) { x.tells(t, x.fresh) },
}

// reason is something that happens while an email waits; want is how many
// emails go out after it, of every way whose name has one of the words in of.
type reason struct {
	of     string
	happen func(*testing.T, *scene)
	want   int
}

var reasons = map[string]reason{
	"nothing": {"give copy page", func(*testing.T, *scene) {}, 1},
	"the address stopped all invites": {"give copy page", func(t *testing.T, x *scene) {
		must(t, x.accounts.StopInvitesTo(t.Context(), x.fresh))
		must(t, x.accounts.StopInvitesTo(t.Context(), x.baoMail()))
	}, 0},
	"the sender is suspended": {"give copy page", func(t *testing.T, x *scene) { x.suspends(t, x.ana, true) }, 0},
	"the sender is suspended and back": {"give copy page", func(t *testing.T, x *scene) {
		x.suspends(t, x.ana, true)
		x.suspends(t, x.ana, false)
	}, 1},
	"the sender is deleted":     {"give copy page", func(t *testing.T, x *scene) { x.deletes(t, x.ana) }, 0},
	"the receiver is suspended": {"handle address", func(t *testing.T, x *scene) { x.suspends(t, x.bao, true) }, 0},
	"the receiver is deleted":   {"handle", func(t *testing.T, x *scene) { x.deletes(t, x.bao) }, 0},
	"the sender blocks":         {"handle address", func(t *testing.T, x *scene) { must(t, x.sharing.Block(t.Context(), x.ana, string(x.bao), true)) }, 0},
	"the receiver blocks":       {"handle address", func(t *testing.T, x *scene) { must(t, x.sharing.Block(t.Context(), x.bao, string(x.ana), true)) }, 0},
	"the receiver takes nothing": {"handle address", func(t *testing.T, x *scene) {
		nobody := sharingdomain.SendersNobody
		_, err := x.sharing.SetPeople(t.Context(), x.bao, sharing.PeopleInput{WhoCanSend: &nobody})
		must(t, err)
	}, 0},
	"the receiver has another address": {"handle", func(t *testing.T, x *scene) {
		must(t, x.store.Access().SetPendingAccountEmail(t.Context(), x.bao, "moved-"+x.baoMail()))
		_, err := x.store.Access().VerifyAccountEmail(t.Context(), x.bao, "moved-"+x.baoMail())
		must(t, err)
	}, 0},
	"somebody else has the receiver's address": {"handle", func(t *testing.T, x *scene) {
		must(t, x.store.Access().SetPendingAccountEmail(t.Context(), x.bao, "moved-"+x.baoMail()))
		_, err := x.store.Access().VerifyAccountEmail(t.Context(), x.bao, "moved-"+x.baoMail())
		must(t, err)
		x.fresh = x.baoMail()
		x.joins(t)
	}, 0},
	"it was accepted":         {"handle address", func(t *testing.T, x *scene) { x.answers(t, sharingdomain.ShareAcceptOnce) }, 0},
	"it was declined":         {"handle address", func(t *testing.T, x *scene) { x.answers(t, sharingdomain.ShareDecline) }, 0},
	"the gift was taken back": {"give", func(t *testing.T, x *scene) { x.sets(t, sharing.PersonSet{Removed: true}) }, 0},
	"the copy was taken back": {"copy page", func(t *testing.T, x *scene) { must(t, x.sharing.RemoveCopy(t.Context(), x.ana, x.sent)) }, 0},
	"the role changed":        {"give", func(t *testing.T, x *scene) { x.sets(t, sharing.PersonSet{Role: librarydomain.RoleEdit}) }, 0},
	"the role changed and back": {"give", func(t *testing.T, x *scene) {
		x.sets(t, sharing.PersonSet{Role: librarydomain.RoleEdit})
		x.sets(t, sharing.PersonSet{Role: librarydomain.RoleView})
	}, 1},
	"the artifact is deleted": {"give", func(t *testing.T, x *scene) { must(t, x.library.Delete(t.Context(), x.ana, x.artifact)) }, 0},
	// A copy and a page are there without it.
	"the original is deleted": {"copy page", func(t *testing.T, x *scene) { must(t, x.library.Delete(t.Context(), x.ana, x.artifact)) }, 1},
	"an admin closes the artifact": {"give", func(t *testing.T, x *scene) {
		_, err := x.store.Account().TakeDownArtifact(t.Context(), x.ana, x.artifact, time.Now())
		must(t, err)
	}, 0},
	"an admin takes the copy down": {"copy page", func(t *testing.T, x *scene) { x.down.Store(x.page(t), true) }, 0},
	"the page is switched off": {"page", func(t *testing.T, x *scene) {
		_, err := x.sharing.SetPage(t.Context(), x.ana, x.sent, sharing.CopySetInput{On: new(false)})
		must(t, err)
	}, 0},
	"the page gets another address": {"page", func(t *testing.T, x *scene) {
		c, err := x.store.Sharing().GetCopy(t.Context(), x.copyID(t))
		must(t, err)
		c.Slug += "x"
		must(t, x.store.Sharing().SetCopyPage(t.Context(), c))
	}, 0},
	"the gift is given again": {"give", func(t *testing.T, x *scene) {
		x.sets(t, sharing.PersonSet{Removed: true})
		x.gives(t, x.to)
	}, 1},
	"the copy is sent again": {"copy", func(t *testing.T, x *scene) {
		must(t, x.sharing.RemoveCopy(t.Context(), x.ana, x.sent))
		x.sends(t, x.to)
	}, 1},
}

func (x *scene) copyID(t *testing.T) string {
	t.Helper()
	c, err := x.store.Sharing().GetSent(t.Context(), x.ana, x.sent)
	must(t, err)
	if c.CopyID != "" {
		return c.CopyID
	}
	return c.RemoteID
}

// page is where the copy or page sent last opens.
func (x *scene) page(t *testing.T) string {
	t.Helper()
	c, err := x.store.Sharing().GetSent(t.Context(), x.ana, x.sent)
	must(t, err)
	return strings.TrimPrefix(c.Link, baseURL)
}

// answers is Bao answering whatever was shared with them, later than it came.
func (x *scene) answers(t *testing.T, decision string) {
	t.Helper()
	time.Sleep(time.Second)
	id := x.artifact
	if x.sent != "" {
		id = x.copyID(t)
	}
	_, err := x.sharing.Decide(t.Context(), x.bao, id, decision)
	must(t, err)
}

// Reasons runs every reason against every way of sharing it is about: the
// mail server is away for the first try and back for the second.
func Reasons(t *testing.T, open func(*testing.T) storetest.Store) {
	synctest.Test(t, func(t *testing.T) {
		w := newWorld(t, open(t))
		for name, r := range reasons {
			for way, share := range ways {
				if !slices.ContainsFunc(strings.Fields(r.of), func(word string) bool { return strings.Contains(way, word) }) {
					continue
				}
				what := name + ", " + way
				x, before := w.scene(t), len(w.mail.took())
				w.mail.away.Store(true)
				tries := w.mail.tries.Load()
				share(t, x)
				synctest.Wait()
				if w.mail.tries.Load() != tries+1 {
					t.Errorf("%s: %d tries at once, want 1", what, w.mail.tries.Load()-tries)
				}
				r.happen(t, x)
				w.mail.away.Store(false)
				time.Sleep(10 * time.Minute)
				synctest.Wait()
				got := w.mail.took()[before:]
				if len(got) != r.want {
					t.Errorf("%s: %d emails, want %d", what, len(got), r.want)
				}
				for _, m := range got {
					x.works(t, what, m.Text)
				}
			}
		}
		w.moreForOneWhoIsIn(t, 1, func(*scene) {})
		w.moreForOneWhoIsIn(t, 0, func(x *scene) { must(t, x.sharing.Block(t.Context(), x.bao, string(x.ana), true)) })
		w.sharing.FinishMail()
		if strings.Contains(w.log.String(), "@example") || w.log.Len() != 0 {
			t.Errorf("the log: %s", w.log.String())
		}
	})
}

// moreForOneWhoIsIn gives more, by address, to somebody who is in already, with happen
// while the email waits; want emails go out.
func (w *world) moreForOneWhoIsIn(t *testing.T, want int, happen func(*scene)) {
	t.Helper()
	x := w.scene(t)
	w.mail.away.Store(false)
	x.gives(t, "@"+x.baoName)
	synctest.Wait()
	x.answers(t, sharingdomain.ShareAcceptOnce)
	before := len(w.mail.took())
	w.mail.away.Store(true)
	must(t, x.give(t, x.baoMail(), librarydomain.RoleEdit, sharing.GiveInput{}))
	synctest.Wait()
	happen(x)
	w.mail.away.Store(false)
	time.Sleep(10 * time.Minute)
	synctest.Wait()
	if got := len(w.mail.took()) - before; got != want {
		t.Errorf("more for somebody who is in: %d emails, want %d", got, want)
	}
}

// works checks that the link of an invitation in an email opens.
func (x *scene) works(t *testing.T, what, text string) {
	t.Helper()
	_, rest, ok := strings.Cut(text, "/invites/"+sharingdomain.PrefixInvite)
	if !ok {
		return
	}
	token := sharingdomain.PrefixInvite + strings.Fields(rest)[0]
	if _, err := x.sharing.LookInvite(t.Context(), "", token); err != nil {
		t.Errorf("%s: the link in the email: %v", what, err)
	}
}

// another gives the sender one more artifact.
func (x *scene) another(t *testing.T) {
	t.Helper()
	d, err := x.library.SaveDraft(t.Context(), x.ana, library.DraftInput{Title: "Another", Body: "two"})
	must(t, err)
	note, err := x.library.PublishDraft(t.Context(), x.ana, library.PublishDraftInput{ID: d.ID})
	must(t, err)
	x.artifact = note.ArtifactID
}

// joins makes the account of the address nobody had.
func (x *scene) joins(t *testing.T) kernel.OwnerID {
	t.Helper()
	dan := x.person(t, "dan"+x.baoName, "member")
	must(t, x.store.Access().SetPendingAccountEmail(t.Context(), dan, x.fresh))
	_, err := x.store.Access().VerifyAccountEmail(t.Context(), dan, x.fresh)
	must(t, err)
	return dan
}
