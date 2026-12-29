package sharing_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func (a *across) Readers(ctx context.Context, c sharing.Conn, id, after string) (sharing.CopyReaders, error) {
	k, err := a.to.AuthenticateHostKey(ctx, c.Key)
	if err != nil {
		return sharing.CopyReaders{}, err
	}
	return a.to.ReceiveReaders(ctx, k, id, after)
}

func (a *across) TakeOut(ctx context.Context, c sharing.Conn, id, person string) error {
	k, err := a.to.AuthenticateHostKey(ctx, c.Key)
	if err != nil {
		return err
	}
	return a.to.ReceiveTakeOut(ctx, k, id, person)
}

// link makes a copy by link of the artifact; an empty send id gets one.
func (p published) link(t *testing.T, in sharing.CopyLinkInput) sharing.SentCopy {
	t.Helper()
	in.HostID = p.host
	if in.SendID == "" {
		in.SendID = kernel.NewID("send")
	}
	c, err := p.svc.CopyLink(ctx, p.ana, p.artifact, in)
	must(t, err)
	return c
}

func (p published) accept(t *testing.T, who kernel.OwnerID, link string) sharing.SharedItem {
	t.Helper()
	it, err := p.Sharing.AcceptCopyLink(ctx, who, slugOf(link), "")
	must(t, err)
	return it
}

func (p published) refused(t *testing.T, who kernel.OwnerID, link string, k kernel.Kind, reason, what string) {
	t.Helper()
	_, err := p.Sharing.AcceptCopyLink(ctx, who, slugOf(link), "")
	if !kernel.Is(err, k) || reason != "" && !kernel.HasReason(err, reason) {
		t.Errorf("%s: %v, want %s %s", what, err, k, reason)
	}
}

// reads checks whether who can open the copy with this id, and at its page.
func (p published) reads(t *testing.T, who kernel.OwnerID, it sharing.SharedItem, want bool, what string) {
	t.Helper()
	_, err := p.Sharing.SharedCopy(ctx, who, it.ID)
	_, pageErr := p.Sharing.PersonCopy(ctx, who, slugOf(it.Link))
	if (err == nil) != want || (pageErr == nil) != want {
		t.Errorf("%s: opened with %v, its page with %v, want it open: %v", what, err, pageErr, want)
	}
}

func (p published) readers(t *testing.T, id string) []string {
	t.Helper()
	out, err := p.svc.CopyReaders(ctx, p.ana, id, "")
	must(t, err)
	names := make([]string, 0, len(out.People))
	for _, x := range out.People {
		names = append(names, x.Handle)
	}
	return names
}

func TestSeveralAccountsAcceptOneLink(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		c := p.link(t, sharing.CopyLinkInput{Name: " Team ", Version: 1})
		if c.Audience != sharingdomain.AudienceLink || c.State != sharingdomain.CopySent || c.Name != "Team" || !strings.Contains(c.Link, "/s/") {
			t.Fatalf("made: %+v", c)
		}
		bao := p.accept(t, p.bao, c.Link)
		p.Clock.Advance(time.Minute)
		chi := p.accept(t, p.chi, c.Link)
		if bao.State != sharingdomain.ShareAccepted || bao.Title == "" || bao.Link == c.Link || chi.ID != bao.ID {
			t.Errorf("accepted: %+v and %+v", bao, chi)
		}
		if again := p.accept(t, p.bao, c.Link); again != bao {
			t.Errorf("accepted again: %+v, first %+v", again, bao)
		}
		p.reads(t, p.bao, bao, true, "Bao")
		p.reads(t, p.chi, chi, true, "Chi")
		if got := p.shared(t, p.chi); len(got) != 1 || got[0].ID != chi.ID {
			t.Errorf("Shared with Chi: %+v", got)
		}
		if got := p.readers(t, c.ID); !slices.Equal(got, []string{"bao", "chi"}) {
			t.Errorf("accepted by %v, the first first", got)
		}
	})
}

