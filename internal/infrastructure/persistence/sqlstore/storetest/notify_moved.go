package storetest

import (
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
)

// changingPhone is one phone and its sign-ins. change runs once the devices
// of a send are listed, before the phone's turn comes.
type changingPhone struct {
	change func()
	ended  map[string]bool
	badges []int // of what arrived
}

func (p *changingPhone) NeedsYou(context.Context, kernel.OwnerID) (int, error) {
	p.change()
	return 2, nil
}

func (p *changingPhone) SignedIn(_ context.Context, ref string) (bool, error) {
	return !p.ended[ref], nil
}

func (*changingPhone) Provider() string { return notify.ProviderRelay }

func (p *changingPhone) Send(_ context.Context, _ json.RawMessage, m notify.Message) (notify.Result, error) {
	p.badges = append(p.badges, m.Badge)
	return notify.Result{}, nil
}

// testNotifyChangedDevice: a notification goes by how the phone is registered
// when its turn comes, not by how it was when the devices were listed.
func testNotifyChangedDevice(t *testing.T, s Store) {
	p := &changingPhone{ended: map[string]bool{}}
	svc := notify.NewService(notify.Deps{Repo: s.Notify(), Senders: []notify.Sender{p}, Counter: p, SignIns: p,
		Clock: kernel.NewFakeClock(t0), Log: slog.New(slog.DiscardHandler)})
	register := func(signIn string) string {
		t.Helper()
		d, err := svc.Register(ctx, owner, signIn, notify.DeviceInput{Provider: p.Provider(), Token: json.RawMessage(`"phone"`), Name: "Phone"})
		must(t, err)
		return d.DeviceID
	}
	for _, c := range []struct {
		name         string
		change       func(id string)
		sent, active int
		badge        int
	}{
		{"nothing changed", func(string) {}, 1, 1, 2},
		{"moved to a sign-in that ended", func(string) { register("d_new"); p.ended["d_new"] = true }, 0, 0, 0},
		{"moved to a sign-in that holds", func(string) { register("d_new"); p.ended["d_old"] = true }, 1, 1, 2},
		{"removed", func(id string) { must(t, svc.Remove(ctx, owner, id)) }, 0, 0, 0},
		{"another badge", func(id string) { must(t, svc.SetBadgeOthers(ctx, owner, id, 5)) }, 1, 1, 7},
	} {
		clear(p.ended)
		p.badges = nil
		id := register("d_old")
		p.change = func() { c.change(id) }
		sent, err := svc.Test(ctx, owner)
		must(t, err)
		if sent != c.sent || len(p.badges) != c.sent || c.sent == 1 && p.badges[0] != c.badge {
			t.Errorf("%s: sent %d, badges %v; want %d with badge %d", c.name, sent, p.badges, c.sent, c.badge)
		}
		list, err := svc.Devices(ctx, owner)
		must(t, err)
		if len(list.Devices) != c.active {
			t.Errorf("%s: %d active devices, want %d", c.name, len(list.Devices), c.active)
		}
	}
}
