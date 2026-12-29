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
	notifyRetry(t, r)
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
	must(t, r.EnableDevice(ctx, "o_1", d.ID, notifydomain.Registration{Name: "Pixel"}))
	if ds, _ := r.ListActiveDevices(ctx, "o_1"); len(ds) != 1 || ds[0].BadgeOthers != 7 {
		t.Fatalf("device badge: %+v", ds)
	}
	must(t, r.DisableDevice(ctx, "o_1", d.ID, notifyNow))
	if err := r.SetDeviceBadgeOthers(ctx, "o_1", "d_badge", 1); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("a disabled device takes no badge: %v", err)
	}
}

// testDeviceKeys: whether an app shows requests for keys is what its owner's
// device said last, on a new device and on one that registers again.
func testDeviceKeys(t *testing.T, n notifydomain.Repo) {
	t.Helper()
	const who = kernel.OwnerID("o_keys")
	must(t, n.CreateDevice(ctx, &notifydomain.Device{ID: "d_keys", Owner: who, Provider: "relay", Token: json.RawMessage(`"k"`), CreatedAt: t0, LastOKAt: t0, Keys: true}))
	expect := func(step string, want bool) {
		t.Helper()
		if g, err := n.GetDevice(ctx, who, "d_keys"); err != nil || g.Keys != want {
			t.Fatalf("%s: %+v, %v, want keys %v", step, g, err, want)
		}
	}
	expect("new", true)
	must(t, n.EnableDevice(ctx, who, "d_keys", notifydomain.Registration{Name: "Pixel"}))
	expect("registered again without it", false)
	must(t, n.EnableDevice(ctx, owner, "d_keys", notifydomain.Registration{Keys: true}))
	expect("another owner's registration", false)
	must(t, n.EnableDevice(ctx, who, "d_keys", notifydomain.Registration{Name: "Pixel", Keys: true}))
	expect("and with it", true)
}

// testDeviceChanges changes device d_1: each change writes only its own
// columns, for its owner only, and none but EnableDevice turns a device on.
func testDeviceChanges(t *testing.T, n notifydomain.Repo) {
	t.Helper()
	const stranger = kernel.OwnerID("o_someone_else")
	off, late := t0.Add(time.Hour), t0.Add(2*time.Hour)
	device := func() *notifydomain.Device {
		g, err := n.GetDevice(ctx, owner, "d_1")
		must(t, err)
		return g
	}
	must(t, n.EnableDevice(ctx, stranger, "d_1", notifydomain.Registration{Name: "taken over", SignIn: "d_theirs"}))
	must(t, n.DisableDevice(ctx, stranger, "d_1", off))
	must(t, n.MarkDeviceReached(ctx, stranger, "d_1", off))
	if g := device(); g.Name != "Pixel" || g.SignIn != "" || g.DisabledAt != nil || !g.LastOKAt.Equal(t0) {
		t.Fatalf("an update for another owner changed the device: %+v", g)
	}
	must(t, n.EnableDevice(ctx, owner, "d_1", notifydomain.Registration{Name: "Pixel 6a", SignIn: "d_browser"}))
	must(t, n.MarkDeviceReached(ctx, owner, "d_1", off))
	must(t, n.DisableSignInDevice(ctx, owner, "d_1", "d_before", off))
	if g := device(); g.Name != "Pixel 6a" || g.SignIn != "d_browser" || g.DisabledAt != nil || !g.LastOKAt.Equal(off) {
		t.Fatalf("device update lost, or turned off for an earlier sign-in: %+v", g)
	}
	must(t, n.DisableSignInDevice(ctx, owner, "d_1", "d_browser", off))
	must(t, n.MarkDeviceReached(ctx, owner, "d_1", late))
	must(t, n.DisableDevice(ctx, owner, "d_1", late))
	if g := device(); g.DisabledAt == nil || !g.DisabledAt.Equal(off) || !g.LastOKAt.Equal(off) {
		t.Fatalf("a device that is off changed: %+v", g)
	}
	if ds, _ := n.ListActiveDevices(ctx, owner); len(ds) != 0 {
		t.Fatal("disabled devices are not active")
	}
}

