package sharing_test

import (
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// opened stores that who stands with Ana's artifact as state says.
func (f *fixture) opened(t *testing.T, who kernel.OwnerID, state, cameBy string) {
	t.Helper()
	must(t, f.Store.Sharing().SaveSharePerson(ctx, sharing.SharePerson{Owner: f.ana, ArtifactID: f.artifact, Person: who,
		Role: librarydomain.RoleView, State: state, CameBy: cameBy, CreatedAt: testkit.Start, AcceptedAt: testkit.Start}))
}

// The people on an artifact and its trace go by the same rule as every other
// list: who blocked somebody and took another handle since is not given away.
func TestPeopleOnAnArtifactKeepTheirNewHandleFromWhomTheyBlocked(t *testing.T) {
	f := setup(t)
	f.opened(t, f.bao, librarydomain.ShareIn, sharing.CameByHandle)
	f.opened(t, f.chi, librarydomain.ShareIn, sharing.CameByHandle)
	must(t, f.Sharing.Block(ctx, f.bao, string(f.chi), true))
	must(t, f.choose(f.bao, "quiet.place"))
	seen := func(who kernel.OwnerID) []string {
		t.Helper()
		x, err := f.Library.Resolve(ctx, library.Caller{Account: who}, f.artifact, librarydomain.RoleView)
		must(t, err)
		out, err := f.Sharing.Sharing(ctx, x)
		must(t, err)
		var got []string
		for _, p := range out.People {
			got = append(got, p.Person.Handle)
		}
		slices.Sort(got)
		return got
	}
	if got := seen(f.chi); !slices.Equal(got, []string{"bao", "chi"}) {
		t.Errorf("Chi, whom Bao blocked, sees %v", got)
	}
	if got := seen(f.ana); !slices.Equal(got, []string{"chi", "quiet.place"}) {
		t.Errorf("the owner sees %v", got)
	}
}

func TestTheTraceKeepsANewHandleFromWhomItsPersonBlocked(t *testing.T) {
	f := setup(t)
	f.opened(t, f.bao, librarydomain.ShareIn, sharing.CameByHandle)
	must(t, f.Sharing.Block(ctx, f.bao, string(f.ana), true))
	must(t, f.choose(f.bao, "quiet.place"))
	out, err := f.Sharing.Trace(ctx, library.Caller{Account: f.ana}, f.artifact, 0, 0)
	must(t, err)
	named := 0
	for _, l := range out.Lines {
		if l.Person == nil || l.Person.ID != string(f.bao) {
			continue
		}
		if named++; l.Person.Handle != "bao" {
			t.Errorf("the owner reads @%s", l.Person.Handle)
		}
	}
	if named == 0 {
		t.Fatalf("no line names Bao: %+v", out.Lines)
	}
}

// An agent reads the people on an artifact and its trace as its person does.
func TestAnAgentReadsTheHandleItsPersonKnows(t *testing.T) {
	f := setup(t)
	for _, who := range []kernel.OwnerID{f.bao, f.chi} {
		p, err := f.Store.Sharing().GetProfile(ctx, who)
		must(t, err)
		f.gives(t, "@"+p.Handle, librarydomain.RoleView)
		f.decides(t, who, sharingdomain.ShareAcceptOnce)
	}
	must(t, f.Sharing.Block(ctx, f.bao, string(f.chi), true))
	must(t, f.choose(f.bao, "quiet.place"))
	start, err := f.Access.PairStart(ctx, "desk", access.PairOrigin{Private: true, Addr: "192.168.1.20"})
	must(t, err)
	_, err = f.Access.PairApprove(ctx, f.chi, start.Code, "desk")
	must(t, err)
	poll, err := f.Access.PairPoll(ctx, start.PairID, start.Secret)
	must(t, err)
	_, agent := f.Session(t, poll.MachineKey, "reader")
	_, err = f.Permission.SetLevel(ctx, f.chi, permissiondomain.LevelEverything)
	must(t, err)
	people, err := f.Sharing.AgentPeople(ctx, agent, f.artifact)
	must(t, err)
	got := []string{}
	for _, p := range people {
		got = append(got, p.Handle)
	}
	trace, err := f.Sharing.AgentTrace(ctx, agent, f.artifact, 0, 0)
	must(t, err)
	for _, l := range trace.Lines {
		if l.Action == librarydomain.TracePersonJoined && l.Person != nil {
			got = append(got, "joined "+l.Person.Handle)
		}
	}
	slices.Sort(got)
	if want := []string{"ana", "bao", "chi", "joined bao", "joined chi"}; !slices.Equal(got, want) {
		t.Errorf("the agent of Chi, whom Bao blocked, reads %v, want %v", got, want)
	}
}

func TestWhoAcceptedALinkKeepsANewHandleFromWhomTheyBlocked(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		c := p.link(t, sharing.CopyLinkInput{})
		p.accept(t, p.bao, c.Link)
		must(t, p.Sharing.Block(ctx, p.bao, string(p.ana), true))
		must(t, p.choose(p.bao, "quiet.place"))
		if got := p.readers(t, c.ID); !slices.Equal(got, []string{"bao"}) {
			t.Errorf("accepted by %v", got)
		}
	})
}

