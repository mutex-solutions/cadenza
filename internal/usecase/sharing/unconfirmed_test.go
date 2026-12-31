package sharing_test

import (
	"context"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// A copy whose answer was lost on the way back: the sender lists it, takes
// it up again and can remove it.

// across carries a sender's calls to a real receiving server, and can lose
// answers, refuse, hold a call or behave like a server that keeps no ids.
type across struct {
	to      *sharing.Service
	old     bool  // a server from before ids were kept
	noPages bool  // a server from before pages had an end and a switch
	loseSet bool  // the next answer to setting a page is lost
	lose    int   // answers to Create that get lost
	deny    error // what Create answers instead of taking the copy
	away    bool  // Remove and Can can't reach the receiver

	mu      sync.Mutex
	made    map[string]bool // the ids of the copies the receiver answered with
	sentIDs []string        // the sender's id in each Create, "" for none
	keys    []string        // the key of each Create
	pushes  int             // calls to Update
	uploads int             // calls to Upload
	// beforeAnswer runs in each Upload, if set.
	beforeAnswer func()
	arrived      chan struct{} // closed when the first Create arrives, if set
	hold         chan struct{} // the first Create waits here
	held         atomic.Bool
}

func (a *across) Upload(_ context.Context, _ sharing.Conn, files []sharing.FileSource) (bool, error) {
	a.mu.Lock()
	a.uploads++
	a.mu.Unlock()
	if a.beforeAnswer != nil {
		a.beforeAnswer()
	}
	if a.old && len(files) == 0 {
		return false, kernel.Invalid("send 1 to 100 files, got 0")
	}
	return !a.old, nil // the files are in the storage both servers of a test share
}

func (a *across) Create(ctx context.Context, c sharing.Conn, in sharing.IncomingCopy) (sharing.IncomingCopyOutput, error) {
	a.mu.Lock()
	a.sentIDs, a.keys = append(a.sentIDs, in.ID), append(a.keys, c.Key)
	a.mu.Unlock()
	if a.arrived != nil {
		if a.held.CompareAndSwap(false, true) {
			close(a.arrived)
			<-a.hold
		}
	}
	if ctx.Err() != nil {
		return sharing.IncomingCopyOutput{}, kernel.Unavailable("can't reach the source: %v", ctx.Err())
	}
	if a.deny != nil {
		return sharing.IncomingCopyOutput{}, a.deny
	}
	k, err := a.to.AuthenticateHostKey(ctx, c.Key)
	if err != nil {
		return sharing.IncomingCopyOutput{}, err
	}
	if a.old {
		in.ID = ""
	}
	out, err := a.to.Receive(ctx, k, in)
	if err != nil {
		return out, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.made == nil {
		a.made = map[string]bool{}
	}
	a.made[out.ID] = true
	if a.lose > 0 {
		a.lose--
		return sharing.IncomingCopyOutput{}, kernel.Unavailable("can't reach the source: the answer was lost")
	}
	return out, nil
}

func (a *across) Update(ctx context.Context, c sharing.Conn, id string, in sharing.IncomingCopy) (sharing.IncomingCopyOutput, error) {
	a.mu.Lock()
	a.pushes++
	a.mu.Unlock()
	k, err := a.to.AuthenticateHostKey(ctx, c.Key)
	if err != nil {
		return sharing.IncomingCopyOutput{}, err
	}
	return a.to.ReceiveUpdate(ctx, k, id, in)
}

func (a *across) Can(ctx context.Context, _ sharing.Conn) (sharing.ShareHostCan, error) {
	if a.away {
		return sharing.ShareHostCan{}, kernel.Unavailable("can't reach the source")
	}
	in, err := a.to.IncomingUpload(ctx, &sharingdomain.HostKey{}, nil)
	if err != nil || a.noPages {
		return sharing.ShareHostCan{}, err
	}
	return in.Can, nil
}

func (a *across) TellPage(ctx context.Context, c sharing.Conn, id string, in sharing.PageTellInput) (sharing.PageTold, error) {
	k, err := a.to.AuthenticateHostKey(ctx, c.Key)
	if err != nil {
		return sharing.PageTold{}, err
	}
	return a.to.ReceiveTell(ctx, k, id, in)
}

func (a *across) SetPage(ctx context.Context, c sharing.Conn, id string, in sharing.IncomingCopySet) (sharing.IncomingCopyOutput, error) {
	if a.away {
		return sharing.IncomingCopyOutput{}, kernel.Unavailable("can't reach the source")
	}
	if a.noPages {
		return sharing.IncomingCopyOutput{}, kernel.NotFound("no page settings")
	}
	k, err := a.to.AuthenticateHostKey(ctx, c.Key)
	if err != nil {
		return sharing.IncomingCopyOutput{}, err
	}
	out, err := a.to.ReceiveSet(ctx, k, id, in)
	if a.loseSet && err == nil {
		a.loseSet = false
		return sharing.IncomingCopyOutput{}, kernel.Unavailable("no answer")
	}
	return out, err
}

func (a *across) Remove(ctx context.Context, c sharing.Conn, id string) error {
	if a.away {
		return kernel.Unavailable("can't reach the source")
	}
	k, err := a.to.AuthenticateHostKey(ctx, c.Key)
	if err != nil {
		return err
	}
	return a.to.ReceiveRemove(ctx, k, id)
}

// twoServers is the fixture's Public server as the one that holds copies,
// and home: Ana's own server, which sends to it over w.
func twoServers(t *testing.T) (f *fixture, home *sharing.Service, w *across, host sharing.ShareHost) {
	t.Helper()
	f = setup(t)
	w = &across{to: f.Sharing}
	home = f.homeAt(w, f.Clock)
	key, err := f.Sharing.AddHostKey(ctx, f.ana, "Home")
	must(t, err)
	host, err = home.AddHost(ctx, f.ana, sharing.ShareHostInput{Name: "Team", URL: teamURL, Key: key.Key})
	must(t, err)
	host, err = home.SetHost(ctx, f.ana, host.ID, sharing.ShareHostSettings{Publishes: new(true)})
	must(t, err)
	return f, home, w, host
}

// homeAt is Ana's own server, with a clock of its own.
func (f *fixture) homeAt(w *across, clock kernel.Clock) *sharing.Service {
	return sharing.NewService(sharing.Deps{Store: f.Store.Sharing(), Artifacts: f.Library, Files: f.Files, Remote: w,
		Renderer: testkit.Markdown{}, Mailer: f.Mail, Accounts: f.Accounts, Clock: clock, Publisher: f.Bus,
		BaseURL: "https://home.test", AllowLoopback: true})
}

func copiesOf(t *testing.T, svc *sharing.Service, f *fixture) []sharing.SentCopy {
	t.Helper()
	list, err := svc.Copies(ctx, f.ana, f.artifact)
	must(t, err)
	return list.Copies
}

func (f *fixture) pageUp(link string) bool {
	_, slug, _ := strings.Cut(link, "/p/")
	_, err := f.Sharing.PublicCopy(ctx, slug)
	return err == nil
}

func TestPublishWhoseAnswerWasLostIsListedAndFinishedByPublishingAgain(t *testing.T) {
	f, home, w, host := twoServers(t)
	w.lose = 1
	_, err := home.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host.ID})
	wantKind(t, err, kernel.KindUnavailable, "a publish whose answer was lost")
	list := copiesOf(t, home, f)
	if len(list) != 1 || list[0].State != sharingdomain.CopyUnconfirmed || list[0].Link != "" {
		t.Fatalf("after the lost answer the sender lists %+v, want one copy that is not confirmed", list)
	}
	again, err := home.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host.ID})
	must(t, err)
	list = copiesOf(t, home, f)
	if len(list) != 1 || list[0].ID != again.ID || list[0].State != sharingdomain.CopyPublic || !f.pageUp(again.Link) {
		t.Fatalf("after publishing again the sender lists %+v", list)
	}
	if len(w.made) != 1 {
		t.Fatalf("the source holds %d pages, want the one the sender lists", len(w.made))
	}
	must(t, home.RemoveCopy(ctx, f.ana, again.ID))
	if f.pageUp(again.Link) {
		t.Fatal("the page is still up after its only link was removed")
	}
}

