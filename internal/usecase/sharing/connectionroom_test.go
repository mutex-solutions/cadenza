package sharing

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// askedSource gives each server that asks a code, and counts them.
type askedSource struct {
	Connector
	clock kernel.Clock
	asked int
}

func (*askedSource) ResolveAPI(_ context.Context, web string) (string, error) { return web, nil }

func (a *askedSource) RequestConnection(context.Context, string, string) (ConnectionRequestOutput, error) {
	a.asked++
	return ConnectionRequestOutput{ID: fmt.Sprint("cr_there", a.asked), ConfirmURL: "https://team.test/connect?code=ABCD-EFGH",
		Expires: a.clock.Now().Add(ConnectionTTL)}, nil
}

func roomService() (*Service, *kernel.FakeClock, *askedSource) {
	clock := kernel.NewFakeClock(time.Unix(1, 0))
	src := &askedSource{clock: clock}
	return NewService(Deps{Clock: clock, Connector: src}), clock, src
}

func wantTryLater(t *testing.T, err error) {
	t.Helper()
	var ke *kernel.Error
	if !errors.As(err, &ke) || ke.Kind != kernel.KindRateLimited || !strings.Contains(ke.Fix, "try again") || ke.RetryAfter <= 0 {
		t.Fatalf("err = %v, want one that says to try again later", err)
	}
}

func (s *Service) mustAsk(t *testing.T) ConnectionRequestOutput {
	t.Helper()
	out, err := s.RequestConnection(t.Context(), "Home", "192.0.2.1", false)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func (s *Service) mustStart(t *testing.T, owner string) string {
	t.Helper()
	out, err := s.StartConnection(t.Context(), kernel.OwnerID(owner), "https://team.test", "Home")
	if err != nil {
		t.Fatal(err)
	}
	return out.ID
}

func TestConnectionCodesAreLong(t *testing.T) {
	s, _, _ := roomService()
	code := s.mustAsk(t).Code
	if len(strings.ReplaceAll(code, "-", "")) != accessdomain.LongCode {
		t.Fatalf("code %q, want %d characters", code, accessdomain.LongCode)
	}
	if _, err := s.PendingConnectionByCode(t.Context(), strings.ToLower(strings.ReplaceAll(code, "-", ""))); err != nil {
		t.Fatalf("typed without its dash: %v", err)
	}
}

func TestFullListOfRequestsKeepsTheOnesThatWait(t *testing.T) {
	s, clock, _ := roomService()
	first := s.mustAsk(t)
	clock.Advance(time.Second)
	refused := s.mustAsk(t)
	for range maxConnRequests - 2 {
		s.mustAsk(t)
	}
	_, err := s.RequestConnection(t.Context(), "Home", "192.0.2.1", false)
	wantTryLater(t, err)
	if err := s.DenyConnection(t.Context(), refused.Code); err != nil {
		t.Fatal(err)
	}
	s.mustAsk(t) // takes the place of the refused one
	if _, err := s.PendingConnectionByCode(t.Context(), first.Code); err != nil {
		t.Fatalf("the oldest waiting request is gone: %v", err)
	}
	_, err = s.RequestConnection(t.Context(), "Home", "192.0.2.1", false)
	wantTryLater(t, err)
	clock.Advance(ConnectionTTL)
	s.mustAsk(t) // only the first one's time is over
	if _, err := s.PollConnection(t.Context(), first.ID, first.Secret); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("the oldest one that was over is still kept: %v", err)
	}
	if n := len(s.conns().requests); n != maxConnRequests || len(s.conns().byCode) != n {
		t.Fatalf("%d requests with %d codes", n, len(s.conns().byCode))
	}
}

func TestConfirmedRequestKeepsItsPlaceUntilItsKeyIsFetched(t *testing.T) {
	now := time.Unix(1, 0)
	r := &connRequest{created: now, status: ConnConnected}
	if r.over(now.Add(ConnectionTTL)) {
		t.Fatal("over before its server had the key")
	}
	r.claimed = true
	if !r.over(now) || (&connRequest{created: now, status: connApproving}).over(now.Add(2*ConnectionTTL)) {
		t.Fatal("a fetched one stays, or one being confirmed goes")
	}
}

func TestOneAccountStartsOnlySoManyConnections(t *testing.T) {
	s, clock, src := roomService()
	first := s.mustStart(t, "ana")
	clock.Advance(time.Second)
	for range maxConnStartsOfOne - 1 {
		s.mustStart(t, "ana")
	}
	asked := src.asked
	_, err := s.StartConnection(t.Context(), "ana", "https://team.test", "Home")
	wantTryLater(t, err)
	if src.asked != asked {
		t.Fatal("the source was asked for a connection that isn't kept")
	}
	s.mustStart(t, "bao")
	if _, ok := s.conns().starts[first]; !ok {
		t.Fatal("a waiting connection was dropped")
	}
	clock.Advance(ConnectionTTL)
	s.mustStart(t, "ana")
	if _, ok := s.conns().starts[first]; ok {
		t.Fatal("the oldest one that was over is still kept")
	}
}

func TestServerStartsOnlySoManyConnections(t *testing.T) {
	s, clock, _ := roomService()
	for i := range maxConnStarts {
		s.mustStart(t, fmt.Sprint("o", i/maxConnStartsOfOne))
	}
	_, err := s.StartConnection(t.Context(), "bao", "https://team.test", "Home")
	wantTryLater(t, err)
	clock.Advance(ConnectionTTL + time.Second)
	s.mustStart(t, "bao")
	if n := len(s.conns().starts); n != maxConnStarts {
		t.Fatalf("%d starts are kept", n)
	}
}

// The addresses of one IPv6 /48 hold a part of the list together. Those of
// other networks, and IPv4 addresses, are not counted with them.
func TestOneNetworkHoldsOnlySoManyRequests(t *testing.T) {
	s, clock, _ := roomService()
	ask := func(from string) (ConnectionRequestOutput, error) {
		return s.RequestConnection(t.Context(), "Home", from, false)
	}
	must := func(from string) ConnectionRequestOutput {
		t.Helper()
		out, err := ask(from)
		if err != nil {
			t.Fatalf("%s: %v", from, err)
		}
		return out
	}
	first := must("2001:db8:1::1")
	clock.Advance(time.Second)
	for i := 1; i < maxConnRequestsOfNetwork; i++ {
		must(fmt.Sprintf("2001:db8:1:%x::1", i))
	}
	_, err := ask("2001:db8:1:ffff::1")
	wantTryLater(t, err)
	must("2001:db8:2::1")
	for range maxConnRequestsOfNetwork + 1 {
		must("192.0.2.1")
	}
	if err := s.DenyConnection(t.Context(), first.Code); err != nil {
		t.Fatal(err)
	}
	must("2001:db8:1:ffff::1") // nobody waits for the first one any more
	_, err = ask("2001:db8:1:ffff::1")
	wantTryLater(t, err)
	clock.Advance(ConnectionTTL + time.Second)
	must("2001:db8:1:ffff::1")
}
