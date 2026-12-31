package notify

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/textform"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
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

// Service sends notifications only when the owner is needed.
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
	// summaries keeps one quiet-hours summary running per owner in this
	// process, so a concurrent tick cannot finish another's in-flight claim.
	summarySlots chan struct{}
	summariesMu  sync.Mutex
	summaries    map[kernel.OwnerID]bool
	pace         pace
	// prunedHour is the last hour (Unix time of its start) in which old
	// claims were cleared; the hour of the first tick counts as done.
	prunedHour atomic.Int64
	// settingsMu keeps a settings change from being read and saved around
	// another one. One server writes to a database, so this process is enough.
	settingsMu sync.Mutex
	// registerMu does the same for a device's registration, which counts the
	// devices before it adds one.
	registerMu sync.Mutex
}

// NewService returns the notification service.
func NewService(d Deps) *Service {
	s := &Service{repo: d.Repo, senders: map[string]Sender{}, describe: d.Describe, counter: d.Counter, events: d.Events,
		clock: d.Clock, log: d.Log, signIns: d.SignIns, summarySlots: make(chan struct{}, 4), summaries: map[kernel.OwnerID]bool{}}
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

// disabledDevices is how many devices turned off an account keeps, so that one
// coming back gets its row again. Finding a device by its token reads them all.
const disabledDevices = 100

// Register adds a device, or re-enables and renames one with the same token.
// signIn is the sign-in it registers from; the device stops getting
// notifications when that sign-in ends.
func (s *Service) Register(ctx context.Context, owner kernel.OwnerID, signIn string, in DeviceInput) (DeviceOutput, error) {
	if err := s.checkDevice(in); err != nil {
		return DeviceOutput{}, err
	}
	name := kernel.ClipChars(textform.Compose(strings.TrimSpace(in.Name)), 64)
	now := s.clock.Now()
	s.registerMu.Lock()
	defer s.registerMu.Unlock()
	known, err := s.repo.GetDeviceByToken(ctx, owner, in.Provider, in.Token)
	switch {
	case err == nil && known.DisabledAt == nil:
		return DeviceOutput{DeviceID: known.ID}, s.repo.EnableDevice(ctx, owner, known.ID, notifydomain.Registration{Name: name, SignIn: signIn, Keys: in.Keys})
	case err != nil && !kernel.Is(err, kernel.KindNotFound):
		return DeviceOutput{}, err
	}
	active, err := s.repo.ListActiveDevices(ctx, owner)
	if err != nil {
		return DeviceOutput{}, err
	}
	// The same sign-in registering again is the same phone or browser with a
	// new token (a relay handle is new each time): it replaces the old one,
	// so one test doesn't arrive twice. It keeps when something last arrived,
	// and what the phone said of its other sources, so the badge stays the
	// total until the phone says again.
	active, old, err := s.replaceSameSignIn(ctx, active, signIn, in.Provider, now)
	if err != nil {
		return DeviceOutput{}, err
	}
	if len(active) >= MaxDevices {
		return DeviceOutput{}, kernel.Conflict("this account already gets notifications on %d devices", MaxDevices).
			WithFix("remove a device in Settings → Notifications first")
	}
	id, err := s.turnOn(ctx, known, &notifydomain.Device{ID: kernel.NewID("d"), Owner: owner, Provider: in.Provider, Token: in.Token,
		Name: name, CreatedAt: now, LastOKAt: old.lastOK, SignIn: signIn, Keys: in.Keys})
	if err != nil || old.others == 0 {
		return DeviceOutput{DeviceID: id}, err
	}
	return DeviceOutput{DeviceID: id}, s.repo.SetDeviceBadgeOthers(ctx, owner, id, old.others)
}

// checkDevice refuses a provider this server doesn't have and a token it can't
// send to.
func (s *Service) checkDevice(in DeviceInput) error {
	sender, ok := s.senders[in.Provider]
	if !ok {
		return kernel.Invalid("push provider %q is not enabled on this server", in.Provider).
			WithFix("enabled providers: %s", strings.Join(s.config.Providers, ", "))
	}
	if len(in.Token) == 0 || len(in.Token) > 4096 || !json.Valid(in.Token) {
		return kernel.Invalid("the device token must be JSON of at most 4 KB")
	}
	if v, ok := sender.(TokenValidator); ok {
		return v.ValidateToken(in.Token)
	}
	return nil
}

// turnOn stores the device d, or turns on known, the one that had its token,
// and returns the id it has. known is nil when none had it.
func (s *Service) turnOn(ctx context.Context, known, d *notifydomain.Device) (string, error) {
	if known != nil {
		return known.ID, s.repo.EnableDevice(ctx, d.Owner, known.ID, notifydomain.Registration{Name: d.Name, SignIn: d.SignIn, Keys: d.Keys})
	}
	if err := s.repo.CreateDevice(ctx, d); err != nil {
		return "", err
	}
	return d.ID, s.repo.PruneDevices(ctx, d.Owner, disabledDevices)
}

// replaced is what a new device keeps from the ones it replaces.
type replaced struct {
	others int
	lastOK time.Time // the zero of the stored time when nothing arrived yet
}

// replaceSameSignIn turns off the active devices of one sign-in and
// provider, and returns the ones still active and what the new one keeps.
func (s *Service) replaceSameSignIn(ctx context.Context, active []notifydomain.Device, signIn, provider string, now time.Time) ([]notifydomain.Device, replaced, error) {
	old := replaced{lastOK: kernel.FromMillis(0)}
	if signIn == "" {
		return active, old, nil
	}
	kept := active[:0:0]
	for _, d := range active {
		if d.SignIn != signIn || d.Provider != provider {
			kept = append(kept, d)
			continue
		}
		old.others = max(old.others, d.BadgeOthers)
		if d.LastOKAt.After(old.lastOK) {
			old.lastOK = d.LastOKAt
		}
		if err := s.repo.DisableSignInDevice(ctx, d.Owner, d.ID, signIn, now); err != nil {
			return nil, replaced{}, err
		}
	}
	return kept, old, nil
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
	if _, err := s.repo.GetDevice(ctx, owner, id); err != nil {
		return err
	}
	return s.repo.DisableDevice(ctx, owner, id, s.clock.Now())
}

// MaxBadge is the most a badge counts, as the push relay accepts.
const MaxBadge = 99999

// SetBadgeOthers records what needs the owner on a phone's other sources,
// so this source's pushes badge the app icon with the total.
func (s *Service) SetBadgeOthers(ctx context.Context, owner kernel.OwnerID, id string, n int) error {
	if n < 0 || n > MaxBadge {
		return kernel.Invalid("others must be 0 to %d", MaxBadge)
	}
	return s.repo.SetDeviceBadgeOthers(ctx, owner, id, n)
}

// Log returns recent sends, newest first.
func (s *Service) Log(ctx context.Context, owner kernel.OwnerID) (NotificationLog, error) {
	es, err := s.repo.ListNotifications(ctx, owner, logLines)
	if err != nil {
		return NotificationLog{}, err
	}
	out := NotificationLog{Items: []NotificationEntry{}}
	for _, e := range es {
		if e.Kind == writingKind || e.Kind == commentKind {
			e.Kind = notifydomain.KindShared
		}
		out.Items = append(out.Items, NotificationEntry{ID: e.ID, Device: e.DeviceID, Provider: e.Provider, Kind: e.Kind,
			Title: e.Title, Body: e.Body, Status: e.Status, Error: e.Error, CreatedAt: kernel.Millis(e.CreatedAt)})
	}
	return out, nil
}

// Test sends a test notification to every device and reports how many got it.
// It ignores quiet hours: you asked for it.
func (s *Service) Test(ctx context.Context, owner kernel.OwnerID) (sent int, err error) {
	out, err := s.sendAll(ctx, owner, Message{Kind: notifydomain.KindTest, Title: "Cadenza",
		Body: "Test notification: this device will get Cadenza alerts.", URL: "/"})
	return out.sent, err
}

// sendOutcome separates what a provider accepted from bookkeeping failures:
// a summary that reached a device must not be sent again because logging it
// or updating the device failed afterward.
type sendOutcome struct {
	sent      int // provider accepted and the send was recorded
	delivered int // provider accepted, even if confirmation or recording failed
	attempted int // provider sends attempted
}

// sendAll sends msg to every active device with the current badge count,
// logging each send and disabling devices their provider says are gone.
func (s *Service) sendAll(ctx context.Context, owner kernel.OwnerID, msg Message) (sendOutcome, error) {
	devices, err := s.repo.ListActiveDevices(ctx, owner)
	if err != nil {
		return sendOutcome{}, err
	}
	return s.sendTo(ctx, owner, devices, msg)
}

// sendTo is sendAll for some of the owner's active devices.
func (s *Service) sendTo(ctx context.Context, owner kernel.OwnerID, devices []notifydomain.Device, msg Message) (sendOutcome, error) {
	if len(devices) == 0 {
		return sendOutcome{}, nil
	}
	var err error
	if msg.Badge, err = s.counter.NeedsYou(ctx, owner); err != nil {
		return sendOutcome{}, err
	}
	// Eight sends in flight give even the last of twenty devices a turn
	// within HandleTimeout. Each device is read and checked when its turn starts.
	slots := make(chan struct{}, 8)
	results := make([]oneSend, len(devices))
	errs := make([]error, len(devices))
	var wg sync.WaitGroup
	for i := range devices {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			// One device's fault must not end the server, nor keep the others
			// from hearing.
			defer func() {
				if recover() != nil {
					errs[i] = kernel.Internal(nil, "sending a notification panicked")
				}
			}()
			results[i], errs[i] = s.sendDevice(ctx, owner, devices[i].ID, msg)
		})
	}
	wg.Wait()
	var out sendOutcome
	for i, one := range results {
		if one.attempted {
			out.attempted++
		}
		if one.delivered || one.unknown {
			out.delivered++
		}
		if one.delivered && errs[i] == nil {
			out.sent++
		}
	}
	return out, errors.Join(errs...)
}