func TestRemovingACopyThatWasNeverConfirmedTakesThePageDown(t *testing.T) {
	f, home, w, host := twoServers(t)
	w.lose = 1
	_, err := home.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host.ID})
	wantKind(t, err, kernel.KindUnavailable, "a publish whose answer was lost")
	var held string
	for id := range w.made {
		held = id
	}
	c, err := f.Store.Sharing().GetCopy(ctx, held)
	must(t, err)
	if !f.pageUp("/p/" + c.Slug) {
		t.Fatal("the page did not arrive")
	}
	n, err := home.DeleteWithCopies(ctx, f.ana, f.artifact)
	must(t, err)
	if n != 1 || f.pageUp("/p/"+c.Slug) {
		t.Fatalf("delete with copies removed %d, page up %v", n, f.pageUp("/p/"+c.Slug))
	}
}

// The request never arrived at all: removing finds nothing there, which
// settles it too.
func TestRemovingACopyThatNeverArrived(t *testing.T) {
	f, home, w, host := twoServers(t)
	w.deny = kernel.Unavailable("can't reach the source")
	_, err := home.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host.ID})
	wantKind(t, err, kernel.KindUnavailable, "a publish that never arrived")
	list := copiesOf(t, home, f)
	if len(list) != 1 || list[0].State != sharingdomain.CopyUnconfirmed {
		t.Fatalf("listed %+v", list)
	}
	_, err = home.UpdateCopy(ctx, f.ana, list[0].ID)
	wantKind(t, err, kernel.KindConflict, "updating a copy that was never confirmed")
	must(t, home.RemoveCopy(ctx, f.ana, list[0].ID))
	if list = copiesOf(t, home, f); list[0].State != sharingdomain.CopyRemoved {
		t.Fatalf("after remove: %+v", list)
	}
}

