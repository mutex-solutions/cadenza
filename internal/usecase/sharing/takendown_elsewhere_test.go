package sharing_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// away is a copy an agent of Ana's sent Chi through another server, whose
// link answers what check says.
type away struct {
	*fixture
	home  *sharing.Service
	w     *across
	check *links
	id    string
}

func sentAway(t *testing.T) *away {
	t.Helper()
	f, _, w, host := twoServers(t)
	a := &away{fixture: f, w: w, check: &links{state: sharing.LinkUp}}
	a.home = sharing.NewService(sharing.Deps{Store: f.Store.Sharing(), Artifacts: f.Library, Files: f.Files, Remote: w, LinkChecker: a.check,
		Renderer: testkit.Markdown{}, Mailer: f.Mail, Accounts: f.Accounts, Clock: f.Clock, Publisher: f.Bus,
		BaseURL: "https://home.test", AllowLoopback: true})
	out, err := a.home.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@chi", Host: host.Name})
	must(t, err)
	a.id = out.RequestID
	_, err = a.home.DecidePublish(ctx, f.ana, out.RequestID, sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 1})
	must(t, err)
	return a
}

// through is Ana's server again, reaching the other one through remote and
// its pages through check.
func (a *away) through(remote sharing.Remote, check sharing.LinkChecker) {
	a.home = sharing.NewService(sharing.Deps{Store: a.Store.Sharing(), Artifacts: a.Library, Files: a.Files, Remote: remote, LinkChecker: check,
		Renderer: testkit.Markdown{}, Accounts: a.Accounts, Clock: a.Clock, Publisher: a.Bus, BaseURL: "https://home.test", AllowLoopback: true})
}

// takenDown has an agent hear that the copy was taken down.
func (a *away) takenDown(t *testing.T) {
	t.Helper()
	a.check.state = sharing.LinkTakenDown
	_, err := a.share()
	wantKind(t, err, kernel.KindConflict, "a copy that was taken down")
}

func (a *away) share() (sharing.AgentShareOutput, error) {
	return a.home.AgentShare(ctx, a.agent, a.artifact, sharing.AgentShareInput{ToPerson: "@chi", Host: "Team"})
}

// stored is the state this server keeps, without asking anybody.
func (a *away) stored(t *testing.T) string {
	t.Helper()
	rows, err := a.Store.Sharing().ListActiveSent(ctx, a.ana, a.artifact)
	must(t, err)
	return rows[0].State(sharingdomain.Seen{})
}

func (a *away) wantShare(t *testing.T, want string) {
	t.Helper()
	if got := copiesOf(t, a.home, a.fixture)[0].State; got != want {
		t.Errorf("Share says %q, want %q", got, want)
	}
}

// changes counts the events that make an open Share read its copies again.
func (a *away) changes(t *testing.T) (n int) {
	t.Helper()
	all, err := a.Store.Events().ListEvents(ctx, a.ana, 0, 1000)
	must(t, err)
	for _, e := range all {
		if e.Kind == sharingdomain.EventCopyChanged {
			n++
		}
	}
	return n
}

// An agent that hears of a takedown on another server sends its human to
// Share, so Share says it too, at once where it is open.
func TestShareShowsATakedownElsewhereThatAnAgentWasToldOf(t *testing.T) {
	for how, ask := range map[string]func(*away) error{
		"sharing again": func(a *away) error { _, err := a.share(); return err },
		"waiting":       func(a *away) error { _, err := a.home.PublishRequestState(ctx, a.agent, a.id); return err },
	} {
		t.Run(how, func(t *testing.T) {
			a := sentAway(t)
			before := a.changes(t)
			a.check.state = sharing.LinkTakenDown
			for range 2 {
				wantKind(t, ask(a), kernel.KindConflict, "a copy that was taken down")
			}
			a.wantShare(t, sharingdomain.CopyTakenDown)
			if n := a.changes(t) - before; n != 1 {
				t.Errorf("the apps were told %d times, want once", n)
			}
			// Its source is away: what was found stays.
			*a.check = links{err: kernel.Unavailable("no answer")}
			a.wantShare(t, sharingdomain.CopyTakenDown)
			wantKind(t, ask(a), kernel.KindConflict, "a copy whose source is away")
		})
	}
}

