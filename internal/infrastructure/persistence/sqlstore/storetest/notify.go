package storetest

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

var notifyNow = time.UnixMilli(1_700_000_000_000)

// testNotifySettings covers notification settings, claiming events once and
// quiet hours' held notifications.
func testNotifySettings(t *testing.T, s Store) {
	r := s.Notify()
	notifySettings(t, r)
	notifyClaims(t, r)
	notifyHeld(t, r)
}

func notifySettings(t *testing.T, r notifydomain.Repo) {
	ctx := context.Background()
	if _, err := r.GetNotifySettings(ctx, "o_1"); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("no settings yet: %v", err)
	}
	for _, v := range []string{`{"question":true}`, `{"question":false}`} {
		if err := r.SaveNotifySettings(ctx, "o_1", json.RawMessage(v), notifyNow); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := r.GetNotifySettings(ctx, "o_1"); err != nil || string(got) != `{"question":false}` {
		t.Fatalf("settings %s %v", got, err)
	}
}

func notifyClaims(t *testing.T, r notifydomain.Repo) {
	ctx := context.Background()
	claim := func(owner kernel.OwnerID) bool {
		t.Helper()
		ok, err := r.ClaimEvent(ctx, owner, 7, notifyNow)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if !claim("o_1") || claim("o_1") || !claim("o_2") {
		t.Fatal("an event is claimed once per owner")
	}
	if err := r.PruneClaims(ctx, notifyNow.Add(time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if !claim("o_1") {
		t.Fatal("a pruned claim can be made again")
	}
}

func notifyHeld(t *testing.T, r notifydomain.Repo) {
	ctx := context.Background()
	for i, status := range []string{notifydomain.StatusHeld, notifydomain.StatusHeld, notifydomain.StatusSent} {
		e := &notifydomain.Entry{ID: "n_" + string(rune('a'+i)), Owner: "o_1", Kind: "question", Status: status, CreatedAt: notifyNow}
		if err := r.CreateNotification(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	if owners, err := r.HeldOwners(ctx); err != nil || len(owners) != 1 || owners[0] != "o_1" {
		t.Fatalf("held owners %v %v", owners, err)
	}
	if n, err := r.CountHeld(ctx, "o_1"); err != nil || n != 2 {
		t.Fatalf("held count %d %v", n, err)
	}
	if n, err := r.ReleaseHeld(ctx, "o_1"); err != nil || n != 2 {
		t.Fatalf("released %d %v", n, err)
	}
	if n, _ := r.ReleaseHeld(ctx, "o_1"); n != 0 {
		t.Fatal("released twice")
	}
	if list, _ := r.ListNotifications(ctx, "o_1", 10); len(list) != 3 || list[0].Kind != "question" {
		t.Fatalf("log keeps the kind: %+v", list)
	}
}