// sendDevice sends msg to a device as it is registered now.
func (s *Service) sendDevice(ctx context.Context, owner kernel.OwnerID, id string, msg Message) (oneSend, error) {
	d, err := s.currentDevice(ctx, owner, id)
	if err != nil || d == nil || msg.Kind == notifydomain.KindKey && !showsKeysFor(d, msg.allowed) {
		return oneSend{}, err
	}
	if msg.shared {
		if opens, err := s.describe.Opens(ctx, d.Owner, msg.ThreadID); err != nil || !opens {
			return oneSend{}, err
		}
	}
	return s.sendOne(ctx, d, withBadge(msg, d.BadgeOthers))
}

// withBadge adds what needs the owner on the device's other sources.
func withBadge(msg Message, others int) Message {
	msg.Badge = min(msg.Badge+others, MaxBadge)
	return msg
}

// oneSend is what one device's send did: whether a provider send was tried
// and whether the provider accepted it, apart from bookkeeping errors.
type oneSend struct {
	unknown   bool
	attempted bool
	delivered bool
}

func (s *Service) sendOne(ctx context.Context, d *notifydomain.Device, msg Message) (oneSend, error) {
	sender, ok := s.senders[d.Provider]
	if !ok {
		return oneSend{}, nil // provider turned off since the device registered
	}
	now := s.clock.Now()
	entry := &notifydomain.Entry{ID: kernel.NewID("n"), Owner: d.Owner, DeviceID: d.ID, Provider: d.Provider, Kind: msg.Kind,
		Title: msg.Title, Body: msg.logBody(), ThreadID: msg.ThreadID, Status: notifydomain.StatusSent, CreatedAt: now, DueAt: msg.due}
	if msg.activity != "" {
		entry.Kind = msg.activity
	}
	if ok, first := s.pace.allow(d.Owner, now); !ok {
		// Not sent, but tried: a quiet-hours summary is kept for the next tick.
		return oneSend{attempted: true}, s.notePaced(ctx, entry, first)
	}
	sctx, cancel := context.WithTimeout(ctx, SendTimeout)
	sctx, finish := tracework.Start(sctx, "push.send")
	res, err := sender.Send(sctx, d.Token, msg)
	finish()
	cancel()
	out := oneSend{attempted: true, unknown: errors.Is(err, ErrDeliveryUnknown)}
	var saveErr error
	switch {
	case err != nil:
		entry.Status, entry.Error = notifydomain.StatusFailed, err.Error()
		if msg.retryable(out) {
			entry.QuestionID, entry.Attempt = msg.question, msg.attempt+1
		}
	case res.Gone:
		entry.Status, entry.Error = notifydomain.StatusFailed, "device no longer registered; disabled"
		saveErr = s.repo.DisableDevice(ctx, d.Owner, d.ID, now)
	default:
		out.delivered = true
		saveErr = s.repo.MarkDeviceReached(ctx, d.Owner, d.ID, now)
	}
	if saveErr != nil {
		return out, saveErr
	}
	if entry.Status == notifydomain.StatusFailed && msg.Kind == notifydomain.KindSummary {
		recent, err := s.recentSummaryFailure(ctx, d.Owner, d.ID, now)
		if err != nil {
			return out, err
		}
		if recent {
			return out, nil
		}
	}
	if err := s.repo.CreateNotification(ctx, entry); err != nil {
		return out, err
	}
	if entry.Status == notifydomain.StatusFailed {
		s.log.WarnContext(ctx, "notification failed", "device", d.ID, "provider", d.Provider, "error", cmp.Or(err, errors.New(entry.Error)))
	}
	return out, nil
}

// notePaced records, once a minute for an account, that its notifications
// past SendsPerMinute are not sent: one line in its delivery log and one in
// the server's.
func (s *Service) notePaced(ctx context.Context, entry *notifydomain.Entry, first bool) error {
	if !first {
		return nil
	}
	s.log.WarnContext(ctx, "an account's notifications are past the limit for this minute; the rest are not sent",
		"owner", entry.Owner, "per_minute", SendsPerMinute)
	entry.Status, entry.Error = notifydomain.StatusFailed, "too many notifications in one minute; the rest of this minute's were not sent"
	return s.repo.CreateNotification(ctx, entry)
}

// summaryFailureLogEvery is how often a retried summary may add another
// failed row for one device while a provider is down.
const summaryFailureLogEvery = 15 * time.Minute

// recentSummaryFailure reports whether this device already has a failed
// summary row within the coalescing window.
func (s *Service) recentSummaryFailure(ctx context.Context, owner kernel.OwnerID, deviceID string, now time.Time) (bool, error) {
	last, err := s.repo.LastFailedForDevice(ctx, owner, deviceID, notifydomain.KindSummary)
	if err != nil {
		return false, err
	}
	return !last.IsZero() && now.Sub(last) < summaryFailureLogEvery, nil
}
