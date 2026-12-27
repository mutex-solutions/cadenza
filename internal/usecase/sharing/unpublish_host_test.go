package sharing_test

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// pageHost is a source with one page. meanwhile runs once, while the source
// makes the page or switches it on.
type pageHost struct {
	countingRemote
	open      bool
	meanwhile func()
}

func (h *pageHost) busy() {
	if run := h.meanwhile; run != nil {
		h.meanwhile = nil
		run()
	}
}

func (h *pageHost) Create(ctx context.Context, c sharing.Conn, in sharing.IncomingCopy) (sharing.IncomingCopyOutput, error) {
	h.busy()
	h.open = true
	return h.countingRemote.Create(ctx, c, in)
}

func (h *pageHost) Remove(context.Context, sharing.Conn, string) error {
	h.open = false
	return nil
}

func (h *pageHost) Can(context.Context, sharing.Conn) (sharing.ShareHostCan, error) {
	return sharing.ShareHostCan{SetPages: true}, nil
}

func (h *pageHost) TellPage(context.Context, sharing.Conn, string, sharing.PageTellInput) (sharing.PageTold, error) {
	return sharing.PageTold{}, nil
}

func (h *pageHost) SetPage(_ context.Context, _ sharing.Conn, _ string, in sharing.IncomingCopySet) (sharing.IncomingCopyOutput, error) {
	h.busy()
	out := sharing.IncomingCopyOutput{ID: "c_remote", Link: "https://host.test/p/remote", State: sharingdomain.CopyPublic}
	if h.open = in.On == nil || *in.On; !h.open {
		out.OffAt = 1
	}
	return out, nil
}

// Unpublish pressed while a source makes an agent's page says that the page may
// be open, and the page goes as soon as the source answers.
func TestUnpublishWhileASourceMakesAnAgentsPage(t *testing.T) {
	for name, keepsIDs := range map[string]bool{"keeps ids": true, "older source": false} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			f.canvas(t)
			f.level(t, permissiondomain.LevelEverything)
			id, _, _ := f.publishing(t)
			on := true
			_, err := f.Sharing.SetHost(ctx, f.ana, id, sharing.ShareHostSettings{AgentsMayPublish: &on, Publishes: &on})
			must(t, err)
			host := &pageHost{countingRemote: countingRemote{keepsIDs: keepsIDs}}
			svc := testService(f, f.Store.Sharing(), host)
			host.meanwhile = func() { _, _ = svc.Unpublish(ctx, f.ana, f.artifact, false) }
			_, err = svc.AgentShare(ctx, f.reader(t), f.artifact, toHost)
			if !f.hidden(t) || host.open || err == nil {
				t.Errorf("hidden %v, page open %v, the agent got %v", f.hidden(t), host.open, err)
			}
		})
	}
}

// The same while a source switches a page on again for Undo.
func TestUnpublishWhileASourceOpensAPageAgain(t *testing.T) {
	f := setup(t)
	f.canvas(t)
	id, _, _ := f.publishing(t)
	on := true
	_, err := f.Sharing.SetHost(ctx, f.ana, id, sharing.ShareHostSettings{Publishes: &on})
	must(t, err)
	host := &pageHost{countingRemote: countingRemote{keepsIDs: true}}
	svc := testService(f, f.Store.Sharing(), host)
	c, err := svc.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: id})
	must(t, err)
	_, err = svc.Unpublish(ctx, f.ana, f.artifact, false)
	must(t, err)
	host.meanwhile = func() { _, _ = svc.Unpublish(ctx, f.ana, f.artifact, false) }
	_, err = svc.Republish(ctx, f.ana, f.artifact, []string{c.ID})
	if !f.hidden(t) || host.open || err == nil {
		t.Errorf("hidden %v, page open %v, Undo got %v", f.hidden(t), host.open, err)
	}
	if got := copiesOf(t, svc, f); !got[0].Off {
		t.Error("the list says the page is on")
	}
}
