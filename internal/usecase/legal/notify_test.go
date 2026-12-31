package legal

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// fakeNotifier records reports, or fails, and checks the report was stored
// first.
type fakeNotifier struct {
	repo  *memRepo
	got   []Report
	fail  error
	ctxOK bool
	// down and countered are the takedowns and counter-notices told.
	down      []kernel.OwnerID
	countered []Report
	// links are the secrets of the links sent to reporters; off is a server without email.
	links []string
	off   bool
	// accounts are the reports about what a person was sent.
	accounts []string
	// more are the gathered emails, by how many reports each told about.
	more []int
}

func (f *fakeNotifier) MoreReports(_ context.Context, n int) error {
	f.more = append(f.more, n)
	return f.fail
}

func (f *fakeNotifier) AccountReported(ctx context.Context, id string) error {
	f.ctxOK = ctx.Err() == nil
	f.accounts = append(f.accounts, id)
	return f.fail
}

func (f *fakeNotifier) TakenDown(_ context.Context, _ Report, account kernel.OwnerID) error {
	f.down = append(f.down, account)
	return f.fail
}

func (f *fakeNotifier) CounterLink(ctx context.Context, r Report, secret string) (bool, error) {
	if stored, err := f.repo.GetReport(ctx, r.ID); err != nil || stored.Status != ReportCountered {
		return false, errors.New("told before the counter-notice was stored")
	}
	if f.off || f.fail != nil {
		return false, f.fail
	}
	f.links = append(f.links, secret)
	return true, nil
}

func (f *fakeNotifier) CounterReceived(_ context.Context, r Report) error {
	f.countered = append(f.countered, r)
	return f.fail
}

func (f *fakeNotifier) ReportReceived(ctx context.Context, r Report) error {
	if _, err := f.repo.GetReport(ctx, r.ID); err != nil {
		return errors.New("told before the report was stored")
	}
	f.ctxOK = ctx.Err() == nil
	f.got = append(f.got, r)
	return f.fail
}

func newNotified(t *testing.T, fail error) (*Service, *fakeNotifier, *bytes.Buffer) {
	t.Helper()
	repo, logs := newMemRepo(), &bytes.Buffer{}
	n := &fakeNotifier{repo: repo, fail: fail}
	s, err := NewService(context.Background(), Deps{CheckTarget: liveTarget, Store: repo,
		Clock: kernel.NewFakeClock(monday), Log: slog.New(slog.NewTextHandler(logs, nil)),
		Hosts: hosts, Notify: n})
	if err != nil {
		t.Fatal(err)
	}
	return s, n, logs
}