func TestBeforeAcceptingALinkNamesTheSenderAndNoTitle(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		c := p.link(t, sharing.CopyLinkInput{})
		seen, _, err := p.Sharing.CopyInvitation(ctx, p.bao, slugOf(c.Link))
		must(t, err)
		if seen.Title != "" || seen.Link != "" || seen.From.Handle != "ana" {
			t.Errorf("before accepting Bao sees %+v, want who sent it and no title", seen)
		}
	})
}

func TestWhatIsNoLinkForSomebodyLetsThemInNowhere(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		c := p.link(t, sharing.CopyLinkInput{})
		bao := p.accept(t, p.bao, c.Link)
		p.refused(t, p.ana, c.Link, kernel.KindInvalid, "", "the owner at their own link")
		p.refused(t, p.bao, "/s/nowhere", kernel.KindNotFound, "", "an address that leads nowhere")
		p.refused(t, p.bao, bao.Link, kernel.KindNotFound, "", "the copy's own address, which is no link")
	})
}

func TestALinkForOnePersonLetsOnlyTheFirstIn(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		c := p.link(t, sharing.CopyLinkInput{OnePerson: true})
		bao := p.accept(t, p.bao, c.Link)
		p.accept(t, p.bao, c.Link)
		p.refused(t, p.chi, c.Link, kernel.KindConflict, kernel.ReasonUsed, "the second person")
		must(t, p.Sharing.RemoveShared(ctx, p.bao, bao.ID))
		p.refused(t, p.chi, c.Link, kernel.KindConflict, kernel.ReasonUsed, "the second person, once the first left")
		p.accept(t, p.bao, c.Link)
		out, err := p.svc.CopyReaders(ctx, p.ana, c.ID, "")
		must(t, err)
		if !out.OnePerson || !out.Used || len(out.People) != 1 {
			t.Errorf("status: %+v", out)
		}
		renewed, err := p.svc.RenewPage(ctx, p.ana, c.ID, c.Link)
		must(t, err)
		chi := p.accept(t, p.chi, renewed.Link)
		p.reads(t, p.chi, chi, true, "the one who came by the new link")
		p.reads(t, p.bao, bao, true, "the one from before")
	})
}

func TestTwoAtOnceOnALinkForOnePerson(t *testing.T) {
	f, home, w, h := twoServers(t)
	p := published{fixture: f, svc: home, host: h.ID, w: w}
	c := p.link(t, sharing.CopyLinkInput{OnePerson: true})
	var both sync.WaitGroup
	errs := make([]error, 2)
	for i, who := range []kernel.OwnerID{p.bao, p.chi} {
		both.Go(func() { _, errs[i] = p.Sharing.AcceptCopyLink(ctx, who, slugOf(c.Link), "") })
	}
	both.Wait()
	if (errs[0] == nil) == (errs[1] == nil) || !kernel.HasReason(errs[0], kernel.ReasonUsed) && !kernel.HasReason(errs[1], kernel.ReasonUsed) {
		t.Fatalf("two at once got %v and %v, want one in and one refused", errs[0], errs[1])
	}
	if got := p.readers(t, c.ID); len(got) != 1 {
		t.Errorf("accepted by %v", got)
	}
}

func TestResetLinkKeepsPeopleWhoAccepted(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		c := p.link(t, sharing.CopyLinkInput{})
		bao := p.accept(t, p.bao, c.Link)
		renewed, err := p.svc.RenewPage(ctx, p.ana, c.ID, c.Link)
		must(t, err)
		if renewed.Link == c.Link {
			t.Fatal("the link is the same")
		}
		if again, err := p.svc.RenewPage(ctx, p.ana, c.ID, c.Link); err != nil || again.Link != renewed.Link {
			t.Errorf("asked again: %+v %v, want the link it has now", again, err)
		}
		p.refused(t, p.chi, c.Link, kernel.KindNotFound, "", "the old link")
		p.reads(t, p.bao, bao, true, "Bao after a new link")
		if chi := p.accept(t, p.chi, renewed.Link); chi.ID != bao.ID || chi.Link != bao.Link {
			t.Errorf("by the new link: %+v, want the copy Bao has: %+v", chi, bao)
		}
	})
}