func TestACopyTheSourceRefusedIsNotListed(t *testing.T) {
	f, home, w, host := twoServers(t)
	w.deny = kernel.Forbidden("the source says: no")
	_, err := home.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host.ID})
	wantKind(t, err, kernel.KindForbidden, "a refused publish")
	if list := copiesOf(t, home, f); len(list) != 0 {
		t.Fatalf("a refused copy is listed: %+v", list)
	}
}

// The person really has the copy, so taking it back must reach it.
func TestSendWhoseAnswerWasLostCanBeTakenBack(t *testing.T) {
	f, home, w, host := twoServers(t)
	w.lose = 1
	in := sharing.SendInput{To: "@bao", HostID: host.ID}
	_, err := home.Send(ctx, f.ana, f.artifact, in)
	wantKind(t, err, kernel.KindUnavailable, "a send whose answer was lost")
	sent, err := home.Send(ctx, f.ana, f.artifact, in)
	must(t, err)
	if items := f.shared(t, f.bao); len(items) != 1 || len(w.made) != 1 {
		t.Fatalf("bao has %d requests from %d copies, want one of each", len(items), len(w.made))
	}
	if list := copiesOf(t, home, f); len(list) != 1 || list[0].ID != sent.ID {
		t.Fatalf("the sender lists %+v", list)
	}
	must(t, home.RemoveCopy(ctx, f.ana, sent.ID))
	if items := f.shared(t, f.bao); len(items) != 0 {
		t.Fatalf("bao still sees %d after it was taken back", len(items))
	}
}

