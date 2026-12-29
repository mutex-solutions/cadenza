package sharing_test

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// published is a public page of Ana's on this server itself, or through
// another one, with the service she uses.
type published struct {
	*fixture
	svc  *sharing.Service
	host string
	w    *across
}

func eachPlace(t *testing.T, fn func(t *testing.T, p published)) {
	t.Run("here", func(t *testing.T) {
		f := setup(t)
		h, err := f.Sharing.PublishHere(ctx, f.ana)
		must(t, err)
		fn(t, published{fixture: f, svc: f.Sharing, host: h.ID})
	})
	t.Run("on a host", func(t *testing.T) {
		f, home, w, h := twoServers(t)
		fn(t, published{fixture: f, svc: home, host: h.ID, w: w})
	})
}

func (p published) make(t *testing.T, in sharing.PublishInput) sharing.SentCopy {
	t.Helper()
	in.HostID = p.host
	c, err := p.svc.Publish(ctx, p.ana, p.artifact, in)
	must(t, err)
	return c
}

func (p published) set(t *testing.T, id string, in sharing.CopySetInput) sharing.SentCopy {
	t.Helper()
	c, err := p.svc.SetPage(ctx, p.ana, id, in)
	must(t, err)
	return c
}

// opens checks what a visitor of link gets.
func (p published) opens(t *testing.T, link string, want bool) {
	t.Helper()
	_, err := p.Sharing.PublicCopy(ctx, slugOf(link))
	if want {
		must(t, err)
		return
	}
	if !kernel.Is(err, kernel.KindNotFound) || !kernel.HasReason(err, kernel.ReasonOff) {
		t.Errorf("a page that is off or ended answers %v", err)
	}
}

func TestAPageKeepsItsLinkWhenSwitchedOffAndOn(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		c := p.make(t, sharing.PublishInput{})
		if c.Off || c.Ended || c.EndsAt != 0 || c.Name != "" {
			t.Fatalf("a page nobody set: %+v", c)
		}
		off := p.set(t, c.ID, sharing.CopySetInput{On: new(false)})
		if !off.Off || off.State != sharingdomain.CopyPublic || off.Link != c.Link {
			t.Errorf("switched off: %+v", off)
		}
		p.opens(t, c.Link, false)
		if _, err := p.Sharing.CheckReportTarget(ctx, "/p/"+slugOf(c.Link)); !kernel.Is(err, kernel.KindNotFound) {
			t.Errorf("a report about a page that is off: %v", err)
		}
		if again := copiesOf(t, p.svc, p.fixture); !again[0].Off {
			t.Errorf("listed: %+v", again[0])
		}
		if on := p.set(t, c.ID, sharing.CopySetInput{On: new(true)}); on.Off || on.Link != c.Link {
			t.Errorf("switched on: %+v", on)
		}
		p.opens(t, c.Link, true)
	})
}

func TestAPageEndsByTheClockAndALaterEndOpensIt(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		end := p.Clock.Now().Add(24 * time.Hour)
		c := p.make(t, sharing.PublishInput{Name: "  Customer ", EndsAt: end.UnixMilli()})
		if c.Name != "Customer" || c.EndsAt != end.UnixMilli() || c.Ended {
			t.Fatalf("published: %+v", c)
		}
		p.opens(t, c.Link, true)
		p.Clock.Advance(24 * time.Hour)
		p.opens(t, c.Link, false)
		if l := copiesOf(t, p.svc, p.fixture)[0]; !l.Ended || l.Off {
			t.Errorf("listed after its end: %+v", l)
		}
		p.set(t, c.ID, sharing.CopySetInput{EndsAt: new(p.Clock.Now().Add(time.Hour).UnixMilli())})
		p.opens(t, c.Link, true)
		renamed := p.set(t, c.ID, sharing.CopySetInput{Name: new("Lan")})
		if renamed.Name != "Lan" || renamed.EndsAt == 0 {
			t.Errorf("a new name changed more: %+v", renamed)
		}
	})
}

