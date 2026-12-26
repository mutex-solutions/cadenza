package httpapi_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func (w *ownersArtifact) waitingReader(t *testing.T) (string, library.Actor, string) {
	t.Helper()
	key, a := w.Session(t, w.machineOf(t, w.eve, "home"), "reader")
	var req spec.OpenRequestOutput
	w.mustCall(t, "POST", "/api/v1/artifacts/"+w.page+"/request?originals=true", key, spec.OpenRequestInput{Reason: "read"}, &req)
	if req.Status != spec.OpenWaiting {
		t.Fatal(req)
	}
	return key, a, req.RequestID
}

func (w *ownersArtifact) checkSettled(t *testing.T, a library.Actor, id, status string) {
	t.Helper()
	got, err := w.Library.AccessRequestState(t.Context(), a, id)
	if err != nil || got.Status != status {
		t.Errorf("waiter: %s, %v; want %s", got.Status, err, status)
	}
	if strings.Contains(w.answer(t, "GET", "/api/v1/access-requests", w.eveToken), id) {
		t.Error("still asking for Allow")
	}
	if strings.Contains(w.answer(t, "GET", "/api/v1/grants", w.eveToken), w.page) {
		t.Error("unexpected grant")
	}
}

func TestSharedAskEndsWhenEverythingCoversIt(t *testing.T) {
	w := newOwnersArtifact(t)
	key, a, id := w.waitingReader(t)
	_, before := w.kindsAfter(t, w.eveToken, w.page, 0)
	w.mustCall(t, "POST", "/api/v1/access/level", w.eveToken, spec.AccessLevelInput{Level: 4}, nil)
	w.mustCall(t, "GET", "/api/v1/artifacts/"+w.page+"?originals=true", key, nil, nil)
	w.checkSettled(t, a, id, spec.OpenReadable)
	if kinds, _ := w.kindsAfter(t, w.eveToken, w.page, before); kinds != spec.EventAccessDecided {
		t.Errorf("expected one decision, got %q", kinds)
	}
}

func TestSharedAskEndsWhenMemberLeaves(t *testing.T) {
	w := newOwnersArtifact(t)
	_, a, id := w.waitingReader(t)
	w.mustCall(t, "DELETE", "/api/v1/shared-artifacts/"+w.page, w.eveToken, nil, nil)
	w.checkSettled(t, a, id, spec.OpenExpired)
	if err := w.Permission.DecideRequest(t.Context(), w.eve, id, spec.DecisionAllowSession); err == nil {
		t.Error("allowed after leave")
	}
	if strings.Contains(w.answer(t, "GET", "/api/v1/grants", w.eveToken), w.page) {
		t.Error("created a grant after leave")
	}
}

func TestSharedAskEndsWhenAccountOrArtifactGoesAway(t *testing.T) {
	for _, end := range []string{"delete account", "admin takedown"} {
		t.Run(end, func(t *testing.T) {
			ctx := t.Context()
			w := &ownersArtifact{harness: newHarness(t)}
			admin, _ := w.Public(t)
			w.owner, w.ownerToken = w.Person(t, "ana")
			w.eve, w.eveToken = w.Person(t, "eve")
			w.page, _ = w.sharedNote(t, w.ownerToken, "Trip")
			w.place(t, w.owner, w.page, w.eve, librarydomain.RoleView, librarydomain.ShareIn)
			_, a, id := w.waitingReader(t)
			sub := w.Bus.SubscribeTo(w.eve, 8)
			defer sub.Close()
			if end == "delete account" {
				if err := w.Accounts.DeleteSelf(ctx, w.owner, "ana@example.com"); err != nil {
					t.Fatal(err)
				}
			} else {
				w.takeDownPage(t, admin)
			}
			w.checkSettled(t, a, id, spec.OpenExpired)
			decisions := 0
			for len(sub.C) > 0 {
				e := <-sub.C
				if e.Kind == spec.EventAccessDecided && e.RefID == id && e.SessionID == a.SessionID && e.ThreadID == w.page {
					decisions++
				}
			}
			if decisions != 1 {
				t.Errorf("got %d live decisions, want one", decisions)
			}
		})
	}
}

