package notify

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

type anyPush struct{}

func (anyPush) Provider() string { return ProviderWebPush }
func (anyPush) Send(context.Context, json.RawMessage, Message) (Result, error) {
	return Result{}, nil
}

// deviceRows keeps devices in memory; afterList runs once, between the first
// list and whatever is registered from it.
type deviceRows struct {
	notifydomain.Repo
	rows      []notifydomain.Device
	afterList func()
}

func (r *deviceRows) GetDeviceByToken(context.Context, kernel.OwnerID, string, json.RawMessage) (*notifydomain.Device, error) {
	return nil, kernel.NotFound("no device")
}

func (r *deviceRows) ListActiveDevices(context.Context, kernel.OwnerID) ([]notifydomain.Device, error) {
	rows := append([]notifydomain.Device(nil), r.rows...)
	if f := r.afterList; f != nil {
		r.afterList = nil
		f()
	}
	return rows, nil
}

func (r *deviceRows) CreateDevice(_ context.Context, d *notifydomain.Device) error {
	r.rows = append(r.rows, *d)
	return nil
}

func (*deviceRows) PruneDevices(context.Context, kernel.OwnerID, int) error { return nil }

// Another device that registers between counting and adding waits its turn;
// without that, both would take the last place.
func TestTwoDevicesRegisteringAtOnceShareTheLastPlace(t *testing.T) {
	r := &deviceRows{rows: make([]notifydomain.Device, MaxDevices-1)}
	s := NewService(Deps{Repo: r, Clock: kernel.NewFakeClock(time.Unix(0, 0)), Senders: []Sender{anyPush{}}})
	register := func(n int) error {
		_, err := s.Register(t.Context(), "o_1", "", DeviceInput{Provider: ProviderWebPush, Token: json.RawMessage(fmt.Sprint(n))})
		return err
	}
	other := make(chan error, 1)
	r.afterList = func() {
		if s.registerMu.TryLock() { // nobody has the turn: the other device slips in
			s.registerMu.Unlock()
			other <- register(2)
			return
		}
		go func() { other <- register(2) }()
	}
	if err := register(1); err != nil {
		t.Fatal(err)
	}
	if err := <-other; !kernel.Is(err, kernel.KindConflict) || len(r.rows) != MaxDevices {
		t.Fatalf("%d devices, want %d; the second answer: %v", len(r.rows), MaxDevices, err)
	}
}
