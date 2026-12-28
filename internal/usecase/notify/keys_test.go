package notify_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
)

// phones is a push provider that keeps what reached which device.
type phones struct {
	mu  sync.Mutex
	got map[string][]notify.Message
}

func (*phones) Provider() string { return notify.ProviderRelay }

func (p *phones) Send(_ context.Context, token json.RawMessage, m notify.Message) (notify.Result, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.got == nil {
		p.got = map[string][]notify.Message{}
	}
	name := strings.Trim(string(token), `"`)
	p.got[name] = append(p.got[name], m)
	return notify.Result{}, nil
}

func (p *phones) reached() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []string
	for name := range p.got {
		out = append(out, name)
	}
	slices.Sort(out)
	p.got = nil
	return out
}

// beforeSend runs between the list of devices and the first send.
type beforeSend struct{ run func() }

func (b *beforeSend) NeedsYou(context.Context, kernel.OwnerID) (int, error) {
	if b.run != nil {
		b.run()
	}
	return 3, nil
}

type keyPush struct {
	*testkit.Env
	svc    *notify.Service
	phones *phones
	before *beforeSend
	owner  kernel.OwnerID
	tokens map[string]string // the sign-in's reference to its token
}

func newKeyPush(t *testing.T) *keyPush {
	e := testkit.New(t)
	k := &keyPush{Env: e, phones: &phones{}, before: &beforeSend{}, tokens: map[string]string{}}
	k.owner, _ = e.Owner(t)
	k.svc = notify.NewService(notify.Deps{Repo: e.Store.Notify(), Senders: []notify.Sender{k.phones}, Describe: usecase.Describer(e.Library, e.Sharing),
		Counter: k.before, Events: e.Store.Events(), Clock: e.Clock, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), SignIns: e.Access})
	return k
}

func (k *keyPush) signIn(t *testing.T) string {
	t.Helper()
	tok, err := k.SignIn(k.owner)
	if err != nil {
		t.Fatal(err)
	}
	p, err := k.Access.Authenticate(ctx, tok)
	if err != nil {
		t.Fatal(err)
	}
	k.tokens[p.SignIn()] = tok
	return p.SignIn()
}

func (k *keyPush) register(t *testing.T, signIn, name string, keys bool) string {
	t.Helper()
	out, err := k.svc.Register(ctx, k.owner, signIn, notify.DeviceInput{Provider: notify.ProviderRelay, Token: json.RawMessage(`"` + name + `"`), Name: name, Keys: keys})
	if err != nil {
		t.Fatal(err)
	}
	return out.DeviceID
}

func (k *keyPush) ask(t *testing.T, signIns ...string) (int, []string) {
	t.Helper()
	n, err := k.svc.KeyRequested(ctx, k.owner, "kr_1", signIns)
	if err != nil {
		t.Fatal(err)
	}
	return n, k.phones.reached()
}

// Only a phone that shows such requests, and that is signed in as one of those
// who allowed the computer, hears of it.
func TestAKeyRequestReachesOnlyPhonesThatAllowedTheComputer(t *testing.T) {
	k := newKeyPush(t)
	allowed, old, other := k.signIn(t), k.signIn(t), k.signIn(t)
	k.register(t, allowed, "allowed", true)
	k.register(t, old, "old-app", false)
	k.register(t, other, "other", true)
	k.register(t, "", "nobody", true)
	if n, got := k.ask(t, allowed, old, ""); n != 1 || !slices.Equal(got, []string{"allowed"}) {
		t.Errorf("%d sent, to %v", n, got)
	}
	if n, got := k.ask(t); n != 0 || got != nil {
		t.Errorf("nobody allowed it: %d sent, to %v", n, got)
	}
	k.register(t, allowed, "allowed", false) // the same phone, its app put back
	if n, got := k.ask(t, allowed); n != 0 || got != nil {
		t.Errorf("an app that shows none: %d sent, to %v", n, got)
	}
	k.register(t, other, "allowed", true) // the same phone, signed in as somebody else
	if n, got := k.ask(t, allowed); n != 0 || got != nil {
		t.Errorf("another sign-in: %d sent, to %v", n, got)
	}
}

func TestAKeyRequestIsNotSentAfterSignOut(t *testing.T) {
	k := newKeyPush(t)
	in := k.signIn(t)
	k.register(t, in, "phone", true)
	if err := k.Signin.Signout(ctx, k.tokens[in]); err != nil {
		t.Fatal(err)
	}
	if n, got := k.ask(t, in); n != 0 || got != nil {
		t.Errorf("%d sent, to %v", n, got)
	}
}

