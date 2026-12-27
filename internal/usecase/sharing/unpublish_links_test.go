package sharing_test

import (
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

func TestUnpublishOnlySwitchesOpenLinks(t *testing.T) {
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
	if len(out.ClosedLinks) != 1 || out.ClosedLinks[0] != l.ID {
		t.Errorf("wrong links to undo: %v", out.ClosedLinks)
	}
	if got := strings.Join(p.hows(t, 2), ", "); got != "unpublished, link_changed off" {
		t.Errorf("want one switch: %s", got)
	}
	p.fixture.refused(t, "open before", p.chi, l.Address, kernel.KindNotFound, kernel.ReasonOff)
}