// Once the other server's admin restores the copy, it reads as before to
// whoever looks first, without a new version and without sending it again.
func TestACopyRestoredElsewhereReadsAsBefore(t *testing.T) {
	down := func(t *testing.T) *away {
		a := sentAway(t)
		a.check.state = sharing.LinkTakenDown
		_, err := a.share()
		wantKind(t, err, kernel.KindConflict, "a copy that was taken down")
		a.check.state = sharing.LinkUp
		return a
	}
	kept := func(t *testing.T, a *away) {
		t.Helper()
		if got := a.stored(t); got != sharingdomain.CopySent {
			t.Errorf("this server keeps %q", got)
		}
		if a.w.pushes != 0 {
			t.Errorf("the copy was sent again %d times", a.w.pushes)
		}
	}
	t.Run("the agent", func(t *testing.T) {
		a := down(t)
		if out, err := a.share(); err != nil || out.Status != sharingdomain.CopySent {
			t.Errorf("sharing again: %+v, %v", out, err)
		}
		kept(t, a)
	})
	t.Run("the owner in Share", func(t *testing.T) {
		a := down(t)
		a.wantShare(t, sharingdomain.CopySent)
		kept(t, a)
	})
}

// The owner's own public link that was restored is given to an agent again.
func TestARestoredLinkOfTheOwnerIsGivenAgain(t *testing.T) {
	for _, mayPublish := range []bool{true, false} {
		t.Run(fmt.Sprintf("agents may publish: %v", mayPublish), func(t *testing.T) {
			f := setup(t)
			host, svc, remote, check := f.checked(t, mayPublish)
			made, err := svc.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host})
			must(t, err)
			rows, err := f.Store.Sharing().ListActiveSent(ctx, f.ana, f.artifact)
			must(t, err)
			must(t, f.Store.Sharing().SetSentTakenDown(ctx, f.ana, rows[0].ID, true))
			check.state = sharing.LinkUp
			out, err := svc.AgentShare(ctx, f.agent, f.artifact, toHost)
			must(t, err)
			if out.Link != made.Link || remote.count() != 1 {
				t.Errorf("%+v, %d pages made", out, remote.count())
			}
		})
	}
}

// oldSource answers an update the way servers before v0.3.5 do: "sent", also
// for a copy that is down, and keeps no ids; v0.3.5 keeps them, and answers
// so for a copy sent to a person only.
type oldSource struct {
	*across
	keepsIDs bool
}

func (o oldSource) Upload(ctx context.Context, c sharing.Conn, files []sharing.FileSource) (bool, error) {
	_, err := o.across.Upload(ctx, c, files)
	return o.keepsIDs, err
}

func (o oldSource) Update(ctx context.Context, c sharing.Conn, id string, in sharing.IncomingCopy) (sharing.IncomingCopyOutput, error) {
	out, err := o.across.Update(ctx, c, id, in)
	out.State = sharingdomain.CopySent
	return out, err
}

// An older source doesn't say in its answer that the copy is down, so an
// update doesn't make it "sent" while its page says so or can't be asked.
func TestAnUpdateToAnOlderSourceKeepsATakedown(t *testing.T) {
	for _, keepsIDs := range []bool{false, true} {
		t.Run(fmt.Sprintf("v0.3.5: %v", keepsIDs), func(t *testing.T) {
			a := sentAway(t)
			a.through(oldSource{a.w, keepsIDs}, a.check)
			a.takenDown(t)
			id := copiesOf(t, a.home, a.fixture)[0].ID
			for _, page := range []links{{state: sharing.LinkTakenDown}, {state: sharing.LinkUnknown}, {err: kernel.Unavailable("no answer")}} {
				*a.check = page
				a.publish(t, a.artifact)
				sent, err := a.home.UpdateCopy(ctx, a.ana, id)
				must(t, err)
				if sent.State != sharingdomain.CopyTakenDown || a.stored(t) != sharingdomain.CopyTakenDown {
					t.Errorf("updated while its page says %+v: %q, kept %q", page, sent.State, a.stored(t))
				}
			}
			*a.check = links{state: sharing.LinkUp}
			a.Clock.Advance(time.Minute) // its source was silent just now
			a.wantShare(t, sharingdomain.CopySent)
		})
	}
}

