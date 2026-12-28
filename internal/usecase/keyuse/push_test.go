package keyuse_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase"
	"github.com/mutex-solutions/cadenza/internal/usecase/keyuse"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
)

// told are phones that answer once their gate is open, or give up with ctx.
type told struct {
	gate chan struct{}
	mu   sync.Mutex
	ids  []string
	gone []error
}

func (p *told) KeyRequested(ctx context.Context, owner kernel.OwnerID, id string, signIns []string) (int, error) {
	select {
	case <-p.gate:
	case <-ctx.Done():
		p.mu.Lock()
		defer p.mu.Unlock()
		p.gone = append(p.gone, ctx.Err())
		return 0, ctx.Err()
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ids = append(p.ids, fmt.Sprint(owner, " ", id, " ", strings.Join(signIns, ",")))
	return 1, nil
}

func (p *told) sorted() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Sorted(slices.Values(p.ids))
}

func logTo(b *bytes.Buffer) *slog.Logger { return slog.New(slog.NewTextHandler(b, nil)) }

// The agent's call ends right after it asked. Its phones are told all the same,
// and whoever stops the server waits for what is under way.
func TestPhonesAreToldAfterTheCallIsOver(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		phones := &told{gate: make(chan struct{})}
		push := keyuse.NewPhonePush(phones, logTo(&bytes.Buffer{}))
		call, over := context.WithCancel(t.Context())
		push.KeyRequested(call, "o_1", "kr_1", []string{"d_1", "d_2"}) // returns, or synctest finds a deadlock
		over()
		run, stop := context.WithCancel(t.Context())
		stopped := false
		go func() { push.Run(run); stopped = true }()
		synctest.Wait()
		if got := phones.sorted(); got != nil {
			t.Fatalf("told %v before the phones answered", got)
		}
		close(phones.gate)
		synctest.Wait()
		if got := phones.sorted(); !slices.Equal(got, []string{"o_1 kr_1 d_1,d_2"}) {
			t.Errorf("told %v", got)
		}
		stop()
		synctest.Wait()
		if !stopped {
			t.Error("Run goes on after its server stopped")
		}
	})
}

func TestRunWaitsForTheSendsItStarted(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		hold := make(chan struct{})
		push := keyuse.NewPhonePush(phonesFunc(func(context.Context, string) error { <-hold; return nil }), logTo(&bytes.Buffer{}))
		run, stop := context.WithCancel(t.Context())
		stopped := make(chan struct{})
		go func() { push.Run(run); close(stopped) }()
		push.KeyRequested(t.Context(), "o_1", "kr_1", nil)
		synctest.Wait()
		stop()
		synctest.Wait()
		select {
		case <-stopped:
			t.Error("Run returned while a send was under way")
		default:
		}
		close(hold)
		<-stopped
	})
}

type phonesFunc func(ctx context.Context, id string) error

func (f phonesFunc) KeyRequested(ctx context.Context, _ kernel.OwnerID, id string, _ []string) (int, error) {
	return 0, f(ctx, id)
}

// Phones that never answer hold a place for half a minute, no longer.
func TestTellingPhonesEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		phones := &told{gate: make(chan struct{})}
		var log bytes.Buffer
		push := keyuse.NewPhonePush(phones, logTo(&log))
		run, stop := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() { push.Run(run); close(done) }()
		push.KeyRequested(t.Context(), "o_1", "kr_1", []string{"d_1"})
		time.Sleep(31 * time.Second)
		synctest.Wait()
		if len(phones.gone) != 1 || !errors.Is(phones.gone[0], context.DeadlineExceeded) {
			t.Errorf("after 31 seconds: %v, want the send given up", phones.gone)
		}
		stop()
		<-done
		if said := log.String(); !strings.Contains(said, "kr_1") || strings.Contains(said, "d_1") {
			t.Errorf("the log says %s, want the request and no sign-in", said)
		}
	})
}

// A fault while telling one phone ends neither the server nor the pushes after
// it, gives its place back, and the log repeats nothing of it.
func TestAFaultWhileTellingPhonesEndsNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var told []string
		var log bytes.Buffer
		push := keyuse.NewPhonePush(phonesFunc(func(_ context.Context, id string) error {
			if told = append(told, id); id != "kr_last" {
				panic("the token of a phone")
			}
			return nil
		}), logTo(&log))
		run, stop := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() { push.Run(run); close(done) }()
		for i := range 5 { // one more than an account may have at once
			id := fmt.Sprintf("kr_%d", i)
			if i == 4 {
				id = "kr_last"
			}
			push.KeyRequested(t.Context(), "o_1", id, nil)
			synctest.Wait()
		}
		stop()
		<-done
		if !slices.Equal(told, []string{"kr_0", "kr_1", "kr_2", "kr_3", "kr_last"}) {
			t.Errorf("told of %v", told)
		}
		if said := log.String(); strings.Count(said, "panicked") != 4 || !strings.Contains(said, "kr_0") || strings.Contains(said, "token of a phone") {
			t.Errorf("the log says %s", said)
		}
	})
}

