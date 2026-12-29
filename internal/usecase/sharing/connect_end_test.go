package sharing_test

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// A connection by code that can't finish ends in words that say what to do.

// codeLink carries a connection by code to the Public source, and can lose
// the answer to a check or hold the first one.
type codeLink struct {
	to      *sharing.Service
	lose    bool
	polls   atomic.Int32
	arrived chan struct{}
	hold    chan struct{}
}

func (l *codeLink) ResolveAPI(_ context.Context, web string) (string, error) { return web, nil }

func (l *codeLink) RequestConnection(ctx context.Context, _, name string) (sharing.ConnectionRequestOutput, error) {
	return l.to.RequestConnection(ctx, name, "203.0.113.7", false)
}

func (l *codeLink) PollConnection(ctx context.Context, _, id, secret string) (sharing.ConnectionPollOutput, error) {
	if l.polls.Add(1) == 1 && l.arrived != nil {
		close(l.arrived)
		<-l.hold
	}
	out, err := l.to.PollConnection(ctx, id, secret)
	if err == nil && l.lose {
		l.lose = false
		return sharing.ConnectionPollOutput{}, kernel.Unavailable("can't reach the source: the answer was lost")
	}
	return out, err
}

func (f *fixture) serviceWith(l *codeLink, base string) *sharing.Service {
	return sharing.NewService(sharing.Deps{Store: f.Store.Sharing(), Artifacts: f.Library, Files: f.Files, Connector: l,
		Renderer: testkit.Markdown{}, Accounts: f.Accounts, Clock: f.Clock, Publisher: f.Bus, BaseURL: base, AllowLoopback: true})
}

// connecting is Ana's own server with a code the Public source's owner confirmed.
func connecting(t *testing.T) (*fixture, *sharing.Service, *codeLink, string) {
	t.Helper()
	f := setup(t)
	l := &codeLink{to: f.Sharing}
	home := f.serviceWith(l, "https://home.test")
	st, err := home.StartConnection(ctx, f.ana, teamURL, "Home")
	must(t, err)
	_, err = f.Sharing.ApproveConnection(ctx, f.ana, "ana", st.Code)
	must(t, err)
	return f, home, l, st.ID
}

func wantStartAgain(t *testing.T, err error, what string) {
	t.Helper()
	wantKind(t, err, kernel.KindConflict, what)
	if !strings.Contains(err.Error(), "connecting to team.test did not finish") || kernelFix(err) != "start connecting again" ||
		strings.Contains(err.Error(), "key") || strings.Contains(err.Error(), "cr_") {
		t.Fatalf("%s: %v (fix %q)", what, err, kernelFix(err))
	}
}

func TestConnectingEndsWhenTheAnswerWithTheKeyWasLost(t *testing.T) {
	f, home, l, id := connecting(t)
	l.lose = true
	_, err := home.ConnectionStatus(ctx, f.ana, id)
	wantKind(t, err, kernel.KindUnavailable, "the check whose answer was lost")
	_, err = home.ConnectionStatus(ctx, f.ana, id)
	wantStartAgain(t, err, "the check after the key was given away")
	_, err = home.ConnectionStatus(ctx, f.ana, id)
	wantStartAgain(t, err, "a later check")
	if n := l.polls.Load(); n != 2 {
		t.Fatalf("the source was asked %d times, want no more after the connection ended", n)
	}
	hosts, err := home.Hosts(ctx, f.ana)
	must(t, err)
	if len(hosts.Hosts) != 0 {
		t.Fatalf("a source was added without its key: %+v", hosts.Hosts)
	}
}

func TestConnectingEndsWhenTheSourceForgotTheRequest(t *testing.T) {
	f, home, l, id := connecting(t)
	l.to = f.serviceWith(nil, f.BaseURL) // the source restarted: its waiting requests are gone
	_, err := home.ConnectionStatus(ctx, f.ana, id)
	wantStartAgain(t, err, "a check after the source restarted")
}

// Two tabs wait for one connection: only one asks the source at a time, so
// the one key is not given to a check that then has nothing.
func TestTwoChecksAtOnceConnectOnce(t *testing.T) {
	f, home, l, id := connecting(t)
	l.arrived, l.hold = make(chan struct{}), make(chan struct{})
	type result struct {
		out sharing.StartConnectionOutput
		err error
	}
	first := make(chan result)
	go func() {
		out, err := home.ConnectionStatus(ctx, f.ana, id)
		first <- result{out, err}
	}()
	<-l.arrived
	second, err := home.ConnectionStatus(ctx, f.ana, id)
	close(l.hold)
	got := <-first
	must(t, got.err)
	must(t, err)
	if second.Status != sharing.ConnPending || got.out.Status != sharing.ConnConnected || l.polls.Load() != 1 {
		t.Fatalf("first %q, second %q, the source asked %d times", got.out.Status, second.Status, l.polls.Load())
	}
	after, err := home.ConnectionStatus(ctx, f.ana, id)
	must(t, err)
	hosts, err := home.Hosts(ctx, f.ana)
	must(t, err)
	if after.Status != sharing.ConnConnected || len(hosts.Hosts) != 1 {
		t.Fatalf("afterwards %q with %d sources", after.Status, len(hosts.Hosts))
	}
}