// A page that says it is down counts more than a "sent" given just before.
func TestAPageThatIsDownCountsMoreThanTheAnswerToAnUpdate(t *testing.T) {
	f := setup(t)
	host, svc, remote, check := f.checked(t, true)
	remote.keepsIDs = true
	made, err := svc.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host})
	must(t, err)
	must(t, f.Store.Sharing().SetSentTakenDown(ctx, f.ana, made.ID, true))
	check.state = sharing.LinkTakenDown
	f.publish(t, f.artifact)
	sent, err := svc.UpdateCopy(ctx, f.ana, made.ID)
	must(t, err)
	if sent.State != sharingdomain.CopyTakenDown {
		t.Errorf("updated: %q", sent.State)
	}
}

// Remove finds the takedown too, on a source that isn't connected any more,
// and says so; the list agrees.
func TestShareShowsATakedownThatRemoveFound(t *testing.T) {
	f := setup(t)
	sent := sharingdomain.NewSent(sharingdomain.Original{Owner: f.ana, ArtifactID: f.artifact, Title: "Plan", Version: 1},
		sharingdomain.AudiencePerson, false, f.Clock.Now())
	sent.HostID, sent.RemoteID, sent.Link = "h_gone", "c_there", "https://elsewhere.test/s/x"
	must(t, f.Store.Sharing().CreateSent(ctx, sent))
	home := sharing.NewService(sharing.Deps{Store: f.Store.Sharing(), Artifacts: f.Library, Files: f.Files, LinkChecker: links{state: sharing.LinkTakenDown},
		Renderer: testkit.Markdown{}, Accounts: f.Accounts, Clock: f.Clock, Publisher: f.Bus, BaseURL: f.BaseURL})
	wantKind(t, home.RemoveCopy(ctx, f.ana, sent.ID), kernel.KindConflict, "removing a copy that is down")
	kept, err := f.Store.Sharing().GetSent(ctx, f.ana, sent.ID)
	must(t, err)
	if !kept.TakenDown {
		t.Error("what Remove found is not kept")
	}
}

// A page on this server that was down at an update and is restored since
// isn't called taken down: this server knows without asking.
func TestACopyRestoredHereReadsAsBefore(t *testing.T) {
	f := setup(t)
	sent := sharingdomain.NewSent(sharingdomain.Original{Owner: f.ana, ArtifactID: f.artifact, Title: "Plan", Version: 1},
		sharingdomain.AudiencePublic, false, f.Clock.Now())
	sent.HostID, sent.RemoteID, sent.Link, sent.TakenDown = "h_here", "c_here", f.BaseURL+"/p/x", true
	must(t, f.Store.Sharing().CreateSent(ctx, sent))
	must(t, f.Store.Sharing().SetSentTakenDown(ctx, f.ana, sent.ID, true))
	home := sharing.NewService(sharing.Deps{Store: f.Store.Sharing(), Artifacts: f.Library, Files: f.Files, LinkChecker: links{},
		Renderer: testkit.Markdown{}, Accounts: f.Accounts, Clock: f.Clock, Publisher: f.Bus, BaseURL: f.BaseURL})
	home.UseTakedowns(func(string) bool { return false })
	if got := copiesOf(t, home, f)[0].State; got != sharingdomain.CopyPublic {
		t.Errorf("Share says %q", got)
	}
}

// A source whose page says that it is down isn't sent the version again, so
// the agent hears of the takedown whatever the source answers to that.
func TestAPageThatSaysItIsDownIsNotSentAgain(t *testing.T) {
	f := setup(t)
	_, svc, remote, check := f.checked(t, true)
	_, err := svc.AgentShare(ctx, f.agent, f.artifact, toHost)
	must(t, err)
	check.state, remote.gone = sharing.LinkTakenDown, true
	_, err = svc.AgentShare(ctx, f.agent, f.artifact, toHost)
	if !kernel.Is(err, kernel.KindConflict) || !strings.Contains(err.Error(), "took this page down") {
		t.Errorf("%v", err)
	}
}