func TestAllowedSendWhoseAnswerWasLostCanBeTakenBack(t *testing.T) {
	f, home, w, host := twoServers(t)
	out, err := home.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@bao", Host: host.ID})
	must(t, err)
	w.lose = 1
	_, err = home.DecidePublish(ctx, f.ana, out.RequestID, sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 0})
	wantKind(t, err, kernel.KindUnavailable, "an Allow whose answer was lost")
	_, err = home.DecidePublish(ctx, f.ana, out.RequestID, sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 0})
	must(t, err)
	list := copiesOf(t, home, f)
	if len(list) != 1 || len(w.made) != 1 {
		t.Fatalf("the sender lists %+v for %d copies there", list, len(w.made))
	}
	if len(w.sentIDs) != 2 || list[0].State != sharingdomain.CopySent || list[0].Link == "" {
		t.Fatalf("the second Allow asked the source %d times in all and left %+v, want 2 and a confirmed copy", len(w.sentIDs), list[0])
	}
	must(t, home.RemoveCopy(ctx, f.ana, list[0].ID))
	if items := f.shared(t, f.bao); len(items) != 0 {
		t.Fatalf("bao still sees %d after it was taken back", len(items))
	}
}

// A source from before ids were kept is asked as it always was.
func TestOlderSourceIsSentNoIDAndNothingIsRecordedFirst(t *testing.T) {
	f, home, w, host := twoServers(t)
	w.old, w.lose = true, 1
	_, err := home.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host.ID})
	wantKind(t, err, kernel.KindUnavailable, "a publish whose answer was lost")
	if list := copiesOf(t, home, f); len(list) != 0 {
		t.Fatalf("listed %+v for a source that can't settle it", list)
	}
	c, err := home.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host.ID})
	must(t, err)
	if c.State != sharingdomain.CopyPublic || !f.pageUp(c.Link) {
		t.Fatalf("published %+v", c)
	}
	if !slices.Equal(w.sentIDs, []string{"", ""}) {
		t.Fatalf("an older source was sent the ids %q", w.sentIDs)
	}
	// The same with no files, where an older source refuses the question.
	note, err := f.Library.Show(ctx, f.agent, library.ShowInput{Title: "Note", RetryID: kernel.NewID("r"),
		Attachments: []library.AttachmentInput{{Template: "note", Data: []byte(`{"body":"x"}`)}}})
	must(t, err)
	c, err = home.Publish(ctx, f.ana, note.ThreadID, sharing.PublishInput{HostID: host.ID})
	must(t, err)
	if !f.pageUp(c.Link) {
		t.Fatalf("published %+v", c)
	}
}

func TestReceiverAnswersARepeatedIDWithTheCopyItHas(t *testing.T) {
	f := setup(t)
	key, err := f.Sharing.AddHostKey(ctx, f.ana, "Home")
	must(t, err)
	k, err := f.Sharing.AuthenticateHostKey(ctx, key.Key)
	must(t, err)
	other, err := f.Sharing.AddHostKey(ctx, f.ana, "Work")
	must(t, err)
	k2, err := f.Sharing.AuthenticateHostKey(ctx, other.Key)
	must(t, err)
	in := sharing.IncomingCopy{ID: kernel.NewID("sc"), Audience: sharingdomain.AudiencePerson, To: "@bao",
		Content: sharing.CopyContent{Title: "Plan", Kind: "note", Version: 1},
		Origin:  sharing.CopyOrigin{Source: "https://home.test", ArtifactID: "t_1", Version: 1}}
	first, err := f.Sharing.Receive(ctx, k, in)
	must(t, err)
	in.Content.Title, in.Content.Version = "Plan B", 2
	again, err := f.Sharing.Receive(ctx, k, in)
	must(t, err)
	if again.ID != first.ID || again.Link != first.Link || again.State != first.State {
		t.Fatalf("the repeat answered %+v, the first %+v", again, first)
	}
	if items := f.shared(t, f.bao); len(items) != 1 {
		t.Fatalf("bao has %d requests, want one", len(items))
	}
	c, err := f.Store.Sharing().GetCopy(ctx, first.ID)
	must(t, err)
	if c.Content.Title != "Plan B" {
		t.Fatalf("the copy holds %q, want what was sent last", c.Content.Title)
	}
	must(t, f.Sharing.ReceiveRemove(ctx, k2, in.ID)) // nothing of this key: an answer, and nothing removed
	if items := f.shared(t, f.bao); len(items) != 1 {
		t.Fatal("one key removed another key's copy")
	}
	must(t, f.Sharing.ReceiveRemove(ctx, k, in.ID))
	if items := f.shared(t, f.bao); len(items) != 0 {
		t.Fatal("removing by the sender's id left the copy")
	}
	_, err = f.Sharing.Receive(ctx, k, in)
	wantKind(t, err, kernel.KindNotFound, "the id of a removed copy sent again")
	must(t, f.Sharing.ReceiveRemove(ctx, k, in.ID))
	in.ID = "c_" + strings.Repeat("a", 26)
	_, err = f.Sharing.Receive(ctx, k, in)
	wantKind(t, err, kernel.KindInvalid, "an id no server makes")
}