func TestSharedAskEndsWhenAccessCloses(t *testing.T) {
	for name, closeAccess := range map[string]func(*testing.T, *ownersArtifact){
		"remove": func(t *testing.T, w *ownersArtifact) {
			w.mustCall(t, "POST", "/api/v1/artifacts/"+w.page+"/people/"+string(w.eve), w.ownerToken, spec.SharePersonInput{Removed: true}, nil)
		},
		"delete": func(t *testing.T, w *ownersArtifact) {
			if err := w.Library.Delete(t.Context(), w.owner, w.page); err != nil {
				t.Fatal(err)
			}
		},
		"switch off": func(t *testing.T, w *ownersArtifact) {
			w.mustCall(t, "POST", "/api/v1/shared-artifacts/"+w.page+"/agents", w.eveToken, spec.MemberAgentsInput{On: false}, nil)
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newOwnersArtifact(t)
			_, a, id := w.waitingReader(t)
			_, before := w.kindsAfter(t, w.eveToken, w.page, 0)
			closeAccess(t, w)
			w.checkSettled(t, a, id, spec.OpenExpired)
			if kinds, _ := w.kindsAfter(t, w.eveToken, w.page, before); !strings.Contains(kinds, spec.EventAccessDecided) {
				t.Errorf("waiter not notified: %q", kinds)
			}
		})
	}
}

func TestMemberAgentCannotAskAfterLeave(t *testing.T) {
	w := newOwnersArtifact(t)
	_, a := w.Session(t, w.machineOf(t, w.eve, "home"), "reader")
	// Leave after the library lookup but before the request transaction.
	art := permissiondomain.Artifact{ID: w.page, Owner: w.eve, Author: permissiondomain.AuthorOwner, Shared: true}
	v := permissiondomain.Viewer{Owner: w.eve, MachineID: a.MachineID, SessionID: a.SessionID}
	w.mustCall(t, "DELETE", "/api/v1/shared-artifacts/"+w.page, w.eveToken, nil, nil)
	if out, err := w.Permission.Request(t.Context(), v, art, "read", false); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("request after leave: %+v, %v", out, err)
	}
}

func TestMemberAllowRechecksOwnerRestrictions(t *testing.T) {
	w := newOwnersArtifact(t)
	_, _, id := w.waitingReader(t)
	w.mustCall(t, "POST", "/api/v1/artifacts/"+w.page+"/access", w.ownerToken, spec.ArtifactAccessInput{Hidden: true}, nil)
	if err := w.Permission.DecideRequest(t.Context(), w.eve, id, spec.DecisionAllow); err == nil {
		t.Fatal("allowed a hidden original")
	}
}

func TestMemberUndoCannotReopenAfterLeave(t *testing.T) {
	w := newOwnersArtifact(t)
	_, _, id := w.waitingReader(t)
	w.mustCall(t, "POST", "/api/v1/access-requests/"+id+"/decide", w.eveToken, spec.DecideInput{Decision: spec.DecisionDeny}, nil)
	w.mustCall(t, "DELETE", "/api/v1/shared-artifacts/"+w.page, w.eveToken, nil, nil)
	if err := w.Permission.UndoDecision(t.Context(), w.eve, id); err == nil {
		t.Fatal("reopened after leave")
	}
}

// The admin's decision closes outstanding requests in the same transaction as the takedown.
func (w *ownersArtifact) takeDownPage(t *testing.T, admin kernel.OwnerID) {
	t.Helper()
	ctx := t.Context()
	x, err := w.Library.Resolve(ctx, library.Caller{Account: w.eve}, w.page, librarydomain.RoleView)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Sharing.ReportOriginal(ctx, x, "rude", 1); err != nil {
		t.Fatal(err)
	}
	list, err := w.Accounts.Reports(ctx, admin)
	if err != nil || len(list.Reports) != 1 {
		t.Fatalf("expected one report: %v, %v", list, err)
	}
	report, err := w.Accounts.OpenReport(ctx, admin, list.Reports[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Accounts.ResolveReport(ctx, admin, report.ID, account.ReportResolveInput{Action: account.ReportRemoved}); err != nil {
		t.Fatal(err)
	}
}