func TestResetStopsTheOldLink(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		c := p.make(t, sharing.PublishInput{Name: "Customer"})
		n, err := p.svc.RenewPage(ctx, p.ana, c.ID, "")
		must(t, err)
		if n.Link == c.Link || n.ID != c.ID || n.Name != "Customer" {
			t.Fatalf("renewed %+v from %+v", n, c)
		}
		if _, err := p.Sharing.PublicCopy(ctx, slugOf(c.Link)); !kernel.Is(err, kernel.KindNotFound) || kernel.HasReason(err, kernel.ReasonOff) {
			t.Errorf("the old link: %v, want nothing there", err)
		}
		p.opens(t, n.Link, true)
		if l := copiesOf(t, p.svc, p.fixture); len(l) != 1 || l[0].Link != n.Link {
			t.Errorf("listed: %+v", l)
		}
		must(t, p.svc.RemoveCopy(ctx, p.ana, c.ID))
		if _, err := p.Sharing.PublicCopy(ctx, slugOf(n.Link)); !kernel.Is(err, kernel.KindNotFound) {
			t.Errorf("unpublished: %v", err)
		}
	})
}

// Repeating Reset link after a lost answer returns the same new link.
func TestRepeatingResetReturnsTheSameLink(t *testing.T) {
	f, home, w, h := twoServers(t)
	p := published{fixture: f, svc: home, host: h.ID, w: w}
	c := p.make(t, sharing.PublishInput{})
	w.loseSet = true
	_, err := home.RenewPage(ctx, f.ana, c.ID, c.Link)
	wantKind(t, err, kernel.KindUnavailable, "a lost answer")
	n, err := home.RenewPage(ctx, f.ana, c.ID, c.Link)
	must(t, err)
	again, err := home.RenewPage(ctx, f.ana, c.ID, c.Link)
	must(t, err)
	if n.Link == c.Link || again.Link != n.Link {
		t.Errorf("%s, then %s, in place of %s", n.Link, again.Link, c.Link)
	}
	p.opens(t, n.Link, true)
}

// A lost answer to the switch leaves this server behind the host; an empty
// call reads what the host has.
func TestAPagesSettingsAreReadBackFromItsHost(t *testing.T) {
	f, home, w, h := twoServers(t)
	p := published{fixture: f, svc: home, host: h.ID, w: w}
	end := f.Clock.Now().Add(time.Hour).UnixMilli()
	c := p.make(t, sharing.PublishInput{Name: "Lan"})
	w.loseSet = true
	_, err := home.SetPage(ctx, f.ana, c.ID, sharing.CopySetInput{On: new(false), EndsAt: &end})
	wantKind(t, err, kernel.KindUnavailable, "a lost answer")
	if l := copiesOf(t, home, f)[0]; l.Off {
		t.Fatalf("listed before the host answered: %+v", l)
	}
	if got := p.set(t, c.ID, sharing.CopySetInput{}); !got.Off || got.EndsAt != end || got.Name != "Lan" || got.Link != c.Link {
		t.Errorf("read back: %+v", got)
	}
	if l := copiesOf(t, home, f)[0]; !l.Off || l.EndsAt != end {
		t.Errorf("listed: %+v", l)
	}
	p.opens(t, c.Link, false)
}

// A takedown is of an address, so a page that is down gets no other one.
func TestAPageThatWasTakenDownCannotResetItsLink(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		c := p.make(t, sharing.PublishInput{})
		p.Sharing.UseTakedowns(func(link string) bool { return strings.HasSuffix(link, "/p/"+slugOf(c.Link)) })
		_, err := p.svc.RenewPage(ctx, p.ana, c.ID, "")
		wantKind(t, err, kernel.KindConflict, "a link reset for a page that is down")
		if l := copiesOf(t, p.svc, p.fixture); l[0].Link != c.Link {
			t.Errorf("listed: %+v", l)
		}
	})
}

func TestSeveralPagesOfOneArtifactAreSetApart(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		a, b := p.make(t, sharing.PublishInput{Name: "A"}), p.make(t, sharing.PublishInput{Name: "B"})
		p.set(t, a.ID, sharing.CopySetInput{On: new(false)})
		p.opens(t, a.Link, false)
		p.opens(t, b.Link, true)
		must(t, p.svc.RemoveCopy(ctx, p.ana, b.ID))
		p.set(t, a.ID, sharing.CopySetInput{On: new(true)})
		p.opens(t, a.Link, true)
	})
}