func TestALinkThatIsOffOrEndedLetsNobodyNewIn(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		c := p.link(t, sharing.CopyLinkInput{EndsAt: p.Clock.Now().Add(time.Hour).UnixMilli()})
		bao := p.accept(t, p.bao, c.Link)
		if off := p.set(t, c.ID, sharing.CopySetInput{On: new(false)}); !off.Off || off.Link != c.Link {
			t.Errorf("switched off: %+v", off)
		}
		p.refused(t, p.chi, c.Link, kernel.KindNotFound, kernel.ReasonOff, "a link that is off")
		p.reads(t, p.bao, bao, true, "Bao, with the link off")
		p.set(t, c.ID, sharing.CopySetInput{On: new(true)})
		p.Clock.Advance(time.Hour)
		p.refused(t, p.chi, c.Link, kernel.KindNotFound, kernel.ReasonOff, "a link that ended")
		p.reads(t, p.bao, bao, true, "Bao, after its end")
		p.set(t, c.ID, sharing.CopySetInput{EndsAt: new(int64(0))})
		p.accept(t, p.chi, c.Link)
	})
}

func TestTakingOneReaderOutIsForGood(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		c := p.link(t, sharing.CopyLinkInput{})
		bao, chi := p.accept(t, p.bao, c.Link), p.accept(t, p.chi, c.Link)
		must(t, p.svc.TakeOutReader(ctx, p.ana, c.ID, string(p.bao)))
		must(t, p.svc.TakeOutReader(ctx, p.ana, c.ID, string(p.bao)))
		p.reads(t, p.bao, bao, false, "Bao, taken out")
		p.reads(t, p.chi, chi, true, "Chi, who stays")
		if got := p.shared(t, p.bao); len(got) != 0 {
			t.Errorf("Shared with Bao: %+v", got)
		}
		if got := p.readers(t, c.ID); !slices.Equal(got, []string{"chi"}) {
			t.Errorf("accepted by %v", got)
		}
		if _, err := p.Sharing.Undo(ctx, p.bao, bao.ID); !kernel.Is(err, kernel.KindNotFound) {
			t.Errorf("Undo of what the sender did: %v", err)
		}
		must(t, p.Sharing.Block(ctx, p.bao, string(p.ana), true))
		must(t, p.Sharing.Block(ctx, p.bao, string(p.ana), false))
		p.reads(t, p.bao, bao, false, "Bao, after a block came and went")
		p.refused(t, p.bao, c.Link, kernel.KindNotFound, "", "the link, for who was taken out")
		_, _, err := p.Sharing.CopyInvitation(ctx, p.bao, slugOf(c.Link))
		wantKind(t, err, kernel.KindNotFound, "the link's page, for who was taken out")
		renewed, err := p.svc.RenewPage(ctx, p.ana, c.ID, "")
		must(t, err)
		p.refused(t, p.bao, renewed.Link, kernel.KindNotFound, "", "a new link, for who was taken out")
		wantKind(t, p.svc.TakeOutReader(ctx, p.ana, c.ID, "o_nobody"), kernel.KindNotFound, "taking out who never accepted")
		must(t, p.svc.RemoveCopy(ctx, p.ana, c.ID))
		p.reads(t, p.chi, chi, false, "Chi, after the copy was taken back")
		p.refused(t, p.chi, renewed.Link, kernel.KindNotFound, "", "the link of a copy that was taken back")
	})
}

