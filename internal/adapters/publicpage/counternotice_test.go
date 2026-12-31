package publicpage

import (
	"context"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
)

// linkMail keeps the secrets of the links to counter-notices.
type linkMail struct {
	legal.Notifier
	secrets []string
}

func (m *linkMail) ReportReceived(context.Context, legal.Report) error { return nil }

func (m *linkMail) CounterReceived(context.Context, legal.Report) error { return nil }

func (m *linkMail) CounterLink(_ context.Context, _ legal.Report, secret string) (bool, error) {
	m.secrets = append(m.secrets, secret)
	return true, nil
}

const theSender = "<p>Name: Bo Tran</p>\n<p>Email: bo@example.com</p>\n<p>Postal address: 1 Road, &lt;i&gt;Town&lt;/i&gt;</p>"

// showsTheNotice checks the page while the report waits for its decision. It
// has who sent the notice only when the form said so (shown).
func showsTheNotice(t *testing.T, w *httptest.ResponseRecorder, report string, shown bool) {
	t.Helper()
	body := w.Body.String()
	for _, want := range []string{"A counter-notice answers your report", report, "<p>It is &lt;b&gt;mine&lt;/b&gt;.</p>\n<p>I drew it.</p>",
		"Under penalty of perjury", "will accept service of process", "can come back on or after"} {
		if w.Code != 200 || !strings.Contains(body, want) {
			t.Fatalf("%d, lacks %q:\n%s", w.Code, want, body)
		}
	}
	for _, one := range []string{theSender, "<p>Signature: Bo T. Tran</p>"} {
		if shown && !strings.Contains(body, one) {
			t.Errorf("the page lacks %q:\n%s", one, body)
		}
	}
	never := []string{"ana@example.com"}
	if !shown {
		never = append(never, "Bo T", "bo@example.com", "1 Road", "Postal address", "Signature")
	}
	for _, one := range never {
		if strings.Contains(body, one) {
			t.Errorf("the page shows %q", one)
		}
	}
}

// staysPrivate checks that nobody keeps or indexes the page, that it tells no
// address where the reader comes from, and that it loads nothing at all.
func staysPrivate(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	h, body := w.Header(), w.Body.String()
	if h.Get("Cache-Control") != "no-store" || h.Get("X-Robots-Tag") != "noindex, nofollow" || h.Get("Referrer-Policy") != "no-referrer" ||
		!strings.HasPrefix(h.Get("Content-Security-Policy"), "default-src 'none'; style-src 'sha256-") {
		t.Errorf("headers = %v", h)
	}
	for _, want := range []string{`<meta name="robots" content="noindex, nofollow">`, `<meta name="referrer" content="no-referrer">`} {
		if !strings.Contains(body, want) {
			t.Errorf("the page lacks %s", want)
		}
	}
	for _, never := range []string{"src=", "href=", "url(", "@import", "<script", "<form"} {
		if strings.Contains(body, never) {
			t.Errorf("the page has %q", never)
		}
	}
}

func decideReport(t *testing.T, svc *legal.Service, id, action string) {
	t.Helper()
	if _, err := svc.Decide(t.Context(), id, legal.DecideReportInput{Action: action}); err != nil {
		t.Fatal(err)
	}
}

// The link in the reporter's email shows them the counter-notice, signed out
// and as often as they open it. Who sent it is shown when the form said that
// it would be, and not for a notice from an older form. Then the page says
// that it is over.
func TestTheReporterReadsTheCounterNotice(t *testing.T) {
	for _, shown := range []bool{true, false} {
		e, mail := testkit.New(t), &linkMail{}
		svc, err := legal.NewService(t.Context(), legal.Deps{Store: e.Store.Legal(), Clock: e.Clock, Log: slog.New(slog.DiscardHandler),
			Hosts: []string{"cadenza.test"}, Notify: mail,
			CheckTarget: func(context.Context, string) (legal.Shown, error) { return legal.Shown{Version: 1}, nil }})
		if err != nil {
			t.Fatal(err)
		}
		pages := New(Deps{Legal: svc, Log: slog.New(slog.DiscardHandler), PublicURL: "https://cadenza.test"})
		open := func(secret string) *httptest.ResponseRecorder {
			w := httptest.NewRecorder()
			pages.ServeHTTP(w, httptest.NewRequest("GET", "https://cadenza.test/notice/"+secret, nil))
			return w
		}
		rep, err := svc.Report(t.Context(), legal.ReportInput{URL: "https://cadenza.test/p/abc", Reason: legal.ReasonOther, Name: "Ana", Email: "ana@example.com", Details: "d"})
		if err != nil {
			t.Fatal(err)
		}
		decideReport(t, svc, rep.ID, legal.ActionDisable)
		if _, err := svc.Counter(t.Context(), rep.ID, legal.CounterInput{Name: "Bo Tran", Email: "bo@example.com", Address: "1 Road,\n<i>Town</i>", Details: "It is <b>mine</b>.\r\n\r\nI drew it.",
			GoodFaithMistake: true, ConsentJurisdiction: true, Signature: "Bo T. Tran", SenderShown: shown}); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			w := open(mail.secrets[0])
			showsTheNotice(t, w, rep.ID, shown)
			staysPrivate(t, w)
		}
		if w := open(kernel.NewSecret("")); w.Code != 404 || !strings.Contains(w.Body.String(), "Nothing here") {
			t.Errorf("a wrong link: %d", w.Code)
		}
		decideReport(t, svc, rep.ID, legal.ActionUphold)
		if w := open(mail.secrets[0]); w.Code != 200 || strings.Contains(w.Body.String(), "can come back") {
			t.Errorf("after the decision: %d\n%s", w.Code, w.Body)
		}
		e.Clock.Advance(30 * 24 * time.Hour)
		w := open(mail.secrets[0])
		if body := w.Body.String(); w.Code != 410 || !strings.Contains(body, "This link is no longer active") || strings.Contains(body, "I drew it") || strings.Contains(body, "1 Road") {
			t.Errorf("over: %d\n%s", w.Code, w.Body)
		}
		staysPrivate(t, w)
	}
}
