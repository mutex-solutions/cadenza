package sharing_test

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// disableDuringSnapshot flips sync off on the copy while its update is in
// flight, after the sent copy was read and before its version is stored.
type disableDuringSnapshot struct {
	sharing.Artifacts
	on func() error
}

func (a *disableDuringSnapshot) Snapshot(ctx context.Context, owner kernel.OwnerID, id string, version int) (library.Snapshot, error) {
	snap, err := a.Artifacts.Snapshot(ctx, owner, id, version)
	if err == nil {
		err = a.on()
	}
	return snap, err
}

// An update in flight must not overwrite a sync setting disabled meanwhile
// and restart automatic publication.
func TestDisableSyncDuringUpdateStaysOff(t *testing.T) {
	f := setup(t)
	sent := f.send(t, "@bao")
	items := f.shared(t, f.bao)
	_, err := f.Sharing.Decide(ctx, f.bao, items[0].ID, sharingdomain.ShareAcceptOnce)
	must(t, err)
	if _, err := f.Sharing.SetSync(ctx, f.ana, sent.ID, true); err != nil {
		t.Fatal(err)
	}
	f.publish(t, f.artifact)

	art := &disableDuringSnapshot{Artifacts: f.Library}
	var svc *sharing.Service
	art.on = func() error {
		_, err := svc.SetSync(ctx, f.ana, sent.ID, false)
		return err
	}
	svc = sharing.NewService(sharing.Deps{
		Store: f.Store.Sharing(), Artifacts: art, Files: f.Files, Renderer: testkit.Markdown{},
		Mailer: f.Mail, Accounts: f.Accounts, Clock: f.Clock, Publisher: f.Bus, BaseURL: f.BaseURL,
		Invites: sharingdomain.InviteRules{}, AllowLoopback: true,
	})
	if _, err := svc.UpdateCopy(ctx, f.ana, sent.ID); err != nil {
		t.Fatal(err)
	}
	list, err := svc.Copies(ctx, f.ana, f.artifact)
	must(t, err)
	if len(list.Copies) != 1 || list.Copies[0].Sync != sharingdomain.SyncManual || list.Copies[0].Version != 2 {
		t.Fatalf("sync was re-enabled by the in-flight update: %+v", list.Copies)
	}
}