// A copy that was never confirmed is not pushed to: its source may not have it.
func TestKeepUpToDateLeavesACopyThatWasNeverConfirmed(t *testing.T) {
	f, home, w, host := twoServers(t)
	w.deny = kernel.Unavailable("can't reach the source")
	_, err := home.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host.ID, Sync: true})
	wantKind(t, err, kernel.KindUnavailable, "a publish that never arrived")
	f.publish(t, f.artifact)
	asked := w.uploads
	n, err := home.SyncDue(ctx)
	must(t, err)
	if n != 0 || w.uploads != asked || w.pushes != 0 {
		t.Fatalf("keep up to date pushed %d copies, with %d uploads and %d updates", n, w.uploads-asked, w.pushes)
	}
}

// Two sends of one artifact to one person at the same moment: the second is
// refused while the first is under way, so the person gets one copy.
func TestSecondSendAtTheSameMomentIsRefused(t *testing.T) {
	f, home, w, host := twoServers(t)
	w.old = true // nothing is recorded before the answer, as on a server that keeps no ids
	w.arrived, w.hold = make(chan struct{}), make(chan struct{})
	in := sharing.SendInput{To: "@bao", HostID: host.ID}
	first := make(chan error)
	go func() {
		_, err := home.Send(ctx, f.ana, f.artifact, in)
		first <- err
	}()
	<-w.arrived
	_, err := home.Send(ctx, f.ana, f.artifact, sharing.SendInput{To: "@BAO ", HostID: host.ID})
	close(w.hold)
	must(t, <-first)
	wantKind(t, err, kernel.KindConflict, "a second send while the first is under way")
	if !strings.Contains(err.Error(), "being sent right now") || len(w.made) != 1 {
		t.Fatalf("second send: %v, %d copies made", err, len(w.made))
	}
	_, err = home.Send(ctx, f.ana, f.artifact, in)
	wantKind(t, err, kernel.KindConflict, "a send to someone who has a copy")
}

// The source says an admin took the page down when the sender updates it,
// and the sender's list follows.
func TestUpdateLearnsThatThePageWasTakenDown(t *testing.T) {
	f, home, _, host := twoServers(t)
	down := false
	f.Sharing.UseTakedowns(func(string) bool { return down })
	c, err := home.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host.ID})
	must(t, err)
	for _, want := range []string{sharingdomain.CopyTakenDown, sharingdomain.CopyPublic} {
		down = want == sharingdomain.CopyTakenDown
		got, err := home.UpdateCopy(ctx, f.ana, c.ID)
		must(t, err)
		if list := copiesOf(t, home, f); got.State != want || list[0].State != want {
			t.Fatalf("after the update the copy is %q and listed %q, want %q", got.State, list[0].State, want)
		}
	}
}