// What a phone says of itself counts as it is when its turn comes.
func TestAKeyRequestLooksAtThePhoneAgainBeforeItSends(t *testing.T) {
	for name, change := range map[string]func(*testing.T, *keyPush, string){
		"no keys any more":     func(t *testing.T, k *keyPush, in string) { k.register(t, in, "phone", false) },
		"signed in as another": func(t *testing.T, k *keyPush, _ string) { k.register(t, k.signIn(t), "phone", true) },
		"turned off": func(t *testing.T, k *keyPush, in string) {
			if err := k.svc.Remove(ctx, k.owner, k.register(t, in, "phone", true)); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			k := newKeyPush(t)
			in := k.signIn(t)
			k.register(t, in, "phone", true)
			k.before.run = func() { change(t, k, in) }
			if n, got := k.ask(t, in); n != 0 || got != nil {
				t.Errorf("%d sent, to %v", n, got)
			}
		})
	}
}

// Nothing the agent wrote leaves the server: only that there is a request.
func TestAKeyRequestSaysOnlyThatThereIsOne(t *testing.T) {
	k := newKeyPush(t)
	in := k.signIn(t)
	k.register(t, in, "phone", true)
	set := notifydomain.DefaultPreferences()
	set.Shows, set.PrivateTitles = notifydomain.ShowsEverything, false
	if _, err := k.svc.SaveSettings(ctx, k.owner, set); err != nil {
		t.Fatal(err)
	}
	if _, err := k.svc.KeyRequested(ctx, k.owner, "kr_1", []string{in}); err != nil {
		t.Fatal(err)
	}
	m := k.phones.got["phone"][0]
	got := fmt.Sprint(m.Kind, "|", m.ThreadID, "|", m.Badge, "|", m.Titled, "|", m.URL, "|", m.Title, "|", m.Body, "|", m.Data)
	if want := "key|kr_1|3|false||An agent asks for a key|Open the request to answer.|map[id:kr_1 kind:key]"; got != want {
		t.Errorf("sent %s, want %s", got, want)
	}
	log, err := k.svc.Log(ctx, k.owner)
	if err != nil || len(log.Items) != 1 || log.Items[0].Kind != "key" || log.Items[0].Title != m.Title {
		t.Errorf("%+v, %v", log, err)
	}
}

// A request is over within minutes: during quiet hours it is left out, and no
// summary speaks of it later.
func TestAKeyRequestKeepsQuietHours(t *testing.T) {
	k := newKeyPush(t)
	in := k.signIn(t)
	k.register(t, in, "phone", true)
	set := notifydomain.DefaultPreferences()
	hour := k.Clock.Now().UTC()
	set.Quiet = notifydomain.QuietHours{On: true, Start: hour.Add(-60e9).Format("15:04"), End: hour.Add(3600e9).Format("15:04"), TimeZone: "UTC"}
	if _, err := k.svc.SaveSettings(ctx, k.owner, set); err != nil {
		t.Fatal(err)
	}
	if n, got := k.ask(t, in); n != 0 || got != nil {
		t.Errorf("%d sent, to %v", n, got)
	}
	if held, err := k.Store.Notify().CountHeld(ctx, k.owner); err != nil || held != 0 {
		t.Errorf("%d held, %v", held, err)
	}
}

// broken is a push provider with a fault for one phone.
type broken struct{ *phones }

func (b broken) Send(ctx context.Context, token json.RawMessage, m notify.Message) (notify.Result, error) {
	if string(token) == `"broken"` {
		panic("the token of a phone")
	}
	return b.phones.Send(ctx, token, m)
}

// A fault in one phone's send ends neither the server nor the other sends, and
// what it says goes no further.
func TestAFaultInOneSendKeepsTheOthers(t *testing.T) {
	k := newKeyPush(t)
	k.svc = notify.NewService(notify.Deps{Repo: k.Store.Notify(), Senders: []notify.Sender{broken{k.phones}}, Describe: usecase.Describer(k.Library, k.Sharing),
		Counter: k.before, Events: k.Store.Events(), Clock: k.Clock, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), SignIns: k.Access})
	one, two := k.signIn(t), k.signIn(t)
	k.register(t, one, "broken", true)
	k.register(t, two, "works", true)
	n, err := k.svc.KeyRequested(ctx, k.owner, "kr_1", []string{one, two})
	if got := k.phones.reached(); n != 1 || !slices.Equal(got, []string{"works"}) {
		t.Errorf("%d told, reached %v, want the phone that works", n, got)
	}
	if err == nil || strings.Contains(err.Error(), "token of a phone") {
		t.Errorf("the error is %v, want one that repeats nothing", err)
	}
}
