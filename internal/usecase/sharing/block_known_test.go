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

// named has who go by name.
func (f *fixture) named(t *testing.T, who kernel.OwnerID, name string) {
	t.Helper()
	_, err := f.Sharing.SetPeople(ctx, who, sharing.PeopleInput{Name: &name})
	must(t, err)
}

// anaSees checks how Ana's lists name Bao, whom she sent a copy and who sent
// her one: "Name @handle", and nothing about a handle he had before.
func (f *fixture) anaSees(t *testing.T, when, name, handle string) {
	t.Helper()
	check := func(where, gotName, gotHandle string) {
		t.Helper()
		if gotName != name || gotHandle != handle {
			t.Errorf("%s, %s: %q @%s, want %q @%s", when, where, gotName, gotHandle, name, handle)
		}
	}
	page, err := f.Sharing.Person(ctx, f.ana, string(f.bao))
	must(t, err)
	check("their page", page.Person.Name, page.Person.Handle)
	if page.Person.Was != "" || page.Person.UsedBefore != "" {
		t.Errorf("%s, their page tells of another handle: %+v", when, page.Person)
	}
	if len(page.Sent) != 1 || page.Sent[0].To != "@"+handle {
		t.Errorf("%s, what was sent: %+v, want to @%s", when, page.Sent, handle)
	}
	settings := f.people(t, f.ana)
	if len(settings.Contacts) != 1 {
		t.Fatalf("%s, the contacts: %+v", when, settings.Contacts)
	}
	check("the contacts", settings.Contacts[0].Name, settings.Contacts[0].Handle)
	items := f.shared(t, f.ana)
	if len(items) != 1 {
		t.Fatalf("%s, Shared with you: %+v", when, items)
	}
	check("Shared with you", items[0].From.Name, items[0].From.Handle)
	lib, err := f.Library.Library(ctx, f.ana, library.Query{Who: "shared"})
	must(t, err)
	if len(lib.Items) != 1 || lib.Items[0].From == nil {
		t.Fatalf("%s, the library: %+v", when, lib.Items)
	}
	check("the library", lib.Items[0].From.Name, lib.Items[0].From.Handle)
	who, err := f.Sharing.NameOf(ctx, f.ana, f.bao)
	must(t, err)
	check("a notification", strings.TrimSuffix(who.Name, " @"+handle), strings.TrimPrefix(who.Known, "@"))
	read, err := f.Store.Library().PersonName(ctx, f.ana, f.bao)
	must(t, err)
	check("what an agent reads", read.Label, read.Handle)
}

// acquainted is Ana and Bao, called Bao Le, who sent each other a copy; Bao
// then blocks her.
func acquainted(t *testing.T) *fixture {
	t.Helper()
	f := setup(t)
	f.named(t, f.bao, "Bao Le")
	must(t, f.Sharing.Always(ctx, f.ana, string(f.bao), true))
	_, err := f.Sharing.Send(ctx, f.bao, f.work(t, f.bao), sharing.SendInput{To: "@ana"})
	must(t, err)
	f.send(t, "@bao")
	f.anaSees(t, "before", "Bao Le", "bao")
	must(t, f.Sharing.Block(ctx, f.bao, string(f.ana), true))
	return f
}

// Whatever somebody changes after a block, the person they blocked sees them
// as they were, until the block ends.
func TestABlockKeepsHowSomebodyIsKnown(t *testing.T) {
	f := acquainted(t)
	f.anaSees(t, "blocked", "Bao Le", "bao")
	f.named(t, f.bao, "Quiet Person")
	f.anaSees(t, "with another name", "Bao Le", "bao")
	must(t, f.choose(f.bao, "quiet.place"))
	f.anaSees(t, "with another handle", "Bao Le", "bao")
	f.Clock.Advance(sharingdomain.HandleChangeEvery)
	must(t, f.choose(f.bao, "bao"))
	f.anaSees(t, "with the old handle again", "Bao Le", "bao")
	f.Clock.Advance(sharingdomain.HandleChangeEvery)
	must(t, f.choose(f.bao, "fresh.name"))
	f.anaSees(t, "with a third handle", "Bao Le", "bao")
	must(t, f.Sharing.Block(ctx, f.bao, string(f.ana), true)) // again: nothing changes
	f.anaSees(t, "blocked twice", "Bao Le", "bao")
	must(t, f.Sharing.Block(ctx, f.bao, string(f.ana), false))
	page, err := f.Sharing.Person(ctx, f.ana, string(f.bao))
	must(t, err)
	if page.Person.Name != "Quiet Person" || page.Person.Handle != "fresh.name" {
		t.Errorf("once unblocked: %+v", page.Person)
	}
}

// The handles somebody gave up are forgotten one by one; the one the person
// they blocked knew stays, and none of the later ones takes its place.
func TestABlockOutlastsOldHandles(t *testing.T) {
	f := acquainted(t)
	must(t, f.choose(f.bao, "quiet.place"))
	first := f.Clock.Now().Add(sharingdomain.HandleHeldFor + sharingdomain.UsedBeforeFor)
	f.Clock.Advance(sharingdomain.HandleChangeEvery)
	must(t, f.choose(f.bao, "fresh.name"))
	for _, when := range []string{"once the first is forgotten", "once all are"} {
		must(t, f.Store.Sharing().PurgeOldHandles(ctx, first))
		f.anaSees(t, when, "Bao Le", "bao")
		first = first.Add(sharingdomain.HandleChangeEvery)
	}
}

