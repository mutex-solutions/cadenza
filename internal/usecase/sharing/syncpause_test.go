package sharing_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// editor is Chi able to edit Ana's artifact.
func (f *fixture) editor() sharing.SharePerson {
	return sharing.SharePerson{Owner: f.ana, ArtifactID: f.artifact, Person: f.chi, Role: librarydomain.RoleEdit,
		State: librarydomain.ShareIn, CameBy: sharing.CameByHandle, CreatedAt: testkit.Start, AcceptedAt: testkit.Start}
}

// letIn lets Chi edit the artifact.
func (f *fixture) letIn(t *testing.T, svc *sharing.Service) {
	t.Helper()
	must(t, svc.LetIn(ctx, f.editor(), nil))
}

// wantPaused checks that the owner reads every copy as paused, on version.
func (f *fixture) wantPaused(t *testing.T, svc *sharing.Service, when string, version int) {
	t.Helper()
	copies := copiesOf(t, svc, f)
	if len(copies) == 0 {
		t.Fatalf("%s: no copies", when)
	}
	for _, c := range copies {
		if c.Sync != sharingdomain.SyncManual || !c.SyncPaused || c.Version != version {
			t.Errorf("%s: %s copy on version %d, sync %q, paused %v; want version %d, manual and paused", when, c.Audience, c.Version, c.Sync, c.SyncPaused, version)
		}
	}
}

func wantSynced(t *testing.T, svc *sharing.Service, want int, when string) {
	t.Helper()
	if n, err := svc.SyncDue(ctx); err != nil || n != want {
		t.Errorf("%s: %d updates went out (%v), want %d", when, n, err, want)
	}
}

// Once somebody else can edit, no page and no copy takes a new version by
// itself: not one that was due already, and not after the last editor left.
// The owner turns one page on, and only that one goes on.
func TestKeepUpToDateStopsOnceSomebodyCanEdit(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		page := p.make(t, sharing.PublishInput{Sync: true, Name: "one"})
		p.make(t, sharing.PublishInput{Name: "two"})
		_, err := p.Sharing.Send(ctx, p.ana, p.artifact, sharing.SendInput{To: "@bao", Sync: true})
		must(t, err)
		if page.Sync != sharingdomain.SyncAuto || page.SyncPaused {
			t.Fatalf("with nobody else: %+v", page)
		}
		p.publish(t, p.artifact) // due from now on
		p.letIn(t, p.svc)
		wantSynced(t, p.svc, 0, "due before somebody could edit")
		p.wantPaused(t, p.svc, "somebody can edit", 1)
		if did := p.words(t, p.svc, p.artifact); !slices.Equal(did[len(did)-2:], []string{"server sync_off", "server sync_off"}) || slices.Contains(did[:len(did)-2], "server sync_off") {
			t.Errorf("the trace has a line for each that was kept up to date: %q", did)
		}

		gone := p.editor()
		must(t, p.Store.Sharing().SetShareState(ctx, gone, librarydomain.ShareLeft))
		p.publish(t, p.artifact)
		wantSynced(t, p.svc, 0, "after the last editor left")
		p.wantPaused(t, p.svc, "the last editor left", 1)

		on, err := p.svc.SetSync(ctx, p.ana, page.ID, true)
		must(t, err)
		if on.Sync != sharingdomain.SyncAuto || on.SyncPaused || on.Version != 3 {
			t.Errorf("the owner turned it on: %+v", on)
		}
		p.publish(t, p.artifact)
		wantSynced(t, p.svc, 1, "the page the owner turned on")
	})
}

// The pause is part of what lets somebody in: undone with it.
func TestAPauseIsUndoneWithWhatCausedIt(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		p.make(t, sharing.PublishInput{Sync: true})
		failed := errors.New("not let in")
		if err := p.svc.LetIn(ctx, p.editor(), failed); !errors.Is(err, failed) {
			t.Fatal(err)
		}
		if c := copiesOf(t, p.svc, p.fixture)[0]; c.Sync != sharingdomain.SyncAuto || c.SyncPaused {
			t.Errorf("paused though nobody came in: %+v", c)
		}
	})
}

// letsInAt lets somebody in at a moment of the job.
type letsInAt struct {
	sharing.Artifacts
	listed, read func()
}

func (a letsInAt) NoteState(c context.Context, owner kernel.OwnerID, id string) (library.NoteState, error) {
	st, err := a.Artifacts.NoteState(c, owner, id)
	a.listed()
	return st, err
}