// One press of Publish whose answer was lost makes one page; another press
// makes another.
func TestPublishingAgainWithTheSameSendIDMakesNoSecondPage(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		in := sharing.PublishInput{SendID: "press-0001"}
		c := p.make(t, in)
		if again := p.make(t, in); again.ID != c.ID || again.Link != c.Link {
			t.Errorf("again: %+v, want %+v", again, c)
		}
		if other := p.make(t, sharing.PublishInput{SendID: "press-0002"}); other.ID == c.ID {
			t.Error("another press gave the first page")
		}
		must(t, p.svc.RemoveCopy(ctx, p.ana, c.ID))
		in.HostID = p.host
		_, err := p.svc.Publish(ctx, p.ana, p.artifact, in)
		wantKind(t, err, kernel.KindNotFound, "a page that was removed since")
		in.SendID = "short"
		_, err = p.svc.Publish(ctx, p.ana, p.artifact, in)
		wantKind(t, err, kernel.KindInvalid, "a send_id of another form")
	})
}

// A page whose answer was lost is finished by the same press, with its end,
// and never by a publish under another name.
func TestALostPageIsFinishedUnderItsOwnName(t *testing.T) {
	f, home, w, h := twoServers(t)
	p := published{fixture: f, svc: home, host: h.ID, w: w}
	in := sharing.PublishInput{HostID: h.ID, Name: "A", SendID: "press-0001", EndsAt: f.Clock.Now().Add(time.Hour).UnixMilli()}
	w.lose = 1
	_, err := home.Publish(ctx, f.ana, f.artifact, in)
	wantKind(t, err, kernel.KindUnavailable, "a lost answer")
	b := p.make(t, sharing.PublishInput{Name: "B"})
	a := p.make(t, in)
	if a.ID == b.ID || a.Name != "A" || a.EndsAt != in.EndsAt || len(copiesOf(t, home, f)) != 2 || len(w.made) != 2 {
		t.Fatalf("A %+v, B %+v, %d made", a, b, len(w.made))
	}
	f.Clock.Advance(time.Hour)
	p.opens(t, a.Link, false)
	p.opens(t, b.Link, true)
}

// Two presses under one name are two pages, also when the first answer was lost.
func TestAnotherPressDoesNotGoOnWithALostPage(t *testing.T) {
	f, home, w, h := twoServers(t)
	p := published{fixture: f, svc: home, host: h.ID, w: w}
	first := sharing.PublishInput{HostID: h.ID, SendID: "press-0001"}
	w.lose = 1
	_, err := home.Publish(ctx, f.ana, f.artifact, first)
	wantKind(t, err, kernel.KindUnavailable, "a lost answer")
	b := p.make(t, sharing.PublishInput{SendID: "press-0002"})
	if a := p.make(t, first); a.ID == b.ID || a.Link == b.Link {
		t.Errorf("both presses gave %+v", a)
	}
	if n := len(copiesOf(t, home, f)); n != 2 || len(w.made) != 2 {
		t.Errorf("%d listed, %d made", n, len(w.made))
	}
}

// Two publishes at once: one makes a page, the other is refused or makes its
// own; no page is made that the list doesn't have.
func TestTwoPublishesAtOnceLeaveNoUnlistedPage(t *testing.T) {
	f, home, w, h := twoServers(t)
	w.arrived, w.hold = make(chan struct{}), make(chan struct{})
	var wg sync.WaitGroup
	var first error
	wg.Go(func() {
		_, first = home.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID, Name: "A"})
	})
	<-w.arrived
	_, err := home.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID, Name: "B"})
	close(w.hold)
	wg.Wait()
	must(t, first)
	wantKind(t, err, kernel.KindConflict, "a second publish at the same moment")
	if n := len(copiesOf(t, home, f)); n != 1 || len(w.made) != 1 {
		t.Errorf("%d listed, %d made", n, len(w.made))
	}
}

