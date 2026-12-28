package app

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
)

// reportMail counts the emails about new reports; nothing else is sent here.
type reportMail struct {
	legal.Notifier
	single int
	more   []int
	told   chan struct{} // closed by the first gathered email, when set
}

func (m *reportMail) ReportReceived(context.Context, legal.Report) error { m.single++; return nil }

func (m *reportMail) MoreReports(_ context.Context, n int) error {
	m.more = append(m.more, n)
	if m.told != nil && len(m.more) == 1 {
		close(m.told)
	}
	return nil
}

// reportingServer is a server whose reports about a private link that
// nobody has are emailed to mail, with the clock that says when.
func reportingServer(t *testing.T, mail *reportMail) (*Server, func(times int), *kernel.FakeClock) {
	t.Helper()
	ctx := context.Background()
	e := testkit.New(t)
	svc, err := legal.NewService(ctx, legal.Deps{Store: e.Store.Legal(), Clock: e.Clock, Log: slog.New(slog.DiscardHandler),
		Hosts: []string{"cadenza.test"}, Notify: mail,
		CheckTarget: func(context.Context, string) (legal.Shown, error) {
			return legal.Shown{}, kernel.NotFound("no such copy")
		}})
	if err != nil {
		t.Fatal(err)
	}
	s := newServer(t)
	s.legal = svc
	report := func(times int) {
		t.Helper()
		for range times {
			if _, err := svc.Report(ctx, legal.ReportInput{URL: "https://cadenza.test/s/x", Reason: legal.ReasonOther, Name: "Ana",
				Email: "ana@example.com", Details: "d"}); err != nil {
				t.Fatal(err)
			}
		}
	}
	return s, report, e.Clock
}

// running starts s and returns what Run ends with, once it serves.
func running(ctx context.Context, t *testing.T, s *Server) <-chan error {
	t.Helper()
	l, serving := newQueueListener(), make(chan struct{})
	s.serve = func(srv *http.Server, _ func()) error {
		close(serving)
		return srv.Serve(l)
	}
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	await(t, serving, "server did not start serving")
	return done
}

// Reports that wait for the gathered email are told about before a server
// that stops has ended: only its memory knows them.
func TestRunTellsAboutWaitingReportsBeforeItStops(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	mail := &reportMail{}
	s, report, _ := reportingServer(t, mail)
	done := running(ctx, t, s)
	report(3)
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if mail.single != 1 || !slices.Equal(mail.more, []int{2}) {
		t.Fatalf("one report told at once and two together: %d, %v", mail.single, mail.more)
	}
}

// A server that keeps running tells about the waiting reports once the last
// email is 15 minutes ago, and not again when it stops.
func TestRunTellsAboutWaitingReportsWhenTheEmailIsDue(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	mail := &reportMail{told: make(chan struct{})}
	s, report, clock := reportingServer(t, mail)
	s.reportMailEvery = time.Millisecond
	done := running(ctx, t, s)
	report(3)
	clock.Advance(15 * time.Minute)
	await(t, mail.told, "no email about the waiting reports while the server runs")
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if mail.single != 1 || !slices.Equal(mail.more, []int{2}) {
		t.Fatalf("one report told at once and two together: %d, %v", mail.single, mail.more)
	}
}