func TestTheSameSendIDIsTheSameLink(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		c := p.link(t, sharing.CopyLinkInput{SendID: "press-0001"})
		if again := p.link(t, sharing.CopyLinkInput{SendID: "press-0001"}); again.ID != c.ID || again.Link != c.Link {
			t.Errorf("pressed once, asked twice: %+v and %+v", c, again)
		}
		if other := p.link(t, sharing.CopyLinkInput{SendID: "press-0002"}); other.ID == c.ID || other.Link == c.Link {
			t.Errorf("another press made the same link: %+v", other)
		}
		if n := len(copiesOf(t, p.svc, p.fixture)); n != 2 {
			t.Errorf("%d links listed, want 2", n)
		}
		_, err := p.svc.CopyLink(ctx, p.ana, p.artifact, sharing.CopyLinkInput{HostID: p.host})
		wantKind(t, err, kernel.KindInvalid, "a link without a send id")
	})
}

func TestALinkWhoseAnswerWasLostIsFinishedByAskingAgain(t *testing.T) {
	f, home, w, h := twoServers(t)
	p := published{fixture: f, svc: home, host: h.ID, w: w}
	w.lose = 1
	in := sharing.CopyLinkInput{HostID: h.ID, SendID: "press-0001", OnePerson: true}
	_, err := home.CopyLink(ctx, f.ana, f.artifact, in)
	wantKind(t, err, kernel.KindUnavailable, "a link whose answer was lost")
	c := p.link(t, in)
	if len(w.made) != 1 || len(copiesOf(t, home, f)) != 1 {
		t.Fatalf("the host holds %d copies, the sender lists %d, want 1 and 1", len(w.made), len(copiesOf(t, home, f)))
	}
	p.accept(t, p.bao, c.Link)
	p.refused(t, p.chi, c.Link, kernel.KindConflict, kernel.ReasonUsed, "the second person")
}

func TestAnOldHostIsRefusedBeforeAnythingIsMade(t *testing.T) {
	f, home, w, h := twoServers(t)
	w.noPages = true
	_, err := home.CopyLink(ctx, f.ana, f.artifact, sharing.CopyLinkInput{HostID: h.ID, SendID: "press-0001"})
	if !kernel.Is(err, kernel.KindConflict) || !kernel.HasReason(err, kernel.ReasonOldHost) {
		t.Fatalf("an old host: %v", err)
	}
	if w.uploads != 0 || len(w.sentIDs) != 0 || len(copiesOf(t, home, f)) != 0 {
		t.Errorf("made before the refusal: %d uploads, %d copies there, %d listed here", w.uploads, len(w.sentIDs), len(copiesOf(t, home, f)))
	}
}

func TestOnlyTheKeyThatMadeACopySeesAndChangesIt(t *testing.T) {
	f, home, w, h := twoServers(t)
	p := published{fixture: f, svc: home, host: h.ID, w: w}
	c := p.link(t, sharing.CopyLinkInput{})
	it := p.accept(t, p.bao, c.Link)
	other, err := f.Sharing.AddHostKey(ctx, f.ana, "Another server of Ana's")
	must(t, err)
	k, err := f.Sharing.AuthenticateHostKey(ctx, other.Key)
	must(t, err)
	_, err = f.Sharing.ReceiveReaders(ctx, k, it.ID, "")
	wantKind(t, err, kernel.KindNotFound, "who accepted, asked with another key")
	wantKind(t, f.Sharing.ReceiveTakeOut(ctx, k, it.ID, string(p.bao)), kernel.KindNotFound, "taking out with another key")
	_, err = f.Sharing.ReceiveSet(ctx, k, it.ID, sharing.IncomingCopySet{On: new(false)})
	wantKind(t, err, kernel.KindNotFound, "switching off with another key")
	_, err = home.CopyReaders(ctx, p.bao, c.ID, "")
	wantKind(t, err, kernel.KindNotFound, "who accepted, asked by a reader")
	p.reads(t, p.bao, it, true, "Bao")
}