// deadlines notes how long each look at a link may take, and gets no answer
// unless there is one.
type deadlines struct {
	answer sharing.LinkState
	left   []time.Duration
	during func() // runs in each look, if set
}

func (d *deadlines) CheckLink(ctx context.Context, _, _ string) (sharing.LinkState, error) {
	until, _ := ctx.Deadline()
	d.left = append(d.left, time.Until(until))
	if d.during != nil {
		d.during()
	}
	if d.answer != sharing.LinkUnknown {
		return d.answer, nil
	}
	return sharing.LinkUnknown, kernel.Unavailable("no answer")
}

// Share opens soon also when the source of a copy that is down doesn't
// answer, and asks about no copy that is up or removed.
func TestShareDoesNotWaitLongForASource(t *testing.T) {
	f := setup(t)
	for _, c := range []struct{ down, removed bool }{{true, false}, {false, false}, {true, true}} {
		sent := sharingdomain.NewSent(sharingdomain.Original{Owner: f.ana, ArtifactID: f.artifact, Title: "Plan", Version: 1},
			sharingdomain.AudiencePublic, false, f.Clock.Now())
		sent.HostID, sent.RemoteID, sent.Link = "h_there", "c_there", "https://elsewhere.test/p/x"
		must(t, f.Store.Sharing().CreateSent(ctx, sent))
		must(t, f.Store.Sharing().SetSentTakenDown(ctx, f.ana, sent.ID, c.down))
		if c.removed {
			must(t, f.Store.Sharing().RemoveSent(ctx, f.ana, sent.ID, f.Clock.Now()))
		}
	}
	asked := &deadlines{}
	home := sharing.NewService(sharing.Deps{Store: f.Store.Sharing(), Artifacts: f.Library, Files: f.Files, LinkChecker: asked,
		Renderer: testkit.Markdown{}, Accounts: f.Accounts, Clock: f.Clock, Publisher: f.Bus, BaseURL: f.BaseURL})
	copiesOf(t, home, f)
	if len(asked.left) != 1 || asked.left[0] <= 0 || asked.left[0] > 3*time.Second {
		t.Errorf("asked with %v left, want once with at most 3 s", asked.left)
	}
}

// Share and the card that allows editing read the same list, often one right
// after the other. A source that just didn't answer holds up only the first,
// until a minute has passed or it answers somebody.
func TestShareLeavesASilentSourceAloneForAMinute(t *testing.T) {
	a := sentAway(t)
	a.takenDown(t)
	asked := &deadlines{}
	a.through(a.w, asked)
	for i, want := range []int{1, 1, 2} {
		if i == 2 {
			a.Clock.Advance(time.Minute)
		}
		a.wantShare(t, sharingdomain.CopyTakenDown)
		if len(asked.left) != want {
			t.Fatalf("list %d: asked %d times, want %d", i+1, len(asked.left), want)
		}
	}
	// It answers an agent, so Share asks it again at once.
	a.through(a.w, asked)
	a.wantShare(t, sharingdomain.CopyTakenDown)
	asked.answer = sharing.LinkTakenDown
	_, err := a.share()
	wantKind(t, err, kernel.KindConflict, "a copy that is still down")
	asked.answer, asked.left = sharing.LinkUnknown, nil
	a.wantShare(t, sharingdomain.CopyTakenDown)
	if len(asked.left) != 1 {
		t.Errorf("after an answer: asked %d times, want once", len(asked.left))
	}
	// Whoever closed Share before the answer says nothing about the source.
	asked = &deadlines{}
	a.through(a.w, asked)
	closed, cancel := context.WithCancel(ctx)
	asked.during = cancel
	_, _ = a.home.Copies(closed, a.ana, a.artifact)
	asked.during = nil
	a.wantShare(t, sharingdomain.CopyTakenDown)
	if len(asked.left) != 2 {
		t.Errorf("after a Share that was closed: asked %d times, want 2", len(asked.left))
	}
}

