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

// canvas makes a published canvas of Ana's the artifact of the fixture.
func (f *fixture) canvas(t *testing.T) {
	t.Helper()
	d, err := f.Library.SaveDraft(ctx, f.ana, library.DraftInput{Title: "Plan", Body: "Prices"})
	must(t, err)
	out, err := f.Library.PublishDraft(ctx, f.ana, library.PublishDraftInput{ID: d.ID})
	must(t, err)
	f.artifact = out.ArtifactID
}

func (p published) unpublish(t *testing.T) sharing.Unpublished {
	t.Helper()
	out, err := p.svc.Unpublish(ctx, p.ana, p.artifact, false)
	must(t, err)
	return out
}

func (f *fixture) hidden(t *testing.T) bool {
	t.Helper()
	row, err := f.Store.Library().GetThreadRow(ctx, f.ana, f.artifact)
	must(t, err)
	return row.Unpublished
}

func TestUnpublishClosesThePublicPagesAndUndoOpensJustThose(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		p.canvas(t)
		open := p.make(t, sharing.PublishInput{Name: "Customer", Sync: true})
		wasOff := p.make(t, sharing.PublishInput{Name: "Old"})
		p.set(t, wasOff.ID, sharing.CopySetInput{On: new(false)})
		ended := p.make(t, sharing.PublishInput{Name: "Ended", EndsAt: p.Clock.Now().Add(time.Hour).UnixMilli()})
		p.Clock.Advance(2 * time.Hour)

		out := p.unpublish(t)
		if len(out.Closed) != 1 || out.Closed[0].ID != open.ID || out.People+out.Copies+out.Links != 0 {
			t.Errorf("it says %+v, want only the page that was open", out)
		}
		if !p.hidden(t) {
			t.Error("agents still see it")
		}
		for _, c := range []sharing.SentCopy{open, wasOff, ended} {
			p.opens(t, c.Link, false)
		}
		trace, err := p.svc.Trace(ctx, library.Caller{Account: p.ana}, p.artifact, 0, 2)
		must(t, err)
		if trace.Lines[0].Action != librarydomain.TracePageChanged || trace.Lines[0].SubjectID != open.ID || trace.Lines[1].Action != librarydomain.TraceUnpublished {
			t.Errorf("the trace says %+v", trace.Lines)
		}

		off, err := p.svc.Republish(ctx, p.ana, p.artifact, []string{open.ID})
		must(t, err)
		if off.Pages != 1 || p.hidden(t) {
			t.Errorf("after Undo %d pages are off, hidden from agents: %v", off.Pages, p.hidden(t))
		}
		trace, err = p.svc.Trace(ctx, library.Caller{Account: p.ana}, p.artifact, 0, 1)
		must(t, err)
		if line := trace.Lines[0]; line.SubjectID != open.ID || line.Change != librarydomain.HowOn {
			t.Errorf("Undo trace: %s %s", line.Action, line.Change)
		}
		p.opens(t, open.Link, true)
		p.opens(t, wasOff.Link, false)
		p.opens(t, ended.Link, false)
	})
}

func TestPublishAgainOpensNoPublicPage(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		p.canvas(t)
		c := p.make(t, sharing.PublishInput{})
		p.unpublish(t)
		off, err := p.svc.Republish(ctx, p.ana, p.artifact, nil)
		must(t, err)
		if off.Pages != 1 || p.hidden(t) {
			t.Errorf("%d pages said to be off, hidden from agents: %v", off.Pages, p.hidden(t))
		}
		p.opens(t, c.Link, false)
	})
}

func TestUnpublishLeavesPeopleAndSaysSo(t *testing.T) {
	f := setup(t)
	f.canvas(t)
	sent := f.send(t, "@bao")
	f.opened(t, f.chi, librarydomain.ShareIn, sharing.CameByHandle)
	out, err := f.Sharing.Unpublish(ctx, f.ana, f.artifact, false)
	must(t, err)
	if len(out.Closed) != 0 || out.Copies != 1 || out.People != 1 {
		t.Errorf("%+v, want one copy and one person", out)
	}
	if l := copiesOf(t, f.Sharing, f); len(l) != 1 || l[0].ID != sent.ID || l[0].State == "removed" {
		t.Errorf("the copy sent: %+v", l)
	}
}

// Nobody is told that it is closed while a server that doesn't answer may
// still show it. Asked again it closes what is left.
func TestUnpublishSaysWhichPageMayStillBeOpen(t *testing.T) {
	f, home, w, h := twoServers(t)
	f.canvas(t)
	c, err := home.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID})
	must(t, err)
	w.away = true
	_, err = home.Unpublish(ctx, f.ana, f.artifact, false)
	wantKind(t, err, kernel.KindUnavailable, "a page on a server that is away")
	if !strings.Contains(err.Error(), "public page on “Team” may still be open") || !f.hidden(t) {
		t.Errorf("%v; hidden from agents: %v", err, f.hidden(t))
	}
	w.away = false
	out, err := home.Unpublish(ctx, f.ana, f.artifact, false)
	must(t, err)
	if len(out.Closed) != 1 || f.pageUp(c.Link) {
		t.Errorf("asked again: %+v, the page opens: %v", out, f.pageUp(c.Link))
	}
}

func TestOnlyTheOwnerUnpublishes(t *testing.T) {
	f := setup(t)
	h, err := f.Sharing.PublishHere(ctx, f.ana)
	must(t, err)
	c, err := f.Sharing.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID})
	must(t, err)
	_, err = f.Sharing.Unpublish(ctx, f.bao, f.artifact, false)
	wantKind(t, err, kernel.KindNotFound, "somebody else's artifact")
	_, err = f.Sharing.Unpublish(ctx, f.ana, f.artifact, false)
	wantKind(t, err, kernel.KindForbidden, "an agent's artifact")
	if !f.pageUp(c.Link) {
		t.Error("a refused Unpublish closed the page")
	}
}

// A canvas can be hidden from agents and have a public page all the same: taking
// "Publish again" back leaves that page alone.
func TestTakingPublishAgainBackLeavesThePages(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		p.canvas(t)
		c := p.make(t, sharing.PublishInput{})
		out, err := p.svc.Unpublish(ctx, p.ana, p.artifact, true)
		must(t, err)
		if len(out.Closed) != 0 || !p.hidden(t) {
			t.Errorf("%+v, hidden from agents: %v", out, p.hidden(t))
		}
		p.opens(t, c.Link, true)
	})
}