func testNotify(t *testing.T, s Store) {
	n := s.Notify()
	tok := json.RawMessage(`"ExponentPushToken[abc]"`)
	d := &notifydomain.Device{ID: "d_1", Owner: owner, Provider: "expo", Token: tok, Name: "Pixel", CreatedAt: t0, LastOKAt: t0}
	must(t, n.CreateDevice(ctx, d))
	got, err := n.GetDeviceByToken(ctx, owner, "expo", tok)
	must(t, err)
	if got.ID != "d_1" || string(got.Token) != string(tok) {
		t.Fatalf("device: %+v", got)
	}
	testDeviceChanges(t, n)
	testDeviceKeys(t, n)
	last, err := n.LastDueForThread(ctx, owner, "t_1", "")
	must(t, err)
	if !last.IsZero() {
		t.Fatal("no sends yet")
	}
	for i, st := range []string{notifydomain.StatusSent, notifydomain.StatusFailed} {
		must(t, n.CreateNotification(ctx, &notifydomain.Entry{ID: kernel.NewID("n"), Owner: owner, DeviceID: "d_1", Provider: "expo",
			Title: "x", ThreadID: "t_1", Status: st, CreatedAt: t0.Add(time.Duration(i) * time.Minute)}))
	}
	last, _ = n.LastDueForThread(ctx, owner, "t_1", "")
	if !last.Equal(t0) {
		t.Fatalf("failed sends do not count: last = %v", last)
	}
	last, err = n.LastDueForThread(ctx, owner, "t_1", "writing")
	must(t, err)
	if !last.IsZero() {
		t.Fatal("a different kind of send counted as writing")
	}
	// One sent long after it was due counts from when it was due, also beside
	// one that doesn't say when that was.
	for id, want := range map[string]time.Time{"t_late": t0.Add(3 * time.Minute), "t_both": t0.Add(5 * time.Minute)} {
		must(t, n.CreateNotification(ctx, &notifydomain.Entry{ID: kernel.NewID("n"), Owner: "o_due", ThreadID: id, Status: notifydomain.StatusSent,
			CreatedAt: t0.Add(9 * time.Minute), DueAt: t0.Add(3 * time.Minute)}))
		if id == "t_both" {
			must(t, n.CreateNotification(ctx, &notifydomain.Entry{ID: kernel.NewID("n"), Owner: "o_due", ThreadID: id, Status: notifydomain.StatusSent, CreatedAt: want}))
		}
		if last, err = n.LastDueForThread(ctx, "o_due", id, ""); err != nil || !last.Equal(want) {
			t.Fatalf("%s: last due %v, %v; want %v", id, last, err, want)
		}
	}
	log, err := n.ListNotifications(ctx, owner, 10)
	must(t, err)
	if len(log) != 2 || log[0].Status != notifydomain.StatusFailed {
		t.Fatalf("log newest first: %+v", log)
	}
}

func notifyRetry(t *testing.T, r notifydomain.Repo) {
	e := notifydomain.Entry{ID: "n_retry", Owner: "o_retry", DeviceID: "d_1", ThreadID: "t_1", QuestionID: "q_1", Attempt: 2, Status: notifydomain.StatusFailed, CreatedAt: notifyNow, DueAt: notifyNow.Add(-time.Minute)}
	must(t, r.CreateNotification(ctx, &e))
	log, err := r.ListNotifications(ctx, e.Owner, 1)
	must(t, err)
	if len(log) != 1 || log[0].ID != e.ID || log[0].Status != e.Status {
		t.Fatalf("retry log: %+v", log)
	}
	rows, err := r.PendingQuestionRetries(ctx, notifyNow, 40)
	must(t, err)
	if len(rows) != 1 || rows[0].QuestionID != e.QuestionID || rows[0].Attempt != 2 || rows[0].DeviceID != e.DeviceID || !rows[0].DueAt.Equal(e.DueAt) {
		t.Fatalf("pending: %+v", rows)
	}
	for _, want := range []bool{true, false} {
		ok, err := r.TakeQuestionRetry(ctx, rows[0].ID)
		must(t, err)
		if ok != want {
			t.Fatalf("claim: %v, want %v", ok, want)
		}
	}
}
