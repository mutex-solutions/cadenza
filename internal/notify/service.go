package notify

import (
	"context"
	"encoding/json"
	"log/slog"
	"sort"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Deps are what the notification service needs.
type Deps struct {
	Repo     Repo
	Senders  []Sender // one per push provider
	Describe Describer
	Counter  Counter
	Clock    kernel.Clock
	Log      *slog.Logger
	// VAPIDPublicKey is given to browsers when Web Push is on.
	VAPIDPublicKey string
	// RelayURL and RelayServer are given to the phone apps when the push
	// relay is on (spec.PushConfig).
	RelayURL, RelayServer string
}

// Service sends notifications only when the owner is needed (plan D14).
type Service struct {
	repo     Repo
	senders  map[string]Sender
	describe Describer
	counter  Counter
	clock    kernel.Clock
	log      *slog.Logger
	config   spec.PushConfig
}

// NewService returns the notification service.
func NewService(d Deps) *Service {
	s := &Service{repo: d.Repo, senders: map[string]Sender{}, describe: d.Describe, counter: d.Counter, clock: d.Clock, log: d.Log}
	s.config = spec.PushConfig{Providers: []string{}}
	for _, snd := range d.Senders {
		s.senders[snd.Provider()] = snd
		s.config.Providers = append(s.config.Providers, snd.Provider())
	}
	sort.Strings(s.config.Providers)
	if _, ok := s.senders["webpush"]; ok {
		s.config.VAPIDPublicKey = d.VAPIDPublicKey
	}
	if _, ok := s.senders["relay"]; ok {
		s.config.RelayURL, s.config.RelayServer = d.RelayURL, d.RelayServer
	}
	return s
}

// Config tells the apps which providers they may register with.
func (s *Service) Config() spec.PushConfig {
	out := s.config
	out.Providers = append([]string(nil), s.config.Providers...)
	return out
}

// Register adds a device, or re-enables and renames one with the same token.
func (s *Service) Register(ctx context.Context, owner kernel.OwnerID, in spec.DeviceInput) (spec.DeviceOutput, error) {
	if _, ok := s.senders[in.Provider]; !ok {
		return spec.DeviceOutput{}, kernel.Invalid("push provider %q is not enabled on this server", in.Provider).
			WithFix("enabled providers: %s", strings.Join(s.config.Providers, ", "))
	}
	if len(in.Token) == 0 || len(in.Token) > 4096 || !json.Valid(in.Token) {
		return spec.DeviceOutput{}, kernel.Invalid("the device token must be JSON of at most 4 KB")
	}
	name := strings.TrimSpace(in.Name)
	if len(name) > 64 {
		name = name[:64]
	}
	now := s.clock.Now()
	d, err := s.repo.GetDeviceByToken(ctx, owner, in.Provider, in.Token)
	switch {
	case err == nil:
		d.Name, d.DisabledAt, d.LastOKAt = name, nil, now
		return spec.DeviceOutput{DeviceID: d.ID}, s.repo.UpdateDevice(ctx, d)
	case !kernel.Is(err, kernel.KindNotFound):
		return spec.DeviceOutput{}, err
	}
	d = &Device{ID: kernel.NewID("d"), Owner: owner, Provider: in.Provider, Token: in.Token, Name: name, CreatedAt: now, LastOKAt: now}
	return spec.DeviceOutput{DeviceID: d.ID}, s.repo.CreateDevice(ctx, d)
}

// Devices lists active devices, without their tokens.
func (s *Service) Devices(ctx context.Context, owner kernel.OwnerID) (spec.DeviceList, error) {
	ds, err := s.repo.ListActiveDevices(ctx, owner)
	if err != nil {
		return spec.DeviceList{}, err
	}
	out := spec.DeviceList{Devices: []spec.Device{}}
	for _, d := range ds {
		out.Devices = append(out.Devices, spec.Device{ID: d.ID, Provider: d.Provider, Name: d.Name,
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
func (s *Service) Log(ctx context.Context, owner kernel.OwnerID) (spec.NotificationLog, error) {
	es, err := s.repo.ListNotifications(ctx, owner, 100)
	if err != nil {
		return spec.NotificationLog{}, err
	}
	out := spec.NotificationLog{Items: []spec.NotificationEntry{}}
	for _, e := range es {
		out.Items = append(out.Items, spec.NotificationEntry{ID: e.ID, Device: e.DeviceID, Provider: e.Provider, Kind: e.Kind,
			Title: e.Title, Body: e.Body, Status: e.Status, Error: e.Error, CreatedAt: kernel.Millis(e.CreatedAt)})
	}
	return out, nil
}

// Test sends a test notification to every device and reports how many got it.
// It ignores quiet hours: you asked for it.
func (s *Service) Test(ctx context.Context, owner kernel.OwnerID) (sent int, err error) {
	return s.sendAll(ctx, owner, Message{Kind: spec.NotifyTest, Title: "Cadenza", Body: "Test notification: this device will get Cadenza alerts.", URL: "/"})
}

// Settings returns the owner's notification settings, or the defaults.
func (s *Service) Settings(ctx context.Context, owner kernel.OwnerID) (spec.NotificationSettings, error) {
	set, err := s.settings(ctx, owner)
	return set.NotificationSettings, err
}

// SaveSettings checks and stores the owner's notification settings.
func (s *Service) SaveSettings(ctx context.Context, owner kernel.OwnerID, in spec.NotificationSettings) (spec.NotificationSettings, error) {
	set, err := NewSettings(in)
	if err != nil {
		return spec.NotificationSettings{}, err
	}
	raw, err := json.Marshal(set.NotificationSettings)
	if err != nil {
		return spec.NotificationSettings{}, kernel.Internal(err, "encode notification settings")
	}
	return set.NotificationSettings, s.repo.SaveNotifySettings(ctx, owner, raw, s.clock.Now())
}

func (s *Service) settings(ctx context.Context, owner kernel.OwnerID) (Settings, error) {
	in := DefaultSettings()
	raw, err := s.repo.GetNotifySettings(ctx, owner)
	switch {
	case kernel.Is(err, kernel.KindNotFound):
	case err != nil:
		return Settings{}, err
	default:
		if err := json.Unmarshal(raw, &in); err != nil {
			return Settings{}, kernel.Internal(err, "read notification settings")
		}
	}
	return NewSettings(in)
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
	for i := range devices {
		ok, err := s.sendOne(ctx, &devices[i], msg)
		if err != nil {
			return sent, err
		}
		if ok {
			sent++
		}
	}
	return sent, nil
}

// sendOne sends msg to one device and logs it; true if it was delivered.
func (s *Service) sendOne(ctx context.Context, d *Device, msg Message) (bool, error) {
	sender, ok := s.senders[d.Provider]
	if !ok {
		return false, nil // provider turned off since the device registered
	}
	now := s.clock.Now()
	entry := &Entry{ID: kernel.NewID("n"), Owner: d.Owner, DeviceID: d.ID, Provider: d.Provider, Kind: msg.Kind, Title: msg.Title,
		Body: msg.Body, ThreadID: msg.ThreadID, Status: StatusSent, CreatedAt: now}
	res, err := sender.Send(ctx, d.Token, msg)
	switch {
	case err != nil:
		entry.Status, entry.Error = StatusFailed, err.Error()
	case res.Gone:
		entry.Status, entry.Error = StatusFailed, "device no longer registered; disabled"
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
	if entry.Status == StatusFailed {
		s.log.Warn("notification failed", "device", d.ID, "provider", d.Provider, "error", entry.Error)
	}
	return entry.Status == StatusSent, nil
}