func (a letsInAt) Snapshot(c context.Context, owner kernel.OwnerID, id string, version int) (library.Snapshot, error) {
	snap, err := a.Artifacts.Snapshot(c, owner, id, version)
	a.read()
	return snap, err
}

// The job looks again before each update: one it listed, or whose content it
// read, stays behind when somebody is let in before it goes out.
func TestAListedUpdateIsNotSentOnceSomebodyCanEdit(t *testing.T) {
	for _, at := range []string{"listed", "read"} {
		t.Run(at, func(t *testing.T) {
			f, home, w, h := twoServers(t)
			_, err := home.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID, Sync: true})
			must(t, err)
			f.publish(t, f.artifact)
			hooks := letsInAt{Artifacts: f.Library, listed: func() {}, read: func() {}}
			if at == "listed" {
				hooks.listed = func() { f.letIn(t, home) }
			} else {
				hooks.read = func() { f.letIn(t, home) }
			}
			job := sharing.NewService(sharing.Deps{Store: f.Store.Sharing(), Artifacts: hooks, Files: f.Files, Remote: w, Renderer: testkit.Markdown{},
				Accounts: f.Accounts, Clock: f.Clock, Publisher: f.Bus, BaseURL: "https://home.test", AllowLoopback: true})
			wantSynced(t, job, 0, at)
			if w.pushes != 0 {
				t.Errorf("%d updates reached the host", w.pushes)
			}
			f.wantPaused(t, home, at, 1)
		})
	}
}

// What is made while somebody can edit, or could by accepting, starts paused,
// whoever makes it. People who only read change nothing.
func TestWhatIsMadeWhileSomebodyCanEditStartsPaused(t *testing.T) {
	later := testkit.Start.Add(240 * time.Hour)
	for name, c := range map[string]struct {
		change func(*sharing.SharePerson)
		paused bool
	}{
		"can edit":         {func(*sharing.SharePerson) {}, true},
		"invited to edit":  {func(p *sharing.SharePerson) { p.State, p.EndsAt = librarydomain.ShareInvited, later }, true},
		"declined, unseen": {func(p *sharing.SharePerson) { p.State, p.EndsAt = librarydomain.ShareDeclined, later }, true},
		"the invitation ended": {func(p *sharing.SharePerson) {
			p.State, p.EndsAt = librarydomain.ShareInvited, testkit.Start.Add(-time.Hour)
		}, false},
		"can view": {func(p *sharing.SharePerson) { p.Role = librarydomain.RoleView }, false},
		"removed":  {func(p *sharing.SharePerson) { p.State = librarydomain.ShareRemoved }, false},
		"left":     {func(p *sharing.SharePerson) { p.State = librarydomain.ShareLeft }, false},
	} {
		t.Run(name, func(t *testing.T) {
			eachPlace(t, func(t *testing.T, p published) {
				who := p.editor()
				c.change(&who)
				must(t, p.Store.Sharing().SaveSharePerson(ctx, who))
				page := p.make(t, sharing.PublishInput{Sync: true})
				sent, err := p.Sharing.Send(ctx, p.ana, p.artifact, sharing.SendInput{To: "@bao", Sync: true})
				must(t, err)
				for _, made := range []sharing.SentCopy{page, sent} {
					if made.SyncPaused != c.paused || (made.Sync == sharingdomain.SyncAuto) == c.paused {
						t.Errorf("%s copy: sync %q, paused %v, want paused %v", made.Audience, made.Sync, made.SyncPaused, c.paused)
					}
				}
				p.publish(t, p.artifact)
				want := 2
				if c.paused {
					want = 0
				}
				wantSynced(t, p.svc, want, "a new version")
			})
		})
	}
}

// A suspended person who can edit comes back without being let in again, so
// they count.
func TestASuspendedEditorStillCounts(t *testing.T) {
	f := setup(t)
	h, err := f.Sharing.PublishHere(ctx, f.ana)
	must(t, err)
	must(t, f.Store.Sharing().SaveSharePerson(ctx, f.editor()))
	at := testkit.Start
	_, err = f.Store.Account().SetSuspended(ctx, f.chi, &at)
	must(t, err)
	page, err := f.Sharing.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID, Sync: true})
	must(t, err)
	if !page.SyncPaused {
		t.Error("the page is kept up to date, and nothing stops it when they are back")
	}
}

