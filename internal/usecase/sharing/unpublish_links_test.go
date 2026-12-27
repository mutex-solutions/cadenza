package sharing_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func TestUnpublishClosesShareLinksButKeepsTheirReaders(t *testing.T) {
	f := setup(t)
	f.canvas(t)
	off := f.opening(t, sharing.ShareLinkInput{})
	_, err := f.Sharing.SetShareLink(ctx, f.ana, off.ID, sharing.ShareLinkSet{On: new(false)})
	must(t, err)
	l := f.opening(t, sharing.ShareLinkInput{})
	f.accept(t, f.bao, l.Address)
	traceLink := func(change string) {
		t.Helper()
		trace, err := f.Sharing.Trace(ctx, library.Caller{Account: f.ana}, f.artifact, 0, 1)
		must(t, err)
		if line := trace.Lines[0]; line.Action != librarydomain.TraceLinkChanged || line.SubjectID != l.ID || line.Change != change {
			t.Errorf("missing share link change: %s", line.Action)
		}
	}
	out, err := f.Sharing.Unpublish(ctx, f.ana, f.artifact, false)
	must(t, err)
	traceLink(librarydomain.HowOff)
	if out.People != 1 || out.Links != 0 {
		t.Errorf("after Unpublish: %+v", out)
	}
	f.wantRole(t, "after Unpublish", f.bao, librarydomain.RoleView)
	f.refused(t, "after Unpublish", f.chi, l.Address, kernel.KindNotFound, kernel.ReasonOff)
	_, err = f.Sharing.Republish(ctx, f.ana, f.artifact, nil)
	must(t, err)
	f.refused(t, "after Publish again", f.chi, l.Address, kernel.KindNotFound, kernel.ReasonOff)
	_, err = f.Sharing.Republish(ctx, f.ana, f.artifact, []string{l.ID})
	must(t, err)
	traceLink(librarydomain.HowOn)
	f.refused(t, "already off", f.chi, off.Address, kernel.KindNotFound, kernel.ReasonOff)
	f.accept(t, f.chi, l.Address)
}

func TestUnpublishClosesACopysLinkButKeepsItsReaders(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		p.canvas(t)
		c := p.link(t, sharing.CopyLinkInput{})
		bao := p.accept(t, p.bao, c.Link)
		out := p.unpublish(t)
		p.refused(t, p.chi, c.Link, kernel.KindNotFound, kernel.ReasonOff, "after Unpublish")
		p.reads(t, p.bao, bao, true, "after Unpublish")
		if out.Links != 0 || out.Copies != 0 {
			t.Errorf("a closed link counted as still open: %+v", out)
		}
		if len(out.ClosedLinks) != 1 || out.ClosedLinks[0] != c.ID {
			t.Fatalf("wrong links to undo: %v", out.ClosedLinks)
		}
		_, err := p.svc.Republish(ctx, p.ana, p.artifact, out.ClosedLinks)
		must(t, err)
		p.accept(t, p.chi, c.Link)
	})
}

func TestUnpublishNamesAnUnreachableCopyLink(t *testing.T) {
	f, home, w, h := twoServers(t)
	f.canvas(t)
	p := published{fixture: f, svc: home, host: h.ID, w: w}
	c := p.link(t, sharing.CopyLinkInput{})
	w.away = true
	_, err := home.Unpublish(ctx, f.ana, f.artifact, false)
	if !kernel.Is(err, kernel.KindUnavailable) || !strings.Contains(err.Error(), "share link on “Team” may still be open") {
		t.Errorf("unreachable link: %v", err)
	}
	w.away = false
	p.unpublish(t)
	w.away = true
	_, err = home.Republish(ctx, f.ana, f.artifact, []string{c.ID})
	if !kernel.Is(err, kernel.KindUnavailable) || !strings.Contains(err.Error(), "share link is still off") {
		t.Errorf("unreachable Undo: %v", err)
	}
}

