package storetest

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// testNotifyKept: how many devices that are off and how many old sends an
// account keeps, and that accounts take turns when questions are sent again.
func testNotifyKept(t *testing.T, s Store) {
	n := s.Notify()
	keptDevices(t, n)
	keptSends(t, n)
	notificationOrder(t, n)
	retryTurns(t, n)
}

func keptDevices(t *testing.T, n notifydomain.Repo) {
	t.Helper()
	device := func(who kernel.OwnerID, id string, off time.Time) {
		t.Helper()
		must(t, n.CreateDevice(ctx, &notifydomain.Device{ID: id, Owner: who, Provider: "relay", Token: json.RawMessage(`"` + id + `"`), CreatedAt: t0, LastOKAt: t0}))
		if !off.IsZero() {
			must(t, n.DisableDevice(ctx, who, id, off))
		}
	}
	device("o_kept", "d_on", time.Time{})
	device("o_kept", "d_off3", t0.Add(3*time.Minute))
	device("o_kept", "d_off1", t0.Add(time.Minute))
	device("o_kept", "d_off2", t0.Add(2*time.Minute))
	device("o_other", "d_theirs", t0)
	must(t, n.PruneDevices(ctx, "o_kept", 2))
	for id, want := range map[string]bool{"d_on": true, "d_off3": true, "d_off2": true, "d_off1": false} {
		if _, err := n.GetDevice(ctx, "o_kept", id); (err == nil) != want || err != nil && !kernel.Is(err, kernel.KindNotFound) {
			t.Errorf("device %s: %v, want kept %v", id, err, want)
		}
	}
	if _, err := n.GetDevice(ctx, "o_other", "d_theirs"); err != nil {
		t.Errorf("another account's device: %v", err)
	}
}

func keptSends(t *testing.T, n notifydomain.Repo) {
	t.Helper()
	send := func(who kernel.OwnerID, id, thread, status string, minute int) {
		t.Helper()
		must(t, n.CreateNotification(ctx, &notifydomain.Entry{ID: id, Owner: who, ThreadID: thread, Kind: notifydomain.KindTest, Status: status,
			CreatedAt: t0.Add(time.Duration(minute) * time.Minute)}))
	}
	send("o_log", "n_held", "", notifydomain.StatusHeld, 0)
	send("o_log", "n_about", "t_1", notifydomain.StatusSent, 0)
	send("o_log", "n_old1", "", notifydomain.StatusSent, 1)
	send("o_log", "n_old2", "", notifydomain.StatusFailed, 2)
	send("o_log", "n_old3", "", notifydomain.StatusSummarized, 3)
	send("o_log", "n_new1", "", notifydomain.StatusSent, 11)
	send("o_log", "n_new2", "", notifydomain.StatusSent, 12)
	send("o_quiet", "n_only", "", notifydomain.StatusSent, 0)
	expect := func(who kernel.OwnerID, want ...string) {
		t.Helper()
		rows, err := n.ListNotifications(ctx, who, 100)
		must(t, err)
		got := make([]string, 0, len(rows))
		for _, r := range rows {
			got = append(got, r.ID)
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s keeps %v, want %v", who, got, want)
		}
	}
	before := t0.Add(10 * time.Minute)
	must(t, n.PruneNotifications(ctx, before, 3))
	expect("o_log", "n_about", "n_held", "n_new1", "n_new2", "n_old3")
	must(t, n.PruneNotifications(ctx, before, 1))
	expect("o_log", "n_about", "n_held", "n_new1", "n_new2")
	expect("o_quiet", "n_only")
}

func retryTurns(t *testing.T, n notifydomain.Repo) {
	t.Helper()
	ticket := func(who kernel.OwnerID, id string, minute int) {
		t.Helper()
		must(t, n.CreateNotification(ctx, &notifydomain.Entry{ID: id, Owner: who, DeviceID: "d_1", ThreadID: "t_1", QuestionID: "q_1", Attempt: 1,
			Status: notifydomain.StatusFailed, CreatedAt: t0.Add(time.Duration(minute) * time.Minute)}))
	}
	for i := range 5 {
		ticket("o_many", fmt.Sprintf("n_many%d", i), i)
	}
	ticket("o_one", "n_one", 8)
	ticket("o_one", "n_late", 20)
	rows, err := n.PendingQuestionRetries(ctx, t0.Add(10*time.Minute), 3)
	must(t, err)
	got := make([]string, 0, len(rows))
	for _, r := range rows {
		got = append(got, r.ID)
	}
	if want := []string{"n_many0:1:q_1", "n_one:1:q_1", "n_many1:1:q_1", "n_many2:1:q_1"}; !slices.Equal(got, want) {
		t.Errorf("sent again in the order %v, want %v", got, want)
	}
	// Those from before minute 2 are given up; the one of that minute is not.
	must(t, n.EndQuestionRetries(ctx, t0.Add(2*time.Minute)))
	rows, err = n.PendingQuestionRetries(ctx, t0.Add(time.Hour), 9)
	must(t, err)
	got = got[:0]
	for _, r := range rows {
		got = append(got, r.ID)
	}
	if want := []string{"n_many2:1:q_1", "n_one:1:q_1", "n_many3:1:q_1", "n_late:1:q_1", "n_many4:1:q_1"}; !slices.Equal(got, want) {
		t.Errorf("after giving up the old ones: %v, want %v", got, want)
	}
	log, err := n.ListNotifications(ctx, "o_many", 9)
	must(t, err)
	for _, e := range log {
		if e.Status != notifydomain.StatusFailed {
			t.Errorf("the log says %s for %s", e.Status, e.ID)
		}
	}
}

func notificationOrder(t *testing.T, n notifydomain.Repo) {
	t.Helper()
	for _, id := range []string{"n_b", "n_c", "n_a"} {
		must(t, n.CreateNotification(ctx, &notifydomain.Entry{ID: id, Owner: "o_ties", Kind: notifydomain.KindTest,
			Status: notifydomain.StatusSent, CreatedAt: t0}))
	}
	want := []string{"n_c", "n_b", "n_a"}
	for _, limit := range []int{2, 3} {
		rows, err := n.ListNotifications(ctx, "o_ties", limit)
		must(t, err)
		var got []string
		for _, row := range rows {
			got = append(got, row.ID)
		}
		if !slices.Equal(got, want[:limit]) {
			t.Errorf("same millisecond, limit %d: got %v, want %v", limit, got, want[:limit])
		}
	}
}