// An agent's `share --sync` publishes the version it opened and keeps nothing
// up to date, on a new link and on one from before, and hears why. It never
// turns a paused one on, also when nobody can edit any more.
func TestAnAgentKeepsNothingUpToDateWhileSomebodyCanEdit(t *testing.T) {
	for name, before := range map[string]bool{"a new link": false, "a link from before": true} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			_, svc, _ := f.publishing(t)
			share := func(when string) {
				t.Helper()
				out, err := svc.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{To: linkHost, Sync: true})
				must(t, err)
				if out.Status != sharingdomain.SharePublished || out.Sync || !strings.Contains(out.Note, "other people could edit") {
					t.Errorf("%s: the agent hears %+v", when, out)
				}
			}
			if before {
				_, err := svc.AgentShare(ctx, f.agent, f.artifact, toHost)
				must(t, err)
			}
			f.letIn(t, svc)
			share("somebody can edit")
			f.publish(t, f.artifact)
			wantSynced(t, svc, 0, "a version after the agent shared")
			f.wantPaused(t, svc, "the agent shared", 1)
			must(t, f.Store.Sharing().SetShareState(ctx, f.editor(), librarydomain.ShareRemoved))
			share("nobody can edit any more")
			f.wantPaused(t, svc, "the agent shared again", 2)
		})
	}
}

// A request the owner allows makes a paused copy too, and the agent hears so.
func TestAnAllowedShareStartsPaused(t *testing.T) {
	f := setup(t)
	f.letIn(t, f.Sharing)
	ask := sharing.AgentShareInput{ToPerson: "@bao", Sync: true}
	out, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, ask)
	must(t, err)
	_, err = f.Sharing.DecidePublish(ctx, f.ana, out.RequestID, sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 1})
	must(t, err)
	f.wantPaused(t, f.Sharing, "allowed", 1)
	state, err := f.Sharing.PublishRequestState(ctx, f.agent, out.RequestID)
	must(t, err)
	if !strings.Contains(state.Note, "other people could edit") {
		t.Errorf("the agent that waits hears %+v", state)
	}
	_, err = f.Sharing.AgentShare(ctx, f.agent, f.artifact, ask)
	if !kernel.Is(err, kernel.KindConflict) || !strings.Contains(err.Error(), "other people could edit") {
		t.Errorf("asked again: %v", err)
	}
}

// A page whose host answers late, or only when it is published again, is
// paused if somebody was let in meanwhile.
func TestAPageThatWasBeingMadeIsPaused(t *testing.T) {
	for _, old := range []bool{false, true} {
		t.Run(map[bool]string{false: "its host answers late", true: "its host keeps no ids"}[old], func(t *testing.T) {
			f, home, w, h := twoServers(t)
			w.old, w.arrived, w.hold = old, make(chan struct{}), make(chan struct{})
			type answer struct {
				page sharing.SentCopy
				err  error
			}
			made := make(chan answer, 1)
			go func() {
				c, err := home.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID, Sync: true})
				made <- answer{c, err}
			}()
			<-w.arrived
			err := home.LetIn(ctx, f.editor(), nil)
			close(w.hold)
			must(t, err)
			got := <-made
			must(t, got.err)
			if got.page.Sync != sharingdomain.SyncManual || !got.page.SyncPaused {
				t.Errorf("the answer: %+v", got.page)
			}
			f.wantPaused(t, home, "made meanwhile", 1)
		})
	}
	t.Run("its first answer was lost", func(t *testing.T) {
		f, home, w, h := twoServers(t)
		in := sharing.PublishInput{HostID: h.ID, Sync: true}
		w.lose = 1
		_, err := home.Publish(ctx, f.ana, f.artifact, in)
		wantKind(t, err, kernel.KindUnavailable, "the lost answer")
		f.letIn(t, home)
		must(t, f.Store.Sharing().SetShareState(ctx, f.editor(), librarydomain.ShareLeft))
		_, err = home.Publish(ctx, f.ana, f.artifact, in)
		must(t, err)
		f.wantPaused(t, home, "published again", 1)
	})
}

// The owner's press does not end a pause it could not know of. The next one does.
func TestAPressFromBeforeThePauseDoesNotEndIt(t *testing.T) {
	f, home, w, h := twoServers(t)
	c, err := home.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID})
	must(t, err)
	f.publish(t, f.artifact) // so the press updates the page first
	w.beforeAnswer = func() { w.beforeAnswer = nil; f.letIn(t, home) }
	_, err = home.SetSync(ctx, f.ana, c.ID, true)
	wantKind(t, err, kernel.KindConflict, "pressed before somebody was let in")
	f.wantPaused(t, home, "after that press", 2)
	on, err := home.SetSync(ctx, f.ana, c.ID, true)
	must(t, err)
	if on.Sync != sharingdomain.SyncAuto || on.SyncPaused {
		t.Errorf("pressed again: %+v", on)
	}
}