func TestWhoAcceptedNamesNoEmailAndTellsNoRemoval(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		c := p.link(t, sharing.CopyLinkInput{})
		it := p.accept(t, p.bao, c.Link)
		must(t, p.Sharing.RemoveShared(ctx, p.bao, it.ID))
		out, err := p.svc.CopyReaders(ctx, p.ana, c.ID, "")
		must(t, err)
		if len(out.People) != 1 || out.People[0].ID != string(p.bao) || out.People[0].AcceptedAt == 0 {
			t.Errorf("status after Bao took it out: %+v", out)
		}
		if b, err := json.Marshal(out); err != nil || strings.Contains(string(b), "example.com") {
			t.Errorf("status names an email: %s %v", b, err)
		}
		_, err = p.svc.CopyReaders(ctx, p.ana, c.ID, "not-a-cursor")
		wantKind(t, err, kernel.KindInvalid, "a cursor nobody gave")
		page := p.make(t, sharing.PublishInput{})
		_, err = p.svc.CopyReaders(ctx, p.ana, page.ID, "")
		wantKind(t, err, kernel.KindInvalid, "who accepted a public page")
	})
}

func TestABlockShutsTheLinkBothWays(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		c := p.link(t, sharing.CopyLinkInput{})
		must(t, p.Sharing.Block(ctx, p.bao, string(p.ana), true))
		p.refused(t, p.bao, c.Link, kernel.KindNotFound, "", "who blocked the sender")
		must(t, p.Sharing.Block(ctx, p.ana, string(p.chi), true))
		p.refused(t, p.chi, c.Link, kernel.KindNotFound, "", "whom the sender blocked")
	})
}

func TestATakedownOutlivesANewLink(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		c := p.link(t, sharing.CopyLinkInput{})
		it := p.accept(t, p.bao, c.Link)
		shown, err := p.Sharing.CheckReportTarget(ctx, "/s/"+slugOf(c.Link))
		must(t, err)
		if shown.Path != "/s/"+slugOf(it.Link) || shown.Title != "" {
			t.Fatalf("a report about the link is kept as %+v, want the copy's own address and no title", shown)
		}
		down := func(link string) bool { return strings.HasSuffix(link, shown.Path) }
		p.Sharing.UseTakedowns(down)
		p.reads(t, p.bao, it, false, "Bao, once it was taken down")
		p.refused(t, p.chi, c.Link, kernel.KindNotFound, "", "the link of a copy that was taken down")
		_, err = p.svc.RenewPage(ctx, p.ana, c.ID, c.Link)
		wantKind(t, err, kernel.KindConflict, "a new link for a copy that was taken down")
		out, err := p.svc.CopyReaders(ctx, p.ana, c.ID, "")
		must(t, err)
		if out.State != sharingdomain.CopyTakenDown || copiesOf(t, p.svc, p.fixture)[0].State != sharingdomain.CopyTakenDown {
			t.Errorf("status %+v, listed %+v", out, copiesOf(t, p.svc, p.fixture)[0])
		}
		p.Sharing.UseTakedowns(func(string) bool { return false })
		if got := copiesOf(t, p.svc, p.fixture)[0].State; got != sharingdomain.CopySent {
			t.Errorf("restored, it is listed as %s", got)
		}
	})
}

func TestACopyByLinkStaysAtItsVersion(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		c := p.link(t, sharing.CopyLinkInput{})
		it := p.accept(t, p.bao, c.Link)
		p.publish(t, p.artifact)
		got, err := p.Sharing.SharedCopy(ctx, p.bao, it.ID)
		must(t, err)
		if got.Item.Version != 1 || copiesOf(t, p.svc, p.fixture)[0].Behind != 1 {
			t.Errorf("Bao has version %d, want 1", got.Item.Version)
		}
		_, err = p.svc.SetSync(ctx, p.ana, c.ID, true)
		wantKind(t, err, kernel.KindInvalid, "Keep up to date on a copy by link")
		_, err = p.svc.TellPage(ctx, p.ana, c.ID, sharing.PageTellInput{To: "@chi"})
		wantKind(t, err, kernel.KindInvalid, "telling people about a copy by link")
		_, err = p.svc.UpdateCopy(ctx, p.ana, c.ID)
		must(t, err)
		if got, err = p.Sharing.SharedCopy(ctx, p.bao, it.ID); err != nil || got.Item.Version != 2 {
			t.Errorf("after Update copy: %+v %v", got.Item, err)
		}
		p.accept(t, p.chi, c.Link)
	})
}

