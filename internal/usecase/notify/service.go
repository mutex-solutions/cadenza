package notify

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sort"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Deps are what the notification service needs.
type Deps struct {
	Repo     notifydomain.Repo
	Senders  []Sender // one per push provider
	Describe Describer
	Counter  Counter
	Events   Events
	Clock    kernel.Clock
	Log      *slog.Logger
	// VAPIDPublicKey is given to browsers when Web Push is on.
	VAPIDPublicKey string
	// RelayURL and RelayServer are given to the phone apps when the push
	// relay is on.
	RelayURL, RelayServer string
	// SignIns tells whether a device's sign-in still holds; nil keeps
	// every device.
	SignIns SignIns
}

// Service sends notifications only when the owner is needed (plan D14).
type Service struct {
	repo     notifydomain.Repo
	senders  map[string]Sender
	describe Describer
	counter  Counter
	events   Events
	clock    kernel.Clock
	log      *slog.Logger
	config   PushConfig
	signIns  SignIns
}

// NewService returns the notification service.
func NewService(d Deps) *Service {
	s := &Service{repo: d.Repo, senders: map[string]Sender{}, describe: d.Describe, counter: d.Counter, events: d.Events,
		clock: d.Clock, log: d.Log, signIns: d.SignIns}
	s.config = PushConfig{Providers: []string{}}
	for _, snd := range d.Senders {
		s.senders[snd.Provider()] = snd
		s.config.Providers = append(s.config.Providers, snd.Provider())
	}
	sort.Strings(s.config.Providers)
	if _, ok := s.senders[ProviderWebPush]; ok {
		s.config.VAPIDPublicKey = d.VAPIDPublicKey
	}
	if _, ok := s.senders[ProviderRelay]; ok {
		s.config.RelayURL, s.config.RelayServer = d.RelayURL, d.RelayServer
	}
	return s
}

// Provider names the apps register with that the service treats specially.
const (
	ProviderWebPush = "webpush"
	ProviderRelay   = "relay"
)

// Config tells the apps which providers they may register with.
func (s *Service) Config() PushConfig {
	out := s.config
	out.Providers = append([]string(nil), s.config.Providers...)
	return out
}

// MaxDevices is how many devices one account may get notifications on.
const MaxDevices = 20

// Register adds a device, or re-enables and renames one with the same token.
// signIn is the sign-in it registers from; the device stops getting
// notifications when that sign-in ends.
func (s *Service) Register(ctx context.Context, owner kernel.OwnerID, signIn string, in DeviceInput) (DeviceOutput, error) {
	if _, ok := s.senders[in.Provider]; !ok {
		return DeviceOutput{}, kernel.Invalid("push provider %q is not enabled on this server", in.Provider).
			WithFix("enabled providers: %s", strings.Join(s.config.Providers, ", "))
	}
	if len(in.Token) == 0 || len(in.Token) > 4096 || !json.Valid(in.Token) {
		return DeviceOutput{}, kernel.Invalid("the device token must be JSON of at most 4 KB")
	}
	name := strings.TrimSpace(in.Name)
	if len(name) > 64 {
		name = name[:64]
	}
	now := s.clock.Now()
	d, err := s.repo.GetDeviceByToken(ctx, owner, in.Provider, in.Token)
	switch {
	case err == nil:
		d.Name, d.DisabledAt, d.LastOKAt, d.SignIn = name, nil, now, signIn
		return DeviceOutput{DeviceID: d.ID}, s.repo.UpdateDevice(ctx, d)
	case !kernel.Is(err, kernel.KindNotFound):
		return DeviceOutput{}, err
	}
	active, err := s.repo.ListActiveDevices(ctx, owner)
	if err != nil {
		return DeviceOutput{}, err
	}
	if len(active) >= MaxDevices {
		return DeviceOutput{}, kernel.Conflict("this account already gets notifications on %d devices", MaxDevices).
			WithFix("remove a device in Settings → Notifications first")
	}
	d = &notifydomain.Device{ID: kernel.NewID("d"), Owner: owner, Provider: in.Provider, Token: in.Token, Name: name, CreatedAt: now, LastOKAt: now,
		SignIn: signIn}
	return DeviceOutput{DeviceID: d.ID}, s.repo.CreateDevice(ctx, d)
}

