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