// Keep up to date can't be turned on for a copy by link, so it isn't paused
// either: the apps would say that the owner can turn it on again.
func TestACopyByLinkIsNeverShownAsPaused(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		p.link(t, sharing.CopyLinkInput{})
		p.letIn(t, p.svc)
		p.link(t, sharing.CopyLinkInput{})
		copies := copiesOf(t, p.svc, p.fixture)
		if len(copies) != 2 {
			t.Fatalf("%d copies, want 2", len(copies))
		}
		for _, c := range copies {
			if c.SyncPaused || c.Sync != sharingdomain.SyncManual {
				t.Errorf("sync %q, paused %v, want manual and not paused", c.Sync, c.SyncPaused)
			}
		}
	})
}

func TestAnArtifactHasTwentyLinksAtMost(t *testing.T) {
	f := setup(t)
	h, err := f.Sharing.PublishHere(ctx, f.ana)
	must(t, err)
	p := published{fixture: f, svc: f.Sharing, host: h.ID}
	first := p.link(t, sharing.CopyLinkInput{})
	for range sharingdomain.MaxCopyLinks - 1 {
		p.link(t, sharing.CopyLinkInput{})
	}
	_, err = f.Sharing.CopyLink(ctx, f.ana, f.artifact, sharing.CopyLinkInput{HostID: h.ID, SendID: "press-0001"})
	if !kernel.HasReason(err, kernel.ReasonTooMany) {
		t.Fatalf("one more: %v", err)
	}
	must(t, f.Sharing.RemoveCopy(ctx, f.ana, first.ID))
	p.link(t, sharing.CopyLinkInput{})
}

func TestTheLinkIsNotInTheDatabaseOfItsHost(t *testing.T) {
	f, home, w, h := twoServers(t)
	p := published{fixture: f, svc: home, host: h.ID, w: w}
	c := p.link(t, sharing.CopyLinkInput{})
	it := p.accept(t, p.bao, c.Link)
	held, err := f.Store.Sharing().GetCopy(ctx, it.ID)
	must(t, err)
	token := slugOf(c.Link)
	if held.Slug == token || held.Door.TokenHash != kernel.HashSecret(token) || held.Door.Sealed == "" || strings.Contains(held.Door.Sealed, token) {
		t.Errorf("stored: slug %q, door %+v, for the link %s", held.Slug, held.Door, c.Link)
	}
}

// After an import into another server the key is another one: the link works,
// and the new link can be shown again.
func TestALinkSealedWithAnotherKeyCanBeReset(t *testing.T) {
	f, home, w, h := twoServers(t)
	p := published{fixture: f, svc: home, host: h.ID, w: w}
	c := p.link(t, sharing.CopyLinkInput{})
	it := p.accept(t, p.bao, c.Link)
	held, err := f.Store.Sharing().GetCopy(ctx, it.ID)
	must(t, err)
	held.Door.Sealed = "v1.another-key"
	must(t, f.Store.Sharing().RenewDoor(ctx, held, held.Door.TokenHash))
	_, err = home.SetPage(ctx, f.ana, c.ID, sharing.CopySetInput{})
	wantKind(t, err, kernel.KindConflict, "reading a link that can't be opened")
	renewed, err := home.RenewPage(ctx, f.ana, c.ID, c.Link)
	must(t, err)
	p.accept(t, p.chi, renewed.Link)
}

func TestACopyLinkEndsInDaysWhateverTheDevicesClockSays(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		said := p.Clock.Now().Add(-time.Hour).UnixMilli()
		c := p.link(t, sharing.CopyLinkInput{EndsAt: said, EndsInDays: new(1)})
		if want := p.Clock.Now().Add(24 * time.Hour).UnixMilli(); c.EndsAt != want {
			t.Errorf("ends %d, want %d", c.EndsAt, want)
		}
	})
}