// A used link and one that is down are switched off too, or they would let
// somebody in later; only the one that is down is not named for Undo.
func TestUnpublishSwitchesEveryLinkThatHasNotEnded(t *testing.T) {
	p := hereOnly(t)
	p.canvas(t)
	ends := p.Clock.Now().Add(time.Hour).UnixMilli()
	p.opening(t, sharing.ShareLinkInput{EndsAt: &ends})
	used := p.opening(t, sharing.ShareLinkInput{OnePerson: true})
	p.fixture.accept(t, p.bao, used.Address)
	down := p.opening(t, sharing.ShareLinkInput{})
	p.Sharing.UseTakedowns(func(link string) bool { return strings.HasSuffix(link, down.ID) })
	p.Clock.Advance(time.Hour)
	l := p.opening(t, sharing.ShareLinkInput{})
	out := p.unpublish(t)
	if len(out.ClosedLinks) != 2 || !slices.Contains(out.ClosedLinks, l.ID) || !slices.Contains(out.ClosedLinks, used.ID) {
		t.Errorf("wrong links to undo: %v", out.ClosedLinks)
	}
	if got := strings.Join(p.hows(t, 4), ", "); got != "unpublished, link_changed off, link_changed off, link_changed off" {
		t.Errorf("want three switches: %s", got)
	}
	p.fixture.refused(t, "open before", p.chi, l.Address, kernel.KindNotFound, kernel.ReasonOff)
	p.wantRole(t, "used the link, then unpublished", p.bao, librarydomain.RoleView)
	if off, err := p.svc.Republish(ctx, p.ana, p.artifact, []string{l.ID, used.ID, down.ID}); err != nil || off.Links != 0 {
		t.Errorf("Undo names a link nobody can switch on: %+v %v", off, err)
	}
	p.Sharing.UseTakedowns(func(string) bool { return false })
	p.fixture.refused(t, "restored after Undo", p.chi, down.Address, kernel.KindNotFound, kernel.ReasonOff)
	p.fixture.accept(t, p.chi, l.Address)
	if off, err := p.svc.Republish(ctx, p.ana, p.artifact, nil); err != nil || off.Links != 1 {
		t.Errorf("a restored link can be switched on again: %+v %v", off, err)
	}
}

// The link of a copy that its server took down is switched off as well, whether
// or not this server knew, and is named for Undo only once it is back.
func TestUnpublishClosesACopysLinkThatIsDown(t *testing.T) {
	for name, known := range map[string]bool{"known": true, "not known": false} {
		t.Run(name, func(t *testing.T) {
			eachPlace(t, func(t *testing.T, p published) {
				p.canvas(t)
				c := p.link(t, sharing.CopyLinkInput{})
				shown, err := p.Sharing.CheckReportTarget(ctx, "/s/"+slugOf(c.Link))
				must(t, err)
				p.Sharing.UseTakedowns(func(link string) bool { return strings.HasSuffix(link, shown.Path) })
				if known {
					_, err = p.svc.CopyReaders(ctx, p.ana, c.ID, "")
					must(t, err)
				}
				if out := p.unpublish(t); len(out.ClosedLinks) != 0 || out.Links != 0 {
					t.Errorf("a link that is down is named: %+v", out)
				}
				if off, err := p.svc.Republish(ctx, p.ana, p.artifact, []string{c.ID}); err != nil || off.Links != 0 {
					t.Errorf("Undo names a link that is down: %+v %v", off, err)
				}
				p.Sharing.UseTakedowns(func(string) bool { return false })
				p.refused(t, p.chi, c.Link, kernel.KindNotFound, kernel.ReasonOff, "restored after Unpublish")
				_, err = p.svc.CopyReaders(ctx, p.ana, c.ID, "")
				must(t, err)
				if off, err := p.svc.Republish(ctx, p.ana, p.artifact, nil); err != nil || off.Links != 1 {
					t.Errorf("a restored link can be switched on again: %+v %v", off, err)
				}
			})
		})
	}
}
