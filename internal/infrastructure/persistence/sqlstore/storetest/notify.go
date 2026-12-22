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
	notifyFailures(t, r)
	notifyBadge(t, r)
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
	notifyHeldClaims(t, r)
}

func notifyHeldClaims(t *testing.T, r notifydomain.Repo) {
	ctx := context.Background()
	if n, err := r.ClaimHeld(ctx, "o_1"); err != nil || n != 2 {
		t.Fatalf("claimed %d %v", n, err)
	}
	if n, _ := r.ClaimHeld(ctx, "o_1"); n != 0 {
		t.Fatal("a claimed batch is not claimed twice")
	}
	if owners, err := r.HeldOwners(ctx); err != nil || len(owners) != 1 || owners[0] != "o_1" {
		t.Fatalf("summarizing owners stay listed: %v %v", owners, err)
	}
	if n, _ := r.CountHeld(ctx, "o_1"); n != 0 {
		t.Fatalf("claimed rows are not held: %d", n)
	}
	if err := r.UnclaimHeld(ctx, "o_1"); err != nil {
		t.Fatal(err)
	}
	if n, _ := r.CountHeld(ctx, "o_1"); n != 2 {
		t.Fatalf("unclaimed rows are held again: %d", n)
	}
	notifyHeldFinishes(t, r)
}

func notifyHeldFinishes(t *testing.T, r notifydomain.Repo) {
	ctx := context.Background()
	if n, err := r.ClaimHeld(ctx, "o_1"); err != nil || n != 2 {
		t.Fatalf("claimed again %d %v", n, err)
	}
	if n, _ := r.FinishHeld(ctx, "o_1"); n != 0 {
		t.Fatal("a pending claim is not finalized before delivery")
	}
	if n, err := r.DeliverHeld(ctx, "o_1"); err != nil || n != 2 {
		t.Fatalf("delivered %d %v", n, err)
	}
	if owners, err := r.HeldOwners(ctx); err != nil || len(owners) != 1 || owners[0] != "o_1" {
		t.Fatalf("delivered owners stay listed until finished: %v %v", owners, err)
	}
	if n, err := r.FinishHeld(ctx, "o_1"); err != nil || n != 2 {
		t.Fatalf("finished %d %v", n, err)
	}
	if n, _ := r.FinishHeld(ctx, "o_1"); n != 0 {
		t.Fatal("finished twice")
	}
	if list, _ := r.ListNotifications(ctx, "o_1", 10); len(list) != 3 || list[0].Kind != "question" {
		t.Fatalf("log keeps the kind: %+v", list)
	}
}

// A failed notification per device and kind has its last time, so summary
// retries can coalesce rows during an outage.
func notifyFailures(t *testing.T, r notifydomain.Repo) {
	ctx := context.Background()
	if last, err := r.LastFailedForDevice(ctx, "o_1", "d_1", notifydomain.KindSummary); err != nil || !last.IsZero() {
		t.Fatalf("no failed send yet: %v %v", last, err)
	}
	later := notifyNow.Add(time.Minute)
	for _, e := range []*notifydomain.Entry{
		{ID: "n_f1", Owner: "o_1", DeviceID: "d_1", Kind: notifydomain.KindSummary, Status: notifydomain.StatusFailed, CreatedAt: notifyNow},
		{ID: "n_f2", Owner: "o_1", DeviceID: "d_1", Kind: notifydomain.KindQuestion, Status: notifydomain.StatusFailed, CreatedAt: later},
		{ID: "n_f3", Owner: "o_1", DeviceID: "d_1", Kind: notifydomain.KindSummary, Status: notifydomain.StatusSent, CreatedAt: later},
	} {
		if err := r.CreateNotification(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	if last, err := r.LastFailedForDevice(ctx, "o_1", "d_1", notifydomain.KindSummary); err != nil || last.UnixMilli() != notifyNow.UnixMilli() {
		t.Fatalf("last failed summary send %v %v", last, err)
	}
	if last, err := r.LastFailedForDevice(ctx, "o_1", "d_1", notifydomain.KindQuestion); err != nil || last.UnixMilli() != later.UnixMilli() {
		t.Fatalf("last failed question send %v %v", last, err)
	}
	if last, err := r.LastFailedForDevice(ctx, "o_2", "d_1", notifydomain.KindSummary); err != nil || !last.IsZero() {
		t.Fatalf("another owner's failed send: %v %v", last, err)
	}
}

// What a phone says its other sources have stays with its device through an
// update, and only the owner's active device takes it.
func notifyBadge(t *testing.T, r notifydomain.Repo) {
	ctx := context.Background()
	d := &notifydomain.Device{ID: "d_badge", Owner: "o_1", Provider: "relay", Token: json.RawMessage(`"h"`), CreatedAt: notifyNow, LastOKAt: notifyNow}
	must(t, r.CreateDevice(ctx, d))
	must(t, r.SetDeviceBadgeOthers(ctx, "o_1", "d_badge", 7))
	if err := r.SetDeviceBadgeOthers(ctx, "o_2", "d_badge", 9); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("another owner's device badge: %v", err)
	}
	d.Name = "Pixel"
	must(t, r.UpdateDevice(ctx, d))
	if ds, _ := r.ListActiveDevices(ctx, "o_1"); len(ds) != 1 || ds[0].BadgeOthers != 7 {
		t.Fatalf("device badge: %+v", ds)
	}
	d.DisabledAt = &notifyNow
	must(t, r.UpdateDevice(ctx, d))
	if err := r.SetDeviceBadgeOthers(ctx, "o_1", "d_badge", 1); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("a disabled device takes no badge: %v", err)
	}
}
