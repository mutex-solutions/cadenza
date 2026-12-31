package reportmail

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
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

// Get finds mate@acme.dev as o_mate, o_bare with no address, and nobody else.
func (f fakeAdmins) Get(_ context.Context, id kernel.OwnerID) (*account.Account, error) {
	switch id {
	case "o_mate":
		return &account.Account{Email: "mate@acme.dev"}, nil
	case "o_bare":
		return &account.Account{}, nil
	}
	return nil, kernel.NotFound("no such account")
}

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
		"Admin, Content reports: https://app.acme.dev/admin/reports"} {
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

// Reports that came after the last email are told by their number.
func TestMoreReportsEmailsTheirNumber(t *testing.T) {
	for n, want := range map[int][2]string{
		1:  {"1 more report on Cadenza", "Read it and decide"},
		12: {"12 more reports on Cadenza", "Read them and decide"},
	} {
		m := &fakeMailer{enabled: true}
		if err := New(m, fakeAdmins{to: []string{"ana@acme.dev", "owner@acme.dev"}}, "https://api.acme.dev", "https://app.acme.dev").MoreReports(context.Background(), n); err != nil {
			t.Fatal(err)
		}
		if len(m.sent) != 2 || m.sent[0].Subject != want[0] || !strings.Contains(m.sent[1].Text, want[1]) ||
			!strings.Contains(m.sent[1].Text, "Admin, Reports: https://app.acme.dev/admin/reports") {
			t.Errorf("%d reports: %+v", n, m.sent)
		}
	}
}

// A report about what a person was sent goes to each admin with its id and
// where to decide it. One refused address doesn't stop the others.
func TestAccountReportedEmailsEachAdmin(t *testing.T) {
	m := &fakeMailer{enabled: true, fail: map[string]bool{"bad@acme.dev": true}}
	n := New(m, fakeAdmins{to: []string{"bad@acme.dev", "ana@acme.dev", "owner@acme.dev"}}, "https://api.acme.dev", "https://app.acme.dev/")
	err := n.AccountReported(context.Background(), "rp_9")
	if err == nil || !strings.Contains(err.Error(), "rp_9") || strings.Contains(err.Error(), "bad@acme.dev") {
		t.Fatalf("err = %v", err)
	}
	if len(m.sent) != 2 || m.sent[0].To != "ana@acme.dev" || m.sent[1].To != "owner@acme.dev" {
		t.Fatalf("sent = %+v", m.sent)
	}
	got := m.sent[0]
	if got.Subject != "New report on Cadenza: Sent to a person" || !strings.Contains(got.Text, "Report: rp_9") ||
		!strings.Contains(got.Text, "Admin, Reports: https://app.acme.dev/admin/reports") {
		t.Fatalf("mail = %+v", got)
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
	if !strings.Contains(m.sent[0].Text, "https://acme.dev/admin/reports") {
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

// One refused address doesn't stop the others; the error says which report it was about, not whose address.
func TestOneFailureDoesNotStopTheRest(t *testing.T) {
	m := &fakeMailer{enabled: true, fail: map[string]bool{"a@acme.dev": true}}
	err := New(m, fakeAdmins{to: []string{"a@acme.dev", "b@acme.dev"}}, "https://acme.dev", "").ReportReceived(context.Background(), report)
	if err == nil || !strings.Contains(err.Error(), report.ID) || strings.Contains(err.Error(), "a@acme.dev") || len(m.sent) != 1 || m.sent[0].To != "b@acme.dev" {
		t.Fatalf("err=%v sent=%+v", err, m.sent)
	}
	if err := New(m, fakeAdmins{err: errors.New("db down")}, "https://acme.dev", "").ReportReceived(context.Background(), report); err == nil {
		t.Fatal("a failed lookup must be reported")
	}
}

// The account whose link went down gets what was taken down, the reason, the
// date, the report's number and where to send a counter-notice, and none of
// the reporter's words, in the plain text and the HTML alike.
func TestTakenDownEmailsTheAccount(t *testing.T) {
	m := &fakeMailer{enabled: true}
	n := New(m, fakeAdmins{}, "https://api.acme.dev", "https://app.acme.dev")
	r := report
	r.CreatedAt = time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC)
	if err := n.TakenDown(context.Background(), r, "o_mate"); err != nil {
		t.Fatal(err)
	}
	if len(m.sent) != 1 || m.sent[0].To != "mate@acme.dev" || m.sent[0].Subject != "Your link on Cadenza was taken down" {
		t.Fatalf("sent = %+v", m.sent)
	}
	got := m.sent[0]
	for _, want := range []string{"Taken down: https://api.acme.dev/p/abc%20def", "Reason: Phishing",
		"Date: 26 December 2026 UTC", "Report: rp_1", "https://app.acme.dev/report/counter?id=rp_1"} {
		if !strings.Contains(got.Text, want) {
			t.Errorf("text lacks %q:\n%s", want, got.Text)
		}
		if !strings.Contains(got.HTML, want) {
			t.Errorf("html lacks %q:\n%s", want, got.HTML)
		}
	}
	for _, never := range []string{"Mallory", "evil.test", "click here"} {
		if strings.Contains(got.Subject+got.Text+got.HTML, never) {
			t.Errorf("the email carries the reporter's words %q", never)
		}
	}
}

// A reporter who typed their own address into the description still doesn't
// reach the takedown email: it carries the reason and the date, never a name,
// an email or a network address.
func TestTakenDownEmailCarriesNoReporterAddress(t *testing.T) {
	m := &fakeMailer{enabled: true}
	n := New(m, fakeAdmins{}, "https://acme.dev", "https://app.acme.dev")
	r := report
	r.CreatedAt = time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC)
	r.Details = "write to m@evil.test or see https://evil.test/trace"
	if err := n.TakenDown(context.Background(), r, "o_mate"); err != nil {
		t.Fatal(err)
	}
	got := m.sent[0]
	for _, never := range []string{"Mallory", "m@evil.test", "evil.test"} {
		if strings.Contains(got.Subject+got.Text+got.HTML, never) {
			t.Errorf("the email carries the reporter's %q:\n%s", never, got.Subject+got.Text+got.HTML)
		}
	}
	for _, want := range []string{"Reason: Phishing", "Date: 26 December 2026 UTC"} {
		if !strings.Contains(got.Text, want) {
			t.Errorf("text lacks %q:\n%s", want, got.Text)
		}
	}
}

// An account with no address gets no email; one that can't be found is an
// error; no email set up is a no-op.
func TestTakenDownWithNobodyToEmail(t *testing.T) {
	m := &fakeMailer{enabled: true}
	n := New(m, fakeAdmins{}, "https://acme.dev", "")
	if err := n.TakenDown(context.Background(), report, "o_bare"); err != nil || len(m.sent) != 0 {
		t.Fatalf("no address: %v, sent %+v", err, m.sent)
	}
	if err := n.TakenDown(context.Background(), report, "o_gone"); err == nil || len(m.sent) != 0 {
		t.Fatalf("unknown account: %v, sent %+v", err, m.sent)
	}
	off := &fakeMailer{}
	if err := New(off, fakeAdmins{}, "https://acme.dev", "").TakenDown(context.Background(), report, "o_mate"); err != nil || len(off.sent) != 0 {
		t.Fatalf("email off: %v, sent %+v", err, off.sent)
	}
}

func countered() legal.Report {
	r := report
	r.Counter = &legal.Counter{Name: "Bo", Email: "bo@example.com", Address: "1 Road, Town", Details: "I wrote it myself",
		Signature: "Bo Example", RestoreAfter: time.Date(2027, 1, 5, 9, 0, 0, 0, time.UTC)}
	return r
}

// The reporter gets a link to the counter-notice and the day the content can
// come back. The email says nothing about who sent the notice or what they
// wrote, in the plain text and the HTML alike.
func TestCounterLinkEmailsTheReporter(t *testing.T) {
	m := &fakeMailer{enabled: true}
	n := New(m, fakeAdmins{}, "https://api.acme.dev", "https://app.acme.dev")
	r := countered()
	if sent, err := n.CounterLink(context.Background(), r, "s3cret"); err != nil || !sent {
		t.Fatal(sent, err)
	}
	if len(m.sent) != 1 || m.sent[0].To != "m@evil.test" || m.sent[0].Subject != "A counter-notice answers your report on Cadenza" {
		t.Fatalf("sent = %+v", m.sent)
	}
	got := m.sent[0]
	want := "You reported content on Cadenza and it was taken down. The person who posted it sent a counter-notice.\n\n" +
		"Reported: https://api.acme.dev/p/abc%20def\nReport: rp_1\n\n" +
		"Read the counter-notice: https://api.acme.dev/notice/s3cret\n\n" +
		"Unless you tell us you went to court over it, the content can come back on or after 5 January 2027 UTC.\n"
	if got.Text != want {
		t.Errorf("text = %s", got.Text)
	}
	for _, line := range []string{"Reported: https://api.acme.dev/p/abc%20def<br>Report: rp_1",
		`<a href="https://api.acme.dev/notice/s3cret">Read the counter-notice</a>`, "on or after 5 January 2027 UTC."} {
		if !strings.Contains(got.HTML, line) {
			t.Errorf("html lacks %q:\n%s", line, got.HTML)
		}
	}
	c := r.Counter
	for _, never := range []string{c.Name, c.Email, c.Address, c.Details, c.Signature, r.Email, "Mallory", "click here"} {
		if strings.Contains(got.Subject+got.Text+got.HTML, never) {
			t.Errorf("the email carries %q", never)
		}
	}
	if sent, err := New(&fakeMailer{}, fakeAdmins{}, "https://acme.dev", "").CounterLink(context.Background(), r, "s"); sent || err != nil {
		t.Fatalf("email off: %v, %v", sent, err)
	}
	m.fail = map[string]bool{"m@evil.test": true}
	if sent, err := n.CounterLink(context.Background(), r, "s"); sent || err == nil {
		t.Fatalf("refused: %v, %v", sent, err)
	}
}

// Each admin hears that a counter-notice arrived, without its words.
func TestCounterReceivedEmailsTheAdmins(t *testing.T) {
	m := &fakeMailer{enabled: true}
	n := New(m, fakeAdmins{to: []string{"ana@acme.dev", "owner@acme.dev"}}, "https://api.acme.dev", "https://app.acme.dev")
	if err := n.CounterReceived(context.Background(), countered()); err != nil {
		t.Fatal(err)
	}
	if len(m.sent) != 2 || m.sent[0].To != "ana@acme.dev" || m.sent[1].To != "owner@acme.dev" {
		t.Fatalf("sent = %+v", m.sent)
	}
	admin := m.sent[0]
	for _, want := range []string{"Report: rp_1", "on or after 5 January 2027 UTC", "Admin, Content reports: https://app.acme.dev/admin/reports"} {
		if !strings.Contains(admin.Text, want) {
			t.Errorf("the admin's email lacks %q:\n%s", want, admin.Text)
		}
	}
	for _, never := range []string{"Bo", "Mallory", "I wrote it myself", "1 Road"} {
		if strings.Contains(admin.Subject+admin.Text, never) {
			t.Errorf("the admin's email carries %q:\n%s", never, admin.Text)
		}
	}
}

// The admins' email says that the notice was passed on only when it was.
func TestTheAdminsReadPassedOnOnlyWhenItWas(t *testing.T) {
	for _, sent := range []bool{false, true} {
		m, r := &fakeMailer{enabled: true}, countered()
		r.Counter.PassedOn = sent
		if err := New(m, fakeAdmins{to: []string{"ana@acme.dev"}}, "https://acme.dev", "").CounterReceived(context.Background(), r); err != nil {
			t.Fatal(err)
		}
		if got := m.sent[0].Text; strings.Contains(got, "It was passed on to the person who reported it.") != sent ||
			!strings.HasPrefix(got, "A counter-notice arrived for content you took down.") {
			t.Errorf("passed on %v, but the email says:\n%s", sent, got)
		}
	}
}

// One refused admin address doesn't stop the others, and the error says which
// report it was about.
func TestCounterReceivedKeepsGoingAfterAFailure(t *testing.T) {
	m := &fakeMailer{enabled: true, fail: map[string]bool{"bad@acme.dev": true}}
	n := New(m, fakeAdmins{to: []string{"bad@acme.dev", "ana@acme.dev"}}, "https://acme.dev", "")
	err := n.CounterReceived(context.Background(), countered())
	if err == nil || !strings.Contains(err.Error(), "rp_1") || len(m.sent) != 1 || m.sent[0].To != "ana@acme.dev" {
		t.Fatalf("err = %v, sent = %+v", err, m.sent)
	}
	if err := n.CounterReceived(context.Background(), report); err != nil || len(m.sent) != 1 {
		t.Fatalf("no counter-notice: %v, sent %+v", err, m.sent)
	}
}