// Devices lists active devices, without their tokens.
func (s *Service) Devices(ctx context.Context, owner kernel.OwnerID) (DeviceList, error) {
	ds, err := s.repo.ListActiveDevices(ctx, owner)
	if err != nil {
		return DeviceList{}, err
	}
	out := DeviceList{Devices: []Device{}}
	for _, d := range ds {
		out.Devices = append(out.Devices, Device{ID: d.ID, Provider: d.Provider, Name: d.Name,
			CreatedAt: kernel.Millis(d.CreatedAt), LastOKAt: kernel.Millis(d.LastOKAt)})
	}
	return out, nil
}

// Remove stops notifications to a device.
func (s *Service) Remove(ctx context.Context, owner kernel.OwnerID, id string) error {
	d, err := s.repo.GetDevice(ctx, owner, id)
	if err != nil {
		return err
	}
	now := s.clock.Now()
	d.DisabledAt = &now
	return s.repo.UpdateDevice(ctx, d)
}

// Log returns recent sends, newest first.
func (s *Service) Log(ctx context.Context, owner kernel.OwnerID) (NotificationLog, error) {
	es, err := s.repo.ListNotifications(ctx, owner, 100)
	if err != nil {
		return NotificationLog{}, err
	}
	out := NotificationLog{Items: []NotificationEntry{}}
	for _, e := range es {
		out.Items = append(out.Items, NotificationEntry{ID: e.ID, Device: e.DeviceID, Provider: e.Provider, Kind: e.Kind,
			Title: e.Title, Body: e.Body, Status: e.Status, Error: e.Error, CreatedAt: kernel.Millis(e.CreatedAt)})
	}
	return out, nil
}

// Test sends a test notification to every device and reports how many got it.
// It ignores quiet hours: you asked for it.
func (s *Service) Test(ctx context.Context, owner kernel.OwnerID) (sent int, err error) {
	return s.sendAll(ctx, owner, Message{Kind: notifydomain.KindTest, Title: "Cadenza",
		Body: "Test notification: this device will get Cadenza alerts.", URL: "/"})
}

// sendAll sends msg to every active device with the current badge count,
// logging each send and disabling devices their provider says are gone.
func (s *Service) sendAll(ctx context.Context, owner kernel.OwnerID, msg Message) (int, error) {
	devices, err := s.repo.ListActiveDevices(ctx, owner)
	if err != nil || len(devices) == 0 {
		return 0, err
	}
	if msg.Badge, err = s.counter.NeedsYou(ctx, owner); err != nil {
		return 0, err
	}
	sent := 0
	var errs []error
	for i := range devices {
		if live, err := s.stillSignedIn(ctx, &devices[i]); err != nil || !live {
			if err != nil {
				errs = append(errs, err)
			}
			continue
		}
		ok, err := s.sendOne(ctx, &devices[i], msg)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if ok {
			sent++
		}
	}
	return sent, errors.Join(errs...)
}

// sendOne sends msg to one device and logs it; true if it was delivered.
func (s *Service) sendOne(ctx context.Context, d *notifydomain.Device, msg Message) (bool, error) {
	sender, ok := s.senders[d.Provider]
	if !ok {
		return false, nil // provider turned off since the device registered
	}
	now := s.clock.Now()
	entry := &notifydomain.Entry{ID: kernel.NewID("n"), Owner: d.Owner, DeviceID: d.ID, Provider: d.Provider, Kind: msg.Kind,
		Title: msg.Title, Body: msg.Body, ThreadID: msg.ThreadID, Status: notifydomain.StatusSent, CreatedAt: now}
	sctx, cancel := context.WithTimeout(ctx, SendTimeout)
	res, err := sender.Send(sctx, d.Token, msg)
	cancel()
	switch {
	case err != nil:
		entry.Status, entry.Error = notifydomain.StatusFailed, err.Error()
	case res.Gone:
		entry.Status, entry.Error = notifydomain.StatusFailed, "device no longer registered; disabled"
		d.DisabledAt = &now
	default:
		d.LastOKAt = now
	}
	if err := s.repo.UpdateDevice(ctx, d); err != nil {
		return false, err
	}
	if err := s.repo.CreateNotification(ctx, entry); err != nil {
		return false, err
	}
	if entry.Status == notifydomain.StatusFailed {
		s.log.Warn("notification failed", "device", d.ID, "provider", d.Provider, "error", entry.Error)
	}
	return entry.Status == notifydomain.StatusSent, nil
}