// A host from before pages had an end makes none, rather than one that never
// ends, and its pages can't be set.
func TestAnOlderHostMakesNoPageWithAnEnd(t *testing.T) {
	f, home, w, h := twoServers(t)
	w.noPages = true
	_, err := home.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID, EndsAt: f.Clock.Now().Add(time.Hour).UnixMilli()})
	if !kernel.Is(err, kernel.KindConflict) || !kernel.HasReason(err, kernel.ReasonOldHost) || len(w.made) != 0 {
		t.Fatalf("%v, %d pages made", err, len(w.made))
	}
	c, err := home.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID})
	must(t, err)
	if can, err := home.HostCan(ctx, f.ana, h.ID); err != nil || can.SetPages {
		t.Errorf("it says it can: %+v %v", can, err)
	}
	_, err = home.SetPage(ctx, f.ana, c.ID, sharing.CopySetInput{On: new(false)})
	if !kernel.HasReason(err, kernel.ReasonOldHost) || copiesOf(t, home, f)[0].Off {
		t.Errorf("switched off on an older host: %v", err)
	}
	_, err = home.SetPage(ctx, f.ana, c.ID, sharing.CopySetInput{Name: new("Lan")})
	must(t, err) // the name stays here
	must(t, home.RemoveCopy(ctx, f.ana, c.ID))
}

func TestOnlyTheOwnerSetsAPublicPage(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		c := p.make(t, sharing.PublishInput{})
		off := sharing.CopySetInput{On: new(false)}
		_, err := p.svc.SetPage(ctx, p.bao, c.ID, off)
		wantKind(t, err, kernel.KindNotFound, "somebody else's page")
		_, err = p.svc.RenewPage(ctx, p.bao, c.ID, "")
		wantKind(t, err, kernel.KindNotFound, "a link reset for somebody else's page")
		_, err = p.svc.SetPage(ctx, p.ana, c.ID, sharing.CopySetInput{Name: new(strings.Repeat("x", 81))})
		wantKind(t, err, kernel.KindInvalid, "a long name")
		p.opens(t, c.Link, true)
		must(t, p.svc.RemoveCopy(ctx, p.ana, c.ID))
		_, err = p.svc.SetPage(ctx, p.ana, c.ID, sharing.CopySetInput{On: new(true)})
		wantKind(t, err, kernel.KindConflict, "a page that was removed")
	})
	f := setup(t)
	_, err := f.Sharing.SetPage(ctx, f.ana, f.send(t, "@bao").ID, sharing.CopySetInput{On: new(false)})
	wantKind(t, err, kernel.KindInvalid, "a copy sent to a person")
}

// One host key sets only the pages it made.
func TestAHostKeySetsOnlyItsOwnPages(t *testing.T) {
	f := setup(t)
	h, err := f.Sharing.PublishHere(ctx, f.ana)
	must(t, err)
	c, err := f.Sharing.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID})
	must(t, err)
	held, err := f.Sharing.PublicCopy(ctx, slugOf(c.Link))
	must(t, err)
	other, err := f.Sharing.AddHostKey(ctx, f.bao, "Laptop")
	must(t, err)
	k, err := f.Sharing.AuthenticateHostKey(ctx, other.Key)
	must(t, err)
	_, err = f.Sharing.ReceiveSet(ctx, k, held.ID, sharing.IncomingCopySet{On: new(false)})
	wantKind(t, err, kernel.KindNotFound, "another key's page")
	_, err = f.Sharing.ReceiveTell(ctx, k, held.ID, sharing.PageTellInput{To: "@chi"})
	wantKind(t, err, kernel.KindNotFound, "telling of another key's page")
}

// Keep up to date goes on while a page is off, and doesn't open it.
func TestAnUpdateLeavesAPageOff(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		c := p.make(t, sharing.PublishInput{Sync: true})
		p.set(t, c.ID, sharing.CopySetInput{On: new(false)})
		p.publish(t, p.artifact)
		n, err := p.svc.SyncDue(ctx)
		must(t, err)
		if l := copiesOf(t, p.svc, p.fixture)[0]; n != 1 || !l.Off || l.Version != 2 {
			t.Errorf("%d updated, %+v", n, l)
		}
		p.opens(t, c.Link, false)
	})
}

