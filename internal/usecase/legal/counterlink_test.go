package legal

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// linked is a service with a report that was taken down and countered.
func linked(t *testing.T) (*Service, *fakeNotifier, *kernel.FakeClock, string) {
	t.Helper()
	s, n, _ := newNotified(t, nil)
	id := takenDown(t, s)
	if _, err := s.Counter(t.Context(), id, counter()); err != nil {
		t.Fatal(err)
	}
	return s, n, s.d.Clock.(*kernel.FakeClock), id
}

func takenDown(t *testing.T, s *Service) string {
	t.Helper()
	out, err := s.Report(t.Context(), abuse())
	if err != nil {
		t.Fatal(err)
	}
	decide(t, s, out.ID, ActionDisable)
	return out.ID
}

func decide(t *testing.T, s *Service, id, action string) {
	t.Helper()
	if _, err := s.Decide(t.Context(), id, DecideReportInput{Action: action}); err != nil {
		t.Fatal(err)
	}
}

func opens(t *testing.T, s *Service, secret, id string) {
	t.Helper()
	if r, err := s.CounterNotice(t.Context(), secret); err != nil || r.ID != id || r.Counter == nil {
		t.Fatalf("opened %+v, %v; want report %s", r, err, id)
	}
}

func over(t *testing.T, s *Service, secret string) {
	t.Helper()
	if _, err := s.CounterNotice(t.Context(), secret); !kernel.HasReason(err, kernel.ReasonExpired) {
		t.Fatalf("err = %v, want one that says it is over", err)
	}
}

// One counter-notice sends one link. It opens that notice as often as wanted
// and no other one, and a made-up link opens nothing.
func TestTheReportersLinkOpensTheirCounterNoticeOnly(t *testing.T) {
	s, n, _, id := linked(t)
	if _, err := s.Counter(t.Context(), id, counter()); err == nil || len(n.links) != 1 {
		t.Fatalf("a second notice while one stands: %v, %d links", err, len(n.links))
	}
	other := takenDown(t, s)
	if _, err := s.Counter(t.Context(), other, counter()); err != nil || len(n.links) != 2 || n.links[0] == n.links[1] {
		t.Fatalf("%v, links %d", err, len(n.links))
	}
	for range 2 {
		opens(t, s, n.links[0], id)
		opens(t, s, n.links[1], other)
	}
	for _, wrong := range []string{"", "nope", id, kernel.HashSecret(n.links[0]), kernel.NewSecret("")} {
		if _, err := s.CounterNotice(t.Context(), wrong); !kernel.Is(err, kernel.KindNotFound) || kernel.HasReason(err, kernel.ReasonExpired) {
			t.Errorf("%q: %v", wrong, err)
		}
	}
	if r, err := s.List(t.Context(), ReportsQuery{}); err != nil || !r.Reports[0].Counter.PassedOn {
		t.Fatalf("the admin doesn't see that it went out: %+v, %v", r, err)
	}
}

// The link works until 30 days after the decision, whichever it was.
func TestTheReportersLinkEndsAfterTheDecision(t *testing.T) {
	for _, action := range []string{ActionUphold, ActionRestore} {
		s, n, clock, id := linked(t)
		clock.Advance(90 * 24 * time.Hour)
		opens(t, s, n.links[0], id)
		decide(t, s, id, action)
		clock.Advance(30*24*time.Hour - time.Millisecond)
		opens(t, s, n.links[0], id)
		clock.Advance(time.Millisecond)
		over(t, s, n.links[0])
	}
}

// A counter-notice that was set aside can't be read any more, not even once
// the content comes back. The next one has a link of its own.
func TestSettingACounterNoticeAsideEndsItsLink(t *testing.T) {
	s, n, clock, id := linked(t)
	decide(t, s, id, ActionReopen)
	over(t, s, n.links[0])
	if _, err := s.Counter(t.Context(), id, counter()); err != nil || len(n.links) != 2 {
		t.Fatalf("%v, links %d", err, len(n.links))
	}
	over(t, s, n.links[0])
	opens(t, s, n.links[1], id)
	decide(t, s, id, ActionReopen)
	clock.Advance(30 * 24 * time.Hour)
	decide(t, s, id, ActionRestore)
	for _, link := range n.links {
		over(t, s, link)
	}
}

// No email, no link: the counter-notice stands and the admin doesn't read
// that it was passed on.
func TestACounterNoticeThatWasNotPassedOnSaysSo(t *testing.T) {
	for name, set := range map[string]func(*Service, *fakeNotifier, *Report){
		"local mode":      func(s *Service, _ *fakeNotifier, _ *Report) { s.d.Public = func() bool { return false } },
		"email is off":    func(_ *Service, n *fakeNotifier, _ *Report) { n.off = true },
		"refused":         func(_ *Service, n *fakeNotifier, _ *Report) { n.fail = errors.New("smtp refused") },
		"without address": func(_ *Service, _ *fakeNotifier, r *Report) { r.Email = "" },
	} {
		s, n, _ := newNotified(t, nil)
		id := takenDown(t, s)
		r := n.repo.reports[id]
		set(s, n, &r)
		n.repo.reports[id] = r
		if _, err := s.Counter(context.Background(), id, counter()); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		list, err := s.List(t.Context(), ReportsQuery{})
		if err != nil || list.Reports[0].Counter == nil || list.Reports[0].Counter.PassedOn || len(n.links) != 0 || len(n.countered) != 1 {
			t.Errorf("%s: %+v, %v, links %d, admins told %d", name, list.Reports, err, len(n.links), len(n.countered))
		}
	}
}

// The admins' email hears that the counter-notice was passed on only when the
// reporter's email went out.
func TestTheAdminsHearWhetherACounterNoticeWasPassedOn(t *testing.T) {
	for _, off := range []bool{false, true} {
		s, n, _ := newNotified(t, nil)
		n.off = off
		if _, err := s.Counter(t.Context(), takenDown(t, s), counter()); err != nil {
			t.Fatal(err)
		}
		if len(n.countered) != 1 || n.countered[0].Counter.PassedOn == off {
			t.Errorf("email off %v: the admins hear %+v", off, n.countered[0].Counter)
		}
	}
}

// Whether the form named what the reporter sees is kept with that one notice,
// also when no email went out, and never carries over to the next one.
func TestTheReporterSeesTheSenderOnlyWhenTheFormSaidSo(t *testing.T) {
	s, n, _ := newNotified(t, nil)
	id := takenDown(t, s)
	for _, told := range []bool{false, true, false} {
		in := counter()
		in.SenderShown = told
		if _, err := s.Counter(t.Context(), id, in); err != nil {
			t.Fatal(err)
		}
		r, err := s.CounterNotice(t.Context(), n.links[len(n.links)-1])
		if err != nil || r.Counter.SenderShown != told {
			t.Errorf("form said so: %v; stored %+v, %v", told, r.Counter, err)
		}
		decide(t, s, id, ActionReopen)
	}
}

// What is stored is the link's hash, never its secret.
func TestTheReportersLinkIsStoredAsItsHash(t *testing.T) {
	_, n, _, id := linked(t)
	if got := n.repo.current[id]; got != kernel.HashSecret(n.links[0]) || slices.Contains(n.links, got) {
		t.Fatalf("stored %q", got)
	}
}
