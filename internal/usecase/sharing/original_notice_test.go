package sharing_test

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
)

func TestAnAcceptedMemberLeavingByBlockRefreshesTheOwnersList(t *testing.T) {
	f := setup(t)
	f.gives(t, "@bao", librarydomain.RoleView)
	f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
	before := f.told(t, f.ana, sharingdomain.EventSharingChanged)
	must(t, f.Sharing.Block(ctx, f.bao, string(f.ana), true))
	wants(t, "membership ended", f.reads(t, f.bao), "")
	if got := f.told(t, f.ana, sharingdomain.EventSharingChanged) - before; got != 1 {
		t.Fatalf("owner list refreshes after departure: %d, want one", got)
	}
}

func TestOnePendingInvitationByHandleAndAddressMailsOnce(t *testing.T) {
	f := setup(t)
	f.gives(t, "@bao", librarydomain.RoleView)
	wants(t, "first email", f.mails(), 1)
	f.gives(t, "bao@example.com", librarydomain.RoleView)
	wants(t, "one request", f.originals(t, f.bao), []string{"request view"})
	if got := f.mails(); got != 1 {
		t.Fatalf("emails for one request: %d, want one", got)
	}
}

func TestPendingAddressThenHandleMailsOnceAfterAnHour(t *testing.T) {
	f := setup(t)
	f.gives(t, "bao@example.com", librarydomain.RoleView)
	f.Clock.Advance(2 * time.Hour)
	f.gives(t, "@bao", librarydomain.RoleView)
	if got := f.mails(); got != 1 {
		t.Fatalf("emails for one pending request: %d, want one", got)
	}
	wants(t, "both entries remain", len(f.listed(t)), 2)
}