// An invitation to an artifact waits while its owner has no handle, as a
// request does. What was accepted stays.
func TestAnInvitationToAnArtifactAlwaysSaysWhoSentIt(t *testing.T) {
	f := setup(t)
	f.opened(t, f.bao, librarydomain.ShareInvited, sharing.CameByHandle)
	f.opened(t, f.chi, librarydomain.ShareIn, sharing.CameByHandle)
	lists := func(who kernel.OwnerID) []sharing.SharedItem {
		t.Helper()
		out, err := f.Sharing.SharedWhat(ctx, who, "", sharingdomain.ItemOriginal)
		must(t, err)
		return out.Items
	}
	f.taken(t, f.ana, "ana")
	if got := lists(f.bao); len(got) != 0 {
		t.Errorf("an invitation from nobody: %+v", got[0].From)
	}
	if got := lists(f.chi); len(got) != 1 {
		t.Errorf("Chi, who is in, has %d", len(got))
	}
	must(t, f.choose(f.ana, "ana.new"))
	if got := lists(f.bao); len(got) != 1 || got[0].From.Handle != "ana.new" {
		t.Errorf("with the next handle: %+v", got)
	}
}

// A copy by link goes out under the handle its owner's app showed, and is
// accepted under the one the other's app showed. When that isn't theirs,
// nothing is made and nobody comes in.
func TestALinkGoesOutAndIsAcceptedUnderTheHandlesShown(t *testing.T) {
	f := setup(t)
	mai, tom := f.joins(t, "mai@x.vn", ""), f.joins(t, "tom@x.vn", "")
	art := f.work(t, mai)
	h, err := f.Sharing.PublishHere(ctx, mai)
	must(t, err)
	in := sharing.CopyLinkInput{HostID: h.ID, SendID: "press-0001", As: "bao"}
	_, err = f.Sharing.CopyLink(ctx, mai, art, in)
	if reason, _ := reasonOf(err); reason != kernel.ReasonHandleNotFree || f.people(t, mai).Handle != "" {
		t.Fatalf("made as a taken handle: %v", err)
	}
	in.As, in.SendID = "mai.tran", "press-0002"
	c, err := f.Sharing.CopyLink(ctx, mai, art, in)
	must(t, err)
	seen, as, err := f.Sharing.CopyInvitation(ctx, tom, slugOf(c.Link))
	must(t, err)
	if seen.From.Handle != "mai.tran" || as != "tom" {
		t.Fatalf("Tom reads that @%s shares, and will be @%s", seen.From.Handle, as)
	}
	_, err = f.Sharing.AcceptCopyLink(ctx, tom, slugOf(c.Link), "bao")
	if reason, _ := reasonOf(err); reason != kernel.ReasonHandleNotFree || len(f.shared(t, tom)) != 0 || f.people(t, tom).Handle != "" {
		t.Fatalf("accepted as a taken handle: %v", err)
	}
	_, err = f.Sharing.AcceptCopyLink(ctx, tom, slugOf(c.Link), as)
	must(t, err)
	out, err := f.Sharing.CopyReaders(ctx, mai, c.ID, "")
	must(t, err)
	if len(out.People) != 1 || out.People[0].Handle != "tom" {
		t.Errorf("accepted by %+v", out.People)
	}
}

// A link lets nobody new in while its owner has no handle.
func TestALinkWaitsWhileItsOwnerHasNoHandle(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		c := p.link(t, sharing.CopyLinkInput{})
		bao := p.accept(t, p.bao, c.Link)
		p.taken(t, p.ana, "ana")
		p.refused(t, p.chi, c.Link, kernel.KindNotFound, "", "a link from nobody")
		p.reads(t, p.bao, bao, true, "Bao, who accepted before")
		must(t, p.choose(p.ana, "ana.new"))
		p.accept(t, p.chi, c.Link)
	})
}

// Whoever is on an artifact together, or accepted a link that shows it, knows
// the other: the people field offers them. An address that was invited stays
// an address until its person comes in.
func TestSharingAnArtifactMakesPeopleKnown(t *testing.T) {
	f := setup(t)
	knows := func(who kernel.OwnerID, want ...string) {
		t.Helper()
		if got := handles(f.find(t, f.Sharing, who, "")); !slices.Equal(got, want) {
			t.Errorf("%s knows %v, want %v", who, got, want)
		}
	}
	f.opened(t, f.bao, librarydomain.ShareInvited, sharing.CameByEmail)
	f.opened(t, f.chi, librarydomain.ShareInvited, sharing.CameByHandle)
	knows(f.ana, "chi")
	knows(f.bao)
	f.opened(t, f.bao, librarydomain.ShareIn, sharing.CameByEmail)
	knows(f.ana, "bao", "chi")
	knows(f.bao, "ana")
	knows(f.chi)
	h, err := f.Sharing.PublishHere(ctx, f.ana)
	must(t, err)
	p := published{fixture: f, svc: f.Sharing, host: h.ID}
	tom, _ := f.Person(t, "tom")
	c := p.link(t, sharing.CopyLinkInput{})
	p.accept(t, tom, c.Link)
	knows(f.ana, "bao", "chi", "tom")
	knows(tom, "ana")
}