// slowPage answers the first look at a page only after during has run.
type slowPage struct {
	*links
	first  sharing.LinkState
	during func()
}

func (p *slowPage) CheckLink(ctx context.Context, link, id string) (sharing.LinkState, error) {
	if during := p.during; during != nil {
		p.during = nil
		during()
		return p.first, nil
	}
	return p.links.CheckLink(ctx, link, id)
}

// Of two looks at a page, what the later one found stays, also when the
// answer to the earlier one arrives after it.
func TestALateAnswerDoesNotReplaceANewerOne(t *testing.T) {
	for _, c := range []struct {
		name        string
		late, newer sharing.LinkState
		kept        string
	}{
		{"restored, then taken down again", sharing.LinkUp, sharing.LinkTakenDown, sharingdomain.CopyTakenDown},
		{"taken down, then restored", sharing.LinkTakenDown, sharing.LinkUp, sharingdomain.CopySent},
	} {
		t.Run(c.name, func(t *testing.T) {
			a := sentAway(t)
			a.takenDown(t)
			page := &slowPage{links: a.check, first: c.late}
			page.during = func() {
				for _, state := range []sharing.LinkState{c.late, c.newer} {
					a.check.state = state
					_, _ = a.share()
				}
				if got := a.stored(t); got != c.kept {
					t.Errorf("before the late answer: %q, want %q", got, c.kept)
				}
			}
			a.through(a.w, page)
			a.wantShare(t, c.kept)
			if got := a.stored(t); got != c.kept {
				t.Errorf("the late answer left %q, want %q", got, c.kept)
			}
		})
	}
}

// Share open in two tabs and an agent that asks all find the restored copy at
// the same moment: each reads it as before, and the apps are told once.
func TestARestoredCopyIsFoundByManyAtOnce(t *testing.T) {
	a := sentAway(t)
	a.takenDown(t)
	a.check.state = sharing.LinkUp
	before := a.changes(t)
	var all sync.WaitGroup
	for range 8 {
		all.Go(func() {
			list, err := a.home.Copies(ctx, a.ana, a.artifact)
			if err != nil || list.Copies[0].State != sharingdomain.CopySent {
				t.Errorf("%+v, %v", list, err)
			}
		})
		all.Go(func() {
			if _, err := a.home.PublishRequestState(ctx, a.agent, a.id); err != nil {
				t.Error(err)
			}
		})
	}
	all.Wait()
	if got := a.stored(t); got != sharingdomain.CopySent {
		t.Errorf("this server keeps %q", got)
	}
	if n := a.changes(t) - before; n != 1 {
		t.Errorf("the apps were told %d times, want once", n)
	}
}

// inTurn answers two looks at a page, both under way at once, one after the
// other: the second once the first is dealt with.
type inTurn struct {
	looks             atomic.Int32
	one, two, oneIsIn chan struct{}
}

func (p *inTurn) CheckLink(context.Context, string, string) (sharing.LinkState, error) {
	if p.looks.Add(1) == 1 {
		close(p.one)
		<-p.two
	} else {
		close(p.two)
		<-p.oneIsIn
	}
	return sharing.LinkUp, nil
}

// An agent and Share finding the same thing are one piece of news.
// Two automatic checks of the same address now wait for one another.
func TestWhatTwoLooksFindIsToldOnce(t *testing.T) {
	a := sentAway(t)
	a.takenDown(t)
	page := &inTurn{one: make(chan struct{}), two: make(chan struct{}), oneIsIn: make(chan struct{})}
	a.through(a.w, page)
	before := a.changes(t)
	go func() {
		defer close(page.oneIsIn)
		if _, err := a.home.PublishRequestState(ctx, a.agent, a.id); err != nil {
			t.Error(err)
		}
	}()
	<-page.one
	a.wantShare(t, sharingdomain.CopySent)
	if n := a.changes(t) - before; n != 1 {
		t.Errorf("the apps were told %d times, want once", n)
	}
}
