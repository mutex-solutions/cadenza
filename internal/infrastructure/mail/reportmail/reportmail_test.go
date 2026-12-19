package reportmail

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
)

type fakeMailer struct {
	enabled bool
	sent    []account.Mail
	fail    map[string]bool
}

func (f *fakeMailer) Enabled() bool { return f.enabled }

func (f *fakeMailer) Send(_ context.Context, m account.Mail) error {
	if f.fail[m.To] {
		return errors.New("refused")
	}
	f.sent = append(f.sent, m)
	return nil
}

type fakeAdmins struct {
	to  []string
	err error
}

func (f fakeAdmins) AdminEmails(context.Context) ([]string, error) { return f.to, f.err }

var report = legal.Report{ID: "rp_1", Reason: legal.ReasonPhishing, Path: "/p/abc def",
	Name: "Mallory\r\nBcc: x@evil.test", Email: "m@evil.test", Details: "click here https://evil.test"}

// Each admin gets a short email: the reason, the reported page, the report's
// id and where to decide it, and none of the reporter's own words.
func TestReportReceivedEmailsEachAdmin(t *testing.T) {
	m := &fakeMailer{enabled: true}
	n := New(m, fakeAdmins{to: []string{"ana@acme.dev", "owner@acme.dev"}}, "https://api.acme.dev/", "https://app.acme.dev")
	if err := n.ReportReceived(context.Background(), report); err != nil {
		t.Fatal(err)
	}
	if len(m.sent) != 2 || m.sent[0].To != "ana@acme.dev" || m.sent[1].To != "owner@acme.dev" {
		t.Fatalf("sent = %+v", m.sent)
	}
	got := m.sent[0]
	if got.Subject != "New report on Cadenza: Phishing" {
		t.Errorf("subject = %q", got.Subject)
	}
	for _, want := range []string{"Reason: Phishing", "Reported: https://api.acme.dev/p/abc%20def", "Report: rp_1",
		"https://app.acme.dev/settings/reports"} {
		if !strings.Contains(got.Text, want) {
			t.Errorf("text lacks %q:\n%s", want, got.Text)
		}
	}
	for _, never := range []string{"Mallory", "evil.test", "click here"} {
		if strings.Contains(got.Subject+got.Text, never) {
			t.Errorf("the email carries the reporter's words %q", never)
		}
	}
}

// An unknown reason is never echoed into the subject.
func TestUnknownReasonIsNotEchoed(t *testing.T) {
	m := &fakeMailer{enabled: true}
	r := report
	r.Reason = "x\r\nBcc: x@evil.test"
	if err := New(m, fakeAdmins{to: []string{"a@acme.dev"}}, "https://acme.dev", "").ReportReceived(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	if s := m.sent[0].Subject; s != "New report on Cadenza: Something else" {
		t.Fatalf("subject = %q", s)
	}
	if !strings.Contains(m.sent[0].Text, "https://acme.dev/settings/reports") {
		t.Fatalf("an empty web URL must fall back to the public one:\n%s", m.sent[0].Text)
	}
}

// With email off nothing is looked up or sent.
func TestNoEmailIsANoOp(t *testing.T) {
	m := &fakeMailer{}
	n := New(m, fakeAdmins{err: errors.New("must not be called")}, "https://acme.dev", "")
	if err := n.ReportReceived(context.Background(), report); err != nil || len(m.sent) != 0 {
		t.Fatalf("err=%v sent=%v", err, m.sent)
	}
	if err := New(nil, fakeAdmins{}, "https://acme.dev", "").ReportReceived(context.Background(), report); err != nil {
		t.Fatal(err)
	}
}

// One refused address doesn't stop the others; the error names it.
func TestOneFailureDoesNotStopTheRest(t *testing.T) {
	m := &fakeMailer{enabled: true, fail: map[string]bool{"a@acme.dev": true}}
	err := New(m, fakeAdmins{to: []string{"a@acme.dev", "b@acme.dev"}}, "https://acme.dev", "").ReportReceived(context.Background(), report)
	if err == nil || !strings.Contains(err.Error(), "a@acme.dev") || len(m.sent) != 1 || m.sent[0].To != "b@acme.dev" {
		t.Fatalf("err=%v sent=%+v", err, m.sent)
	}
	if err := New(m, fakeAdmins{err: errors.New("db down")}, "https://acme.dev", "").ReportReceived(context.Background(), report); err == nil {
		t.Fatal("a failed lookup must be reported")
	}
}
