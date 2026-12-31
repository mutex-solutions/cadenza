package storetest

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
)

// wantOriginalOrOwn: the guest's session gets the shared artifact as the list
// does; only the session that made it gets it as its own.
func wantOriginalOrOwn(t *testing.T, s Store, thread string, on bool) {
	t.Helper()
	made, err := s.Library().GetThread(ctx, owner, thread)
	must(t, err)
	shared, err := s.Library().AgentOriginalOrOwn(ctx, guest, "s_guest", thread)
	must(t, err)
	if (len(shared) == 1) != on || on && (shared[0].Handle != "ana" || shared[0].Role == librarydomain.RoleOwner) {
		t.Fatalf("on %v: %+v", on, shared)
	}
	own, err := s.Library().AgentOriginalOrOwn(ctx, owner, made.SessionID, thread)
	must(t, err)
	if len(own) != 1 || own[0].ID != thread || own[0].Role != librarydomain.RoleOwner || own[0].Status != made.Status {
		t.Fatalf("its own: %+v", own)
	}
	if other, err := s.Library().AgentOriginalOrOwn(ctx, owner, "s_other", thread); err != nil || len(other) != 0 {
		t.Fatalf("another session's: %+v %v", other, err)
	}
}