// One account takes no more than its share of the room, all of them no more
// than there is, and what is done gives its place back.
func TestPhonesAreToldOfOnlySoManyAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		phones := &told{gate: make(chan struct{})}
		var log bytes.Buffer
		push := keyuse.NewPhonePush(phones, logTo(&log))
		run, stop := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() { push.Run(run); close(done) }()
		defer func() { stop(); <-done }()
		for i := range 20 {
			for n := range 5 {
				push.KeyRequested(t.Context(), kernel.OwnerID(fmt.Sprintf("o_%02d", i)), fmt.Sprintf("kr_%02d_%d", i, n), nil)
			}
		}
		synctest.Wait()
		close(phones.gate)
		synctest.Wait()
		got := phones.sorted()
		if len(got) != 64 || strings.Contains(strings.Join(got, "\n"), "_4 ") || !strings.HasPrefix(got[63], "o_15 kr_15_3") {
			t.Errorf("%d told, the last %q; want four each of the first sixteen accounts", len(got), got[len(got)-1])
		}
		if n := strings.Count(log.String(), "were not told"); n != 100-64 {
			t.Errorf("%d left out in the log, want %d", n, 100-64)
		}
		push.KeyRequested(t.Context(), "o_00", "kr_again", nil)
		synctest.Wait()
		if got := phones.sorted(); len(got) != 65 {
			t.Errorf("%d told once there was room again, want 65", len(got))
		}
	})
}

// relay is a push provider that keeps what it was given, and may fail.
type relay struct {
	mu   sync.Mutex
	got  []string
	fail error
}

func (*relay) Provider() string { return notify.ProviderRelay }

func (r *relay) Send(_ context.Context, _ json.RawMessage, m notify.Message) (notify.Result, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	raw, err := json.Marshal(m)
	r.got = append(r.got, string(raw)+fmt.Sprint(m))
	return notify.Result{}, errors.Join(err, r.fail)
}

// From an agent's signed request to the phone: neither the push nor the log
// names the address, what the key is called, or a word of the agent.
func TestAPushAndTheLogSayNothingOfTheRequest(t *testing.T) {
	for name, fail := range map[string]error{"delivered": nil, "refused": errors.New("the relay is away")} {
		t.Run(name, func(t *testing.T) {
			e := testkit.New(t)
			owner, _ := e.Owner(t)
			tok, err := e.SignIn(owner)
			must(t, err)
			p, err := e.Access.Authenticate(t.Context(), tok)
			must(t, err)
			var log bytes.Buffer
			sender := &relay{fail: fail}
			phones := notify.NewService(notify.Deps{Repo: e.Store.Notify(), Senders: []notify.Sender{sender}, Describe: usecase.Describer(e.Library, e.Sharing),
				Counter: e.Library, Events: e.Store.Events(), Clock: e.Clock, Log: logTo(&log), SignIns: e.Access})
			_, err = phones.Register(t.Context(), owner, p.SignIn(), notify.DeviceInput{Provider: notify.ProviderRelay, Token: json.RawMessage(`"phone"`), Name: "phone", Keys: true})
			must(t, err)

			w := newWorld()
			told := make(chan struct{})
			push := keyuse.NewPhonePush(sameOwner{phones, owner, told}, logTo(&log))
			w.svc = keyuse.NewService(keyuse.Deps{Store: w.mem, Clock: kernel.NewFakeClock(start), Push: push, Server: server})
			_, err = w.svc.PairHelper(t.Context(), agent, w.text("pair"), w.text("pair_sig"))
			must(t, err)
			_, err = w.svc.Approve(t.Context(), keyuse.Person{Owner: "o_1", SignIn: p.SignIn()}, "m_1", keyuse.Approval{Helper: w.helper.ID(), Round: 1, Warn: "no"})
			must(t, err)
			for range 3 { // a repeated ask is the same request, and no other push
				_, err = w.svc.Ask(t.Context(), agent, w.text("request"), w.text("request_sig"))
				must(t, err)
			}
			run, stop := context.WithCancel(t.Context())
			done := make(chan struct{})
			go func() { push.Run(run); close(done) }()
			<-told
			stop()
			<-done

			if len(sender.got) != 1 || !strings.Contains(sender.got[0], w.text("id")) {
				t.Fatalf("sent %v, want one push with the request's id", sender.got)
			}
			var asked struct {
				Address, Profile, Machine         string
				Fields                            []struct{ Label string }
				SaysAgent, SaysTask, SaysWhy, Key string
			}
			raw := strings.NewReplacer("says_agent", "SaysAgent", "says_task", "SaysTask", "says_why", "SaysWhy").Replace(w.text("request"))
			must(t, json.Unmarshal([]byte(raw), &asked))
			said := sender.got[0] + log.String()
			for _, word := range []string{asked.Address, "npmjs", asked.Fields[0].Label, asked.SaysAgent, asked.SaysTask, asked.SaysWhy, asked.Key, w.text("request_sig"), tok} {
				if word != "" && strings.Contains(said, word) {
					t.Errorf("%q is in the push or the log", word)
				}
			}
			if asked.SaysAgent == "" || asked.SaysWhy == "" {
				t.Error("the example has no words of an agent to look for")
			}
		})
	}
}

// sameOwner tells the phones of a real account once: the examples are signed
// for another account.
type sameOwner struct {
	phones keyuse.Phones
	owner  kernel.OwnerID
	told   chan struct{} // closed after the first
}

func (s sameOwner) KeyRequested(ctx context.Context, _ kernel.OwnerID, id string, signIns []string) (int, error) {
	defer close(s.told)
	return s.phones.KeyRequested(ctx, s.owner, id, signIns)
}