// Somebody who had no handle to see when they blocked still has none for the
// person they blocked, and the one they take is nobody's to them.
func TestABlockBeforeTheFirstHandle(t *testing.T) {
	f := setup(t)
	dan := f.joins(t, "dan@example.com", "Dan")
	f.named(t, dan, "Dan Vu")
	must(t, f.Sharing.Block(ctx, dan, string(f.ana), true))
	must(t, f.choose(dan, "dan.vu"))
	page, err := f.Sharing.Person(ctx, f.ana, string(dan))
	must(t, err)
	if page.Person.Handle != "" || page.Person.Name != "Dan Vu" {
		t.Errorf("Ana sees %+v", page.Person)
	}
	_, err = f.Sharing.Send(ctx, f.ana, f.artifact, sharing.SendInput{To: "@dan.vu"})
	wantKind(t, err, kernel.KindNotFound, "a send to the handle taken since")
}

// The people field looks for somebody who blocked by what the person they
// blocked knows, not by a name taken since.
func TestThePeopleFieldKnowsABlockerAsBefore(t *testing.T) {
	f := acquainted(t)
	f.named(t, f.bao, "Quiet Person")
	if got := f.find(t, f.Sharing, f.ana, "quiet"); len(got) != 0 {
		t.Errorf("found by the new name: %+v", got)
	}
	if got := f.find(t, f.Sharing, f.ana, "le"); len(got) != 1 || got[0].Name != "Bao Le" || got[0].Handle != "bao" {
		t.Errorf("found by the old name: %+v", got)
	}
	f.named(t, f.chi, "chi@example.com")
	f.gives(t, "@chi", librarydomain.RoleView)
	must(t, f.Sharing.Block(ctx, f.chi, string(f.ana), true))
	if got := f.find(t, f.Sharing, f.ana, "chi"); len(got) != 1 || got[0].Name != "" {
		t.Errorf("found with an address for a name: %+v", got)
	}
}

// The handle somebody had before a block is still said beside the one they had
// at the block, whatever comes after.
func TestAHandleFromBeforeABlockStaysSaid(t *testing.T) {
	f := setup(t)
	must(t, f.Sharing.Always(ctx, f.ana, string(f.bao), true))
	must(t, f.choose(f.bao, "bao.le"))
	f.Clock.Advance(sharingdomain.HandleChangeEvery)
	must(t, f.Sharing.Block(ctx, f.bao, string(f.ana), true))
	for _, now := range []string{"bao.le", "quiet.place"} {
		if now != "bao.le" {
			must(t, f.choose(f.bao, now))
		}
		page, err := f.Sharing.Person(ctx, f.ana, string(f.bao))
		must(t, err)
		if page.Person.Handle != "bao.le" || page.Person.Was != "bao" {
			t.Errorf("as @%s: %+v, want @bao.le, before @bao", now, page.Person)
		}
	}
}

// A source answers a second copy of one original the same, whether the person
// who blocked its sender had another handle for a while since or not.
func TestASourceDoesNotSayAHandleWasChangedAfterABlock(t *testing.T) {
	answers := map[bool]string{}
	for _, changed := range []bool{false, true} {
		h := setupOn(t, testkit.New(t))
		key := h.hostKey(t, h.ana)
		in := incoming(sharingdomain.AudiencePerson, "@bao", h.file)
		_, err := h.Sharing.Receive(ctx, key, in)
		must(t, err)
		must(t, h.Sharing.Block(ctx, h.bao, string(h.ana), true))
		if changed {
			must(t, h.choose(h.bao, "quiet.place"))
		}
		h.Clock.Advance(sharingdomain.HandleChangeEvery)
		if changed {
			must(t, h.choose(h.bao, "bao"))
		}
		out, err := h.Sharing.Receive(ctx, key, in)
		answers[changed] = fmt.Sprintf("%s to %s: %v", out.State, out.To, err)
	}
	if answers[false] != answers[true] {
		t.Errorf("without a change %q, after one %q", answers[false], answers[true])
	}
}

// Whoever takes a handle somebody gave up before they blocked is told apart by
// the name from the block, not by one taken since.
func TestAHandleUsedBeforeABlockNamesWhoHadItAsThen(t *testing.T) {
	f := setup(t)
	f.named(t, f.bao, "Bao Le")
	must(t, f.Sharing.Always(ctx, f.ana, string(f.bao), true))
	must(t, f.choose(f.bao, "bao.le"))
	f.Clock.Advance(sharingdomain.HandleHeldFor)
	must(t, f.Sharing.Block(ctx, f.bao, string(f.ana), true))
	f.named(t, f.bao, "Quiet Person")
	must(t, f.choose(f.chi, "bao"))
	page, err := f.Sharing.Person(ctx, f.ana, string(f.chi))
	must(t, err)
	if page.Person.Handle != "bao" || page.Person.UsedBefore != "Bao Le" {
		t.Errorf("Ana sees %+v, want @bao, used before by Bao Le", page.Person)
	}
}
