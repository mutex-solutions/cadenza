package sharing_test

import (
	"context"
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// unpublishStore runs between once, as the service is about to read the copies
// of an artifact.
type unpublishStore struct {
	sharing.Store
	once    sync.Once
	between func()
}

func (s *unpublishStore) ListActiveSent(ctx context.Context, owner kernel.OwnerID, id string) ([]sharingdomain.Sent, error) {
	s.once.Do(s.between)
	return s.Store.ListActiveSent(ctx, owner, id)
}

// unpublishing is a service in which Unpublish, pressed elsewhere, comes and
// ends in the middle of the next call. It said that all is closed.
func (p published) unpublishing(t *testing.T) *sharing.Service {
	t.Helper()
	return testService(p.fixture, &unpublishStore{Store: p.Store.Sharing(), between: func() { p.unpublish(t) }}, &countingRemote{})
}

func (p published) closedWhileHidden(t *testing.T, link string) {
	t.Helper()
	if !p.hidden(t) {
		t.Fatal("Unpublish did not hide it")
	}
	if link == "" {
		return
	}
	if _, err := p.Sharing.PublicCopy(ctx, slugOf(link)); err == nil {
		t.Error("it is unpublished, and its public page opens")
	}
}

func TestUnpublishDuringAnUndoLeavesThePageClosed(t *testing.T) {
	p := hereOnly(t)
	p.canvas(t)
	page := p.make(t, sharing.PublishInput{})
	p.unpublish(t)
	// Refusing the Undo is as good as closing the page again.
	_, _ = p.unpublishing(t).Republish(ctx, p.ana, p.artifact, []string{page.ID})
	p.closedWhileHidden(t, page.Link)
}

func TestUnpublishDuringAnAgentsPublishLeavesNoPageOpen(t *testing.T) {
	p := hereOnly(t)
	p.canvas(t)
	p.level(t, permissiondomain.LevelEverything)
	on := true
	_, err := p.Sharing.SetHost(ctx, p.ana, p.host, sharing.ShareHostSettings{AgentsMayPublish: &on})
	must(t, err)
	out, err := p.unpublishing(t).AgentShare(ctx, p.reader(t), p.artifact, sharing.AgentShareInput{To: p.BaseURL})
	t.Logf("the agent got %+v, %v", out, err)
	p.closedWhileHidden(t, out.Link)
}

// Only the Undo of Publish again leaves links open. A copy link counts too.
func TestUnpublishCountsACopysLinkAsALink(t *testing.T) {
	p := hereOnly(t)
	p.canvas(t)
	l := p.opening(t, sharing.ShareLinkInput{})
	c := p.link(t, sharing.CopyLinkInput{})
	out, err := p.svc.Unpublish(ctx, p.ana, p.artifact, true)
	must(t, err)
	if out.Links != 2 || out.Copies != 0 {
		t.Errorf("want two links still open: %+v", out)
	}
	p.fixture.accept(t, p.bao, l.Address)
	p.accept(t, p.chi, c.Link)
}

func TestUnpublishDuringUndoLeavesShareLinkClosed(t *testing.T) {
	p := hereOnly(t)
	p.canvas(t)
	l := p.opening(t, sharing.ShareLinkInput{})
	p.unpublish(t)
	_, _ = p.unpublishing(t).Republish(ctx, p.ana, p.artifact, []string{l.ID})
	p.fixture.refused(t, "unpublished again", p.chi, l.Address, kernel.KindNotFound, kernel.ReasonOff)
}