// pageLink names a page of its choice as where to confirm.
type pageLink struct {
	codeLink
	page string
}

func (l *pageLink) RequestConnection(ctx context.Context, api, name string) (sharing.ConnectionRequestOutput, error) {
	out, err := l.codeLink.RequestConnection(ctx, api, name)
	out.ConfirmURL = l.page
	return out, err
}

// The page to confirm on is the other server's word, and the apps open it:
// it has to be a web address. It may be on another host than the one typed,
// as a server's web app may have its own.
func TestAConnectionIsConfirmedOnAWebPage(t *testing.T) {
	f := setup(t)
	for page, ok := range map[string]bool{
		"https://app.team.test/connect?code=1":   true,
		"http://192.168.1.5:7380/connect?code=1": true,
		"":                                       false,
		"/connect":                               false,
		"https:///connect":                       false,
		"tel:123":                                false,
		"cadenza://add-source?url=https://x.test":        false,
		"javascript:alert(1)":                            false,
		"https://team.test/" + strings.Repeat("a", 5000): false,
	} {
		l := &pageLink{codeLink: codeLink{to: f.Sharing}, page: page}
		home := sharing.NewService(sharing.Deps{Store: f.Store.Sharing(), Artifacts: f.Library, Files: f.Files, Connector: l,
			Renderer: testkit.Markdown{}, Accounts: f.Accounts, Clock: f.Clock, Publisher: f.Bus, BaseURL: "https://home.test", AllowLoopback: true})
		st, err := home.StartConnection(ctx, f.ana, teamURL, "Home")
		if ok {
			if err != nil || st.ConfirmURL != page {
				t.Errorf("%.60s: %+v, %v", page, st, err)
			}
			continue
		}
		wantKind(t, err, kernel.KindInvalid, page)
	}
}

type connectionAnswer struct {
	codeLink
	answer sharing.ConnectionRequestOutput
}

func (a *connectionAnswer) RequestConnection(context.Context, string, string) (sharing.ConnectionRequestOutput, error) {
	return a.answer, nil
}

func TestConnectionLastsAtMostTenLocalMinutes(t *testing.T) {
	clock := kernel.NewFakeClock(time.Unix(1, 0))
	peer := &connectionAnswer{answer: sharing.ConnectionRequestOutput{ConfirmURL: teamURL + "/connect?code=1", Expires: clock.Now().Add(2 * sharing.ConnectionTTL)}}
	home := sharing.NewService(sharing.Deps{Clock: clock, Connector: peer})
	st, err := home.StartConnection(ctx, "owner", teamURL, "Home")
	must(t, err)
	if got := st.Expires.Sub(clock.Now()); got != sharing.ConnectionTTL {
		t.Fatalf("lifetime = %s", got)
	}
}

func TestConnectionKeepsOnlyASmallAnswer(t *testing.T) {
	peer := &connectionAnswer{answer: sharing.ConnectionRequestOutput{Secret: strings.Repeat("a", 32<<10)}}
	home := sharing.NewService(sharing.Deps{Clock: kernel.NewFakeClock(time.Unix(1, 0)), Connector: peer})
	if _, err := home.StartConnection(ctx, "owner", teamURL, "Home"); err == nil {
		t.Fatal("accepted a large connection answer")
	}
}

// The two servers' clocks differ: the source says when its code is over, and
// this server doesn't call it expired by itself.
func TestConnectingWorksWhenTheTwoClocksDiffer(t *testing.T) {
	for _, off := range []time.Duration{-24 * time.Hour, -15 * time.Minute, 15 * time.Minute, 24 * time.Hour} {
		t.Run(off.String(), func(t *testing.T) {
			f := setup(t)
			clock := kernel.NewFakeClock(f.Clock.Now().Add(off))
			home := sharing.NewService(sharing.Deps{Clock: clock, Connector: &codeLink{to: f.Sharing}, AllowLoopback: true, Store: f.Store.Sharing()})
			st, err := home.StartConnection(ctx, f.ana, teamURL, "Home")
			must(t, err)
			if st, err = home.ConnectionStatus(ctx, f.ana, st.ID); err != nil || st.Status != sharing.ConnPending {
				t.Errorf("%+v, %v", st, err)
			}
			if got := st.Expires.Sub(clock.Now()); got != sharing.ConnectionTTL {
				t.Errorf("it lasts %v", got)
			}
		})
	}
}