// An agent doesn't get around the owner who switched its link off, and is not
// given a link nobody can open.
func TestAnAgentMakesNoLinkInPlaceOfOneSwitchedOff(t *testing.T) {
	f := setup(t)
	h, err := f.Sharing.PublishHere(ctx, f.ana)
	must(t, err)
	_, err = f.Sharing.SetHost(ctx, f.ana, h.ID, sharing.ShareHostSettings{AgentsMayPublish: new(true)})
	must(t, err)
	in := sharing.AgentShareInput{To: h.URL}
	made, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, in)
	must(t, err)
	list := copiesOf(t, f.Sharing, f)
	_, err = f.Sharing.SetPage(ctx, f.ana, list[0].ID, sharing.CopySetInput{On: new(false)})
	must(t, err)
	_, err = f.Sharing.AgentShare(ctx, f.agent, f.artifact, in)
	wantKind(t, err, kernel.KindForbidden, "sharing what the owner switched off")
	if n := len(copiesOf(t, f.Sharing, f)); n != 1 {
		t.Errorf("%d links", n)
	}
	_, err = f.Sharing.SetPage(ctx, f.ana, list[0].ID, sharing.CopySetInput{On: new(true)})
	must(t, err)
	again, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, in)
	must(t, err)
	if again.Link != made.Link {
		t.Errorf("on again: %+v, want %s", again, made.Link)
	}
}

// Where agents have to ask, a page that is off doesn't answer them: the owner
// is asked.
func TestAnAgentAsksWhenTheOwnersPageIsOff(t *testing.T) {
	f := setup(t)
	h, err := f.Sharing.PublishHere(ctx, f.ana)
	must(t, err)
	_, err = f.Sharing.SetHost(ctx, f.ana, h.ID, sharing.ShareHostSettings{AgentsMayPublish: new(false)})
	must(t, err)
	c, err := f.Sharing.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID})
	must(t, err)
	_, err = f.Sharing.SetPage(ctx, f.ana, c.ID, sharing.CopySetInput{On: new(false)})
	must(t, err)
	out, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{To: h.URL})
	must(t, err)
	if out.Status != sharingdomain.ShareWaiting || out.Link != "" {
		t.Errorf("%+v, want the owner to be asked", out)
	}
}

// The end is days from now by the clock of the server the page is on, whatever
// moment a device with a wrong clock made of them.
func TestAPageEndsInDaysWhateverTheDevicesClockSays(t *testing.T) {
	const day = 24 * time.Hour
	eachPlace(t, func(t *testing.T, p published) {
		for _, off := range []time.Duration{-day - time.Hour, -15 * time.Minute, 15 * time.Minute, day} {
			said := p.Clock.Now().Add(off + day).UnixMilli()
			want := p.Clock.Now().Add(day).UnixMilli()
			c := p.make(t, sharing.PublishInput{EndsAt: said, EndsInDays: new(1)})
			if c.EndsAt != want {
				t.Errorf("published with a clock off by %v: ends %d, want %d", off, c.EndsAt, want)
			}
			c = p.set(t, c.ID, sharing.CopySetInput{EndsAt: &said, EndsInDays: new(7)})
			if want := p.Clock.Now().Add(7 * day).UnixMilli(); c.EndsAt != want {
				t.Errorf("set with a clock off by %v: ends %d, want %d", off, c.EndsAt, want)
			}
		}
	})
}

// A host counts the days itself, so the clock of the server that sends the page
// doesn't shorten or stretch them.
func TestAHostCountsAPagesDaysByItsOwnClock(t *testing.T) {
	const day = 24 * time.Hour
	f, _, w, h := twoServers(t)
	for _, off := range []time.Duration{-day, -15 * time.Minute, 15 * time.Minute, day} {
		clock := kernel.NewFakeClock(f.Clock.Now().Add(off))
		home := f.homeAt(w, clock)
		c, err := home.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID, EndsInDays: new(1)})
		must(t, err)
		set, err := home.SetPage(ctx, f.ana, c.ID, sharing.CopySetInput{EndsInDays: new(1)})
		must(t, err)
		if want := f.Clock.Now().Add(day).UnixMilli(); set.EndsAt != want {
			t.Errorf("a server %v off: ends %d, want %d", off, set.EndsAt, want)
		}
	}
}
