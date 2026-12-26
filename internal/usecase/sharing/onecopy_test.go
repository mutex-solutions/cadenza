package sharing_test

import (
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// hostSide is this server as a share host that another server sends to with
// Ana's key.
type hostSide struct {
	*fixture
	key *sharingdomain.HostKey
}

func newHostSide(t *testing.T) *hostSide {
	t.Helper()
	f := setup(t)
	return &hostSide{fixture: f, key: f.hostKey(t, f.ana)}
}

func (f *fixture) hostKey(t *testing.T, owner kernel.OwnerID) *sharingdomain.HostKey {
	t.Helper()
	out, err := f.Sharing.AddHostKey(ctx, owner, "Home")
	must(t, err)
	k, err := f.Sharing.AuthenticateHostKey(ctx, out.Key)
	must(t, err)
	return k
}

// receive takes one version of the other server's artifact t_1 for to, a
// minute after the last.
func (h *hostSide) receive(t *testing.T, to string, version int) sharing.IncomingCopyOutput {
	t.Helper()
	h.Clock.Advance(time.Minute)
	out, err := h.Sharing.Receive(ctx, h.key, h.copyOf(to, version))
	must(t, err)
	return out
}

func (h *hostSide) copyOf(to string, version int) sharing.IncomingCopy {
	in := incoming(sharingdomain.AudiencePerson, to, h.file)
	in.Content.Version, in.Origin.Version = version, version
	return in
}

func (h *hostSide) decide(t *testing.T, id, answer string) {
	t.Helper()
	_, err := h.Sharing.Decide(ctx, h.bao, id, answer)
	must(t, err)
}

// only checks Bao sees one copy, this one.
func (h *hostSide) only(t *testing.T, id, state, when string) {
	t.Helper()
	items := h.shared(t, h.bao)
	if len(items) != 1 || items[0].ID != id || items[0].State != state {
		t.Fatalf("%s: %+v, want only %s %s", when, items, id, state)
	}
}

// none checks Bao sees nothing.
func (h *hostSide) none(t *testing.T, when string) {
	t.Helper()
	if items := h.shared(t, h.bao); len(items) != 0 {
		t.Fatalf("%s: %+v shows", when, items)
	}
}

// held stores a request for Bao as an older server left it, a minute after
// the last, and heldBy one with any key and state.
func (h *hostSide) held(t *testing.T, artifact string, version int) string {
	t.Helper()
	return h.heldBy(t, h.key, artifact, version, sharingdomain.ShareRequest)
}

func (h *hostSide) heldBy(t *testing.T, k *sharingdomain.HostKey, artifact string, version int, state string) string {
	t.Helper()
	h.Clock.Advance(time.Minute)
	now, r := h.Clock.Now(), h.Store.Sharing()
	in := h.copyOf("@bao", version)
	in.Origin.ArtifactID = artifact
	c, err := sharing.NewCopy(k.Owner, in.Audience, in.Content, in.Origin, now)
	must(t, err)
	c.KeyID = k.ID
	must(t, r.CreateCopy(ctx, c))
	must(t, r.CreateRecipient(ctx, &sharingdomain.Recipient{CopyID: c.ID, Person: h.bao, State: state, CreatedAt: now, UpdatedAt: now}))
	return c.ID
}

func (h *hostSide) takenBack(t *testing.T) []string {
	t.Helper()
	evs, err := h.Store.Events().ListEvents(ctx, h.bao, 0, 100)
	must(t, err)
	var refs []string
	for _, e := range evs {
		if e.Kind == sharingdomain.EventCopyTakenBack {
			refs = append(refs, e.RefID)
		}
	}
	return refs
}

func (h *hostSide) email(t *testing.T, who kernel.OwnerID) string {
	t.Helper()
	a, err := h.Accounts.Get(ctx, who)
	must(t, err)
	return a.Email
}

// A handle and an email that are one person give them one copy, the latest.
// The sender is answered as for two people: a copy and a link of its own for
// each, which it can update and take back.
func TestOneCopyPerPersonThroughAShareHost(t *testing.T) {
	h := newHostSide(t)
	first := h.receive(t, "@bao", 1)
	h.decide(t, first.ID, sharingdomain.ShareAcceptOnce)
	second := h.receive(t, h.email(t, h.bao), 2)
	stranger := h.receive(t, h.email(t, h.chi), 2)
	if second.ID == first.ID || second.Link == first.Link || second.State != sharingdomain.CopyInvited || second.State != stranger.State {
		t.Fatalf("the sender can tell: %+v then %+v, someone else %+v", first, second, stranger)
	}
	h.only(t, second.ID, sharingdomain.ShareAccepted, "sent twice")

	h.Clock.Advance(time.Minute)
	up, err := h.Sharing.ReceiveUpdate(ctx, h.key, first.ID, h.copyOf("@bao", 3))
	must(t, err)
	if up.ID != first.ID || up.Link != first.Link || up.State != first.State {
		t.Fatalf("the sender can tell from an update: %+v", up)
	}
	h.only(t, first.ID, sharingdomain.ShareAccepted, "the first updated")
	got, err := h.Sharing.SharedCopy(ctx, h.bao, first.ID)
	must(t, err)
	if got.Content.Version != 3 {
		t.Fatalf("version %d, want the latest", got.Content.Version)
	}

	must(t, h.Sharing.ReceiveRemove(ctx, h.key, first.ID))
	h.only(t, second.ID, sharingdomain.ShareAccepted, "the first taken back")
	must(t, h.Sharing.ReceiveRemove(ctx, h.key, second.ID))
	if left := h.shared(t, h.bao); len(left) != 0 {
		t.Fatalf("both taken back: %+v", left)
	}
	if got := h.takenBack(t); len(got) != 2 {
		t.Fatalf("taken back events %v, want one for each copy", got)
	}
}

// Two requests for one original are one request, the first that came. An
// answer to it answers both, and nothing the sender does with either brings
// back what was declined: not an update, not taking one back, not another
// send. Only when both are gone can it be asked again, as with one address.
func TestADeclineHoldsForEveryCopy(t *testing.T) {
	h := newHostSide(t)
	first := h.receive(t, "@bao", 1)
	second := h.receive(t, h.email(t, h.bao), 2)
	h.only(t, first.ID, sharingdomain.ShareRequest, "two requests")
	_, err := h.Sharing.SharedCopy(ctx, h.bao, first.ID)
	wantKind(t, err, kernel.KindForbidden, "opening a request")
	if msg := kernelFix(err); msg != "choose Accept this time or Always accept" {
		t.Fatalf("fix %q", msg)
	}

	h.decide(t, first.ID, sharingdomain.ShareDecline)
	h.none(t, "declined")
	_, err = h.Sharing.ReceiveUpdate(ctx, h.key, second.ID, h.copyOf("@bao", 3))
	must(t, err)
	h.none(t, "the other copy updated")
	must(t, h.Sharing.ReceiveRemove(ctx, h.key, first.ID))
	h.none(t, "the declined copy taken back")
	third := h.receive(t, "@bao", 4)
	h.none(t, "sent again to the first address")
	if third.State != first.State {
		t.Fatalf("the sender can tell: %+v", third)
	}
	must(t, h.Sharing.ReceiveRemove(ctx, h.key, second.ID))
	must(t, h.Sharing.ReceiveRemove(ctx, h.key, third.ID))
	if told := h.takenBack(t); len(told) != 0 {
		t.Fatalf("told about copies they declined: %v", told)
	}
	fourth := h.receive(t, "@bao", 4)
	h.only(t, fourth.ID, sharingdomain.ShareRequest, "sent again after every copy was taken back")
}

// Undo takes the answer back on every copy it was given to, one that came
// after the answer too.
func TestUndoHoldsForEveryCopy(t *testing.T) {
	for _, answer := range []string{sharingdomain.ShareDecline, sharingdomain.ShareAcceptOnce, sharingdomain.ShareBlock} {
		t.Run(answer, func(t *testing.T) {
			h := newHostSide(t)
			first := h.receive(t, "@bao", 1)
			second := h.receive(t, h.email(t, h.bao), 1)
			h.decide(t, first.ID, answer)
			h.receive(t, "@bao", 2)
			_, err := h.Sharing.Undo(ctx, h.bao, first.ID)
			must(t, err)
			h.only(t, first.ID, sharingdomain.ShareRequest, "undone")
			_, err = h.Sharing.SharedCopy(ctx, h.bao, second.ID)
			wantKind(t, err, kernel.KindForbidden, "the other copy after Undo")
		})
	}
}

// Blocking hides every copy, and what is sent, updated or taken back while
// the block stands shows nothing. Lifting it in Settings brings back none of
// them.
func TestABlockHoldsForEveryCopy(t *testing.T) {
	h := newHostSide(t)
	first := h.receive(t, "@bao", 1)
	second := h.receive(t, h.email(t, h.bao), 1)
	h.decide(t, first.ID, sharingdomain.ShareBlock)
	h.receive(t, h.email(t, h.bao), 2)
	_, err := h.Sharing.ReceiveUpdate(ctx, h.key, second.ID, h.copyOf("@bao", 3))
	must(t, err)
	must(t, h.Sharing.ReceiveRemove(ctx, h.key, first.ID))
	h.none(t, "blocked")
	must(t, h.Sharing.Block(ctx, h.bao, string(h.ana), false))
	h.none(t, "unblocked")
	again := h.receive(t, "@bao", 4)
	h.only(t, again.ID, sharingdomain.ShareRequest, "sent after the block was lifted")
}

// A copy taken back is gone at its own link and id, whatever other copy the
// person still has, and an update can't bring it back.
func TestATakenBackCopyStaysGone(t *testing.T) {
	h := newHostSide(t)
	first := h.receive(t, "@bao", 1)
	h.decide(t, first.ID, sharingdomain.ShareAcceptOnce)
	second := h.receive(t, h.email(t, h.bao), 2)
	must(t, h.Sharing.ReceiveRemove(ctx, h.key, second.ID))
	h.only(t, first.ID, sharingdomain.ShareAccepted, "the newer one taken back")
	got, err := h.Sharing.SharedCopy(ctx, h.bao, first.ID)
	must(t, err)
	if got.Content.Version != 1 {
		t.Fatalf("version %d of a copy taken back still shows", got.Content.Version)
	}
	_, err = h.Sharing.SharedCopy(ctx, h.bao, second.ID)
	wantKind(t, err, kernel.KindNotFound, "the copy taken back")
	_, err = h.Sharing.ReceiveUpdate(ctx, h.key, second.ID, h.copyOf("@bao", 3))
	wantKind(t, err, kernel.KindNotFound, "updating it")
	h.only(t, first.ID, sharingdomain.ShareAccepted, "after the refused update")
	if told := h.takenBack(t); len(told) != 1 || told[0] != second.ID {
		t.Fatalf("taken back events %v, want [%s]", told, second.ID)
	}
}

// Only the same key's copies of the same artifact count as one: another
// account can't take the place of what someone accepted.
func TestOnlyTheSameKeyReplacesACopy(t *testing.T) {
	h := newHostSide(t)
	first := h.receive(t, "@bao", 1)
	h.decide(t, first.ID, sharingdomain.ShareAcceptOnce)
	for _, owner := range []kernel.OwnerID{h.chi, h.ana} {
		in := h.copyOf("@bao", 2)
		in.Content.Post.Attachments = nil // the file is Ana's
		_, err := h.Sharing.Receive(ctx, h.hostKey(t, owner), in)
		must(t, err)
	}
	other := h.copyOf("@bao", 1)
	other.Origin.ArtifactID = "t_2"
	_, err := h.Sharing.Receive(ctx, h.key, other)
	must(t, err)
	accepted := 0
	items := h.shared(t, h.bao)
	for _, it := range items {
		if it.State == sharingdomain.ShareAccepted {
			accepted++
		}
	}
	if len(items) != 4 || accepted != 1 {
		t.Fatalf("shared %+v, want the accepted copy and three requests", items)
	}
}

// Each copy's link opens that copy, for its person once accepted and for the
// sender, and for nobody else.
func TestEachCopyKeepsItsLink(t *testing.T) {
	h := newHostSide(t)
	first := h.receive(t, "@bao", 1)
	second := h.receive(t, h.email(t, h.bao), 2)
	slug := func(o sharing.IncomingCopyOutput) string { _, s, _ := strings.Cut(o.Link, "/s/"); return s }
	for _, o := range []sharing.IncomingCopyOutput{first, second} {
		req, err := h.Sharing.PersonRequest(ctx, h.bao, slug(o))
		must(t, err)
		if req.ID != o.ID {
			t.Fatalf("request %+v, want %s", req, o.ID)
		}
		_, err = h.Sharing.PersonCopy(ctx, h.bao, slug(o))
		wantKind(t, err, kernel.KindNotFound, "before accepting")
	}
	h.decide(t, second.ID, sharingdomain.ShareAcceptOnce)
	for _, o := range []sharing.IncomingCopyOutput{first, second} {
		for _, who := range []kernel.OwnerID{h.bao, h.ana} {
			c, err := h.Sharing.PersonCopy(ctx, who, slug(o))
			must(t, err)
			if c.ID != o.ID {
				t.Fatalf("copy %s, want %s", c.ID, o.ID)
			}
		}
		_, err := h.Sharing.PersonCopy(ctx, h.chi, slug(o))
		wantKind(t, err, kernel.KindNotFound, "someone else")
	}
	must(t, h.Sharing.ReceiveRemove(ctx, h.key, first.ID))
	_, err := h.Sharing.PersonCopy(ctx, h.bao, slug(first))
	wantKind(t, err, kernel.KindNotFound, "a copy taken back")
}

// A request card someone has open keeps its id when another copy is sent or
// updated, and an answer to the other copy's id counts for it too.
func TestARequestKeepsItsID(t *testing.T) {
	h := newHostSide(t)
	first := h.receive(t, "@bao", 1)
	second := h.receive(t, h.email(t, h.bao), 2)
	h.only(t, first.ID, sharingdomain.ShareRequest, "another copy sent")
	for _, id := range []string{second.ID, first.ID} {
		_, err := h.Sharing.ReceiveUpdate(ctx, h.key, id, h.copyOf("@bao", 3))
		must(t, err)
		h.only(t, first.ID, sharingdomain.ShareRequest, "a copy updated")
	}
	_, err := h.Sharing.SharedTitle(ctx, h.bao, second.ID)
	must(t, err)
	h.decide(t, second.ID, sharingdomain.ShareDecline)
	h.none(t, "the other id declined")
}

// Rows from before one answer covered every copy still show as one.
func TestOlderCopiesShowAsOne(t *testing.T) {
	h := newHostSide(t)
	first := h.held(t, "t_1", 1)
	h.held(t, "t_1", 2)
	h.only(t, first, sharingdomain.ShareRequest, "two old requests")
}

// The row for an original is chosen before the list is cut to its longest,
// so a full list loses the oldest row and never one it chose.
func TestAFullListKeepsOneRowPerOriginal(t *testing.T) {
	h := newHostSide(t)
	first := h.held(t, "t_1", 1)
	for range 999 {
		h.held(t, kernel.NewID("t"), 1)
	}
	h.Clock.Advance(time.Hour) // past the hourly limit on sends
	second := h.receive(t, h.email(t, h.bao), 2)
	for _, id := range []string{first, second.ID} {
		_, err := h.Sharing.ReceiveUpdate(ctx, h.key, id, h.copyOf("@bao", 3))
		must(t, err)
		rows := h.shared(t, h.bao)
		if len(rows) != 1000 || rows[len(rows)-1].ID != first {
			t.Fatalf("%d rows, want 1000 with %s", len(rows), first)
		}
	}
}

// What a list leaves out never takes the place of what it shows: answered
// copies, and those of a suspended sender.
func TestHiddenCopiesTakeNoPlaceInTheList(t *testing.T) {
	h := newHostSide(t)
	oldest := h.held(t, "t_1", 1)
	chis := h.hostKey(t, h.chi)
	for i := range 1000 {
		h.heldBy(t, chis, kernel.NewID("t"), 1, sharingdomain.ShareRequest)
		if i%2 == 0 {
			h.heldBy(t, h.key, kernel.NewID("t"), 1, sharingdomain.ShareDeclined)
		}
	}
	must(t, h.Accounts.Suspend(ctx, h.ana, h.chi, account.SuspendInput{Suspended: true, Reason: "spam"}))
	h.only(t, oldest, sharingdomain.ShareRequest, "a thousand hidden rows")
}

// A copy sent through a share host and taken back tells the person who had
// accepted it, and no one whose request was still waiting.
func TestTakingBackThroughAShareHostTellsTheRecipient(t *testing.T) {
	h := newHostSide(t)
	waiting := h.receive(t, "@bao", 1)
	must(t, h.Sharing.ReceiveRemove(ctx, h.key, waiting.ID))
	if got := h.takenBack(t); len(got) != 0 {
		t.Fatalf("told about a request: %v", got)
	}
	sent := h.receive(t, "@bao", 1)
	h.decide(t, sent.ID, sharingdomain.ShareAcceptOnce)
	must(t, h.Sharing.ReceiveRemove(ctx, h.key, sent.ID))
	if got := h.takenBack(t); len(got) != 1 || got[0] != sent.ID {
		t.Fatalf("taken back events %v, want [%s]", got, sent.ID)
	}
}

// A copy this server holds is taken back the same way when the source it
// went through is gone.
func TestTakingBackAfterTheSourceWasRemovedTellsTheRecipient(t *testing.T) {
	f := setup(t)
	h, err := f.Sharing.PublishHere(ctx, f.ana)
	must(t, err)
	c, err := f.Sharing.Send(ctx, f.ana, f.artifact, sharing.SendInput{To: "@bao", HostID: h.ID})
	must(t, err)
	_, err = f.Sharing.Decide(ctx, f.bao, f.shared(t, f.bao)[0].ID, sharingdomain.ShareAcceptOnce)
	must(t, err)
	must(t, f.Sharing.RemoveHost(ctx, f.ana, h.ID))
	must(t, f.Sharing.RemoveCopy(ctx, f.ana, c.ID))
	if !hasEvent(t, f, f.bao, sharingdomain.EventCopyTakenBack) {
		t.Fatal("the person isn't told the copy was taken back")
	}
}

// Deleting an original leaves its copies listed with their source, where
// they can still be removed, after its content is gone too.
func TestCopiesOutliveTheirOriginalAndCanBeRemoved(t *testing.T) {
	f := setup(t)
	c, h, slug := f.link(t)
	must(t, f.Library.Delete(ctx, f.ana, f.artifact))
	f.Clock.Advance(library.DeleteGrace + time.Hour)
	_, err := f.Library.Sweep(ctx)
	must(t, err)
	list, err := f.Sharing.Hosts(ctx, f.ana)
	must(t, err)
	if len(list.Hosts) != 1 || list.Hosts[0].ID != h.ID || len(list.Hosts[0].Copies) != 1 || list.Hosts[0].Copies[0].ID != c.ID {
		t.Fatalf("hosts %+v", list.Hosts)
	}
	must(t, f.Sharing.RemoveCopy(ctx, f.ana, c.ID))
	_, err = f.Sharing.PublicCopy(ctx, slug)
	wantKind(t, err, kernel.KindNotFound, "a removed page")
}

// Someone who collected an invite and accepted it is told when the copy is
// taken back, as anyone who had an account already.
func TestTakingBackAClaimedInviteTellsTheRecipient(t *testing.T) {
	f := setup(t)
	sent := f.send(t, "new@acme.dev")
	dan, _ := f.Member(t, "new@acme.dev", account.RoleMember)
	got, err := f.Sharing.ClaimInvite(ctx, dan, tokenIn(t, f.Mail.Last().Text))
	must(t, err)
	_, err = f.Sharing.Decide(ctx, dan, got.Items[0].ID, sharingdomain.ShareAcceptOnce)
	must(t, err)
	must(t, f.Sharing.RemoveCopy(ctx, f.ana, sent.ID))
	if !hasEvent(t, f, dan, sharingdomain.EventCopyTakenBack) {
		t.Fatal("the person isn't told the copy was taken back")
	}
}

// An invite collected late brings an older copy than the one the person was
// sent since: they keep the one they have, accepted or not.
func TestAnInviteDoesNotBringBackAnOlderCopy(t *testing.T) {
	h := newHostSide(t)
	h.receive(t, "new@acme.dev", 1)
	h.Sharing.FinishMail()
	token := tokenIn(t, h.Mail.Last().Text)
	dan, _ := h.Member(t, "new@acme.dev", account.RoleMember)
	h.Handle(t, dan, "dan")
	newer := h.receive(t, "@dan", 2)
	h.Clock.Advance(time.Minute)
	got, err := h.Sharing.ClaimInvite(ctx, dan, token)
	must(t, err)
	if len(got.Items) != 1 || got.Items[0].ID != newer.ID {
		t.Fatalf("claimed %+v, want only %s", got.Items, newer.ID)
	}
}