// A stored report tells the admins, even when the reporter has hung up.
func TestReportNotifiesTheAdmins(t *testing.T) {
	s, n, _ := newNotified(t, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // the in-memory store ignores ctx; the notifier must not see it end
	out, err := s.Report(ctx, abuse())
	if err != nil {
		t.Fatal(err)
	}
	if len(n.got) != 1 || n.got[0].ID != out.ID || n.got[0].Path != "/p/abc" || !n.ctxOK {
		t.Fatalf("told = %+v ctxOK=%v", n.got, n.ctxOK)
	}
}

// A failed email never fails the report; the log says so.
func TestFailedEmailKeepsTheReport(t *testing.T) {
	s, n, logs := newNotified(t, errors.New("smtp refused"))
	out, err := s.Report(context.Background(), abuse())
	if err != nil || out.ID == "" {
		t.Fatalf("report failed with the email: %v", err)
	}
	if len(n.got) != 1 || !strings.Contains(logs.String(), "smtp refused") {
		t.Fatalf("told=%d logs=%s", len(n.got), logs)
	}
}

// An invalid report tells nobody.
func TestInvalidReportTellsNobody(t *testing.T) {
	s, n, _ := newNotified(t, nil)
	in := abuse()
	in.Reason = "boredom"
	if _, err := s.Report(context.Background(), in); err == nil || len(n.got) != 0 {
		t.Fatalf("err=%v told=%d", err, len(n.got))
	}
}

// newTold is a service that records who it told in the apps (told) and by
// email (the notifier); tell fails with failTell.
func newTold(t *testing.T, failTell, failMail error) (*Service, *fakeNotifier, *[]string, *bytes.Buffer) {
	t.Helper()
	repo, logs, told := newMemRepo(), &bytes.Buffer{}, &[]string{}
	n := &fakeNotifier{repo: repo, fail: failMail}
	s, err := NewService(context.Background(), Deps{CheckTarget: liveTarget, Store: repo,
		Clock: kernel.NewFakeClock(monday), Log: slog.New(slog.NewTextHandler(logs, nil)), Hosts: hosts, Notify: n,
		TellTakenDown: func(_ context.Context, path string) (kernel.OwnerID, error) {
			*told = append(*told, path)
			return "o_mate", failTell
		}})
	if err != nil {
		t.Fatal(err)
	}
	return s, n, told, logs
}

// Taking content down tells its account in the apps and by email, once: no
// other decision does.
func TestTakingDownTellsTheAccount(t *testing.T) {
	s, n, told, _ := newTold(t, nil, nil)
	ctx := context.Background()
	out, err := s.Report(ctx, abuse())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Decide(ctx, out.ID, DecideReportInput{Action: ActionDisable}); err != nil {
		t.Fatal(err)
	}
	if len(*told) != 1 || (*told)[0] != "/p/abc" || len(n.down) != 1 || n.down[0] != "o_mate" {
		t.Fatalf("told = %v emailed = %v", *told, n.down)
	}
	if !s.Down("https://cadenza.example.com/p/abc") || s.Down("https://cadenza.example.com/p/other") || s.Down("not a link") {
		t.Fatal("Down does not follow the takedown")
	}
	for _, action := range []string{ActionUphold} {
		if _, err := s.Decide(ctx, out.ID, DecideReportInput{Action: action}); err != nil {
			t.Fatal(err)
		}
	}
	other, _ := s.Report(ctx, abuse())
	if _, err := s.Decide(ctx, other.ID, DecideReportInput{Action: ActionReject}); err != nil {
		t.Fatal(err)
	}
	if len(*told) != 1 || len(n.down) != 1 {
		t.Fatalf("told again: %v %v", *told, n.down)
	}
}

// A takedown stands when its account can't be told; the log says so.
func TestTakedownStandsWhenTellingFails(t *testing.T) {
	for _, fail := range []struct{ tell, mail error }{{errors.New("no such copy"), nil}, {nil, errors.New("smtp refused")}} {
		s, n, _, logs := newTold(t, fail.tell, fail.mail)
		out, _ := s.Report(context.Background(), abuse())
		got, err := s.Decide(context.Background(), out.ID, DecideReportInput{Action: ActionDisable})
		if err != nil || got.Status != ReportDisabled {
			t.Fatalf("decide = %+v, %v", got, err)
		}
		if _, down := s.Disabled("/p/abc"); !down {
			t.Fatal("not taken down")
		}
		if fail.tell != nil && len(n.down) != 0 {
			t.Fatal("emailed an account that was not found")
		}
		if !strings.Contains(logs.String(), "about a takedown failed") {
			t.Fatalf("logs = %s", logs)
		}
	}
}

// A counter-notice is passed on by email with its deadline; a failed email
// keeps the counter-notice.
func TestCounterNoticeIsPassedOn(t *testing.T) {
	for _, fail := range []error{nil, errors.New("smtp refused")} {
		s, n, _, logs := newTold(t, nil, fail)
		ctx := context.Background()
		out, _ := s.Report(ctx, abuse())
		if _, err := s.Decide(ctx, out.ID, DecideReportInput{Action: ActionDisable}); err != nil {
			t.Fatal(err)
		}
		got, err := s.Counter(ctx, out.ID, counter())
		if err != nil || got.Status != ReportCountered {
			t.Fatalf("counter = %+v, %v", got, err)
		}
		if len(n.countered) != 1 || n.countered[0].Counter == nil || n.countered[0].Counter.Details != "I wrote it" {
			t.Fatalf("passed on = %+v", n.countered)
		}
		if fail != nil && !strings.Contains(logs.String(), "about a counter-notice failed") {
			t.Fatalf("logs = %s", logs)
		}
	}
}

// The waiting period's end reads as a day nobody can take for another.
func TestWaitingPeriodNamesItsLastDayPlainly(t *testing.T) {
	s, _, _, _ := newTold(t, nil, nil)
	ctx := context.Background()
	out, _ := s.Report(ctx, abuse())
	_, _ = s.Decide(ctx, out.ID, DecideReportInput{Action: ActionDisable})
	_, _ = s.Counter(ctx, out.ID, counter())
	_, err := s.Decide(ctx, out.ID, DecideReportInput{Action: ActionRestore})
	if err == nil || !strings.Contains(err.Error(), "runs until 28 December 2026 UTC") {
		t.Fatalf("err = %v", err)
	}
	if got := DateText(monday.AddDate(0, 0, 22)); got != "5 January 2027 UTC" {
		t.Fatalf("date = %q", got)
	}
}

func TestEmailNeedsASCII(t *testing.T) {
	if err := checkEmail("nguyễn@example.com"); err == nil {
		t.Error("accepted non-ASCII address")
	}
}
