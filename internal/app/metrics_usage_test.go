package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// New accounts, emails and stored bytes are in /metrics, with nothing that
// names a person.
func TestMetricsShowSignupsEmailsAndStorage(t *testing.T) {
	ctx := context.Background()
	// Nothing listens on port 1: the invite's email fails.
	s, srv := splitServer(t, map[string]string{"CADENZA_MODE": "public",
		"CADENZA_SMTP_URL": "smtp://127.0.0.1:1", "CADENZA_SMTP_FROM": "cadenza@example.com"})
	a, err := s.accounts.SignUp(ctx, "mai@acme.dev")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.accounts.Invite(ctx, adminOf(t, s), account.InviteInput{Email: "tom@acme.dev"}); err != nil {
		t.Fatal(err)
	}
	if err := s.store.Files().SaveFile(ctx, &files.Record{Owner: a.ID, SHA256: strings.Repeat("a", 64), Size: 1000, CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	_, body := fetch(t, srv.URL+"/metrics", "Authorization", "Bearer "+metricsToken)
	for _, want := range []string{`cadenza_accounts_created_total{by="signup"} 1`, `cadenza_accounts_created_total{by="invite"} 0`,
		`cadenza_accounts_created_total{by="sso"} 0`, `cadenza_emails_total{result="sent"} 0`, `cadenza_emails_total{result="failed"} 1`,
		"cadenza_accounts 2", "cadenza_stored_bytes 1000"} {
		if !strings.Contains(body, "\n"+want+"\n") {
			t.Errorf("metrics lack %s", want)
		}
	}
	if strings.Contains(body, "acme.dev") || strings.Contains(body, string(a.ID)) {
		t.Error("metrics name an account")
	}
}

// Without a mail server the email counter is there and stays 0, so an
// alert's rule finds its series.
func TestMetricsShowEmailsWithoutAMailServer(t *testing.T) {
	_, srv := opsServer(t, io.Discard)
	_, body := fetch(t, srv.URL+"/metrics", "Authorization", "Bearer "+metricsToken)
	for _, want := range []string{"cadenza_accounts 0", "cadenza_stored_bytes 0", `cadenza_emails_total{result="sent"} 0`,
		`cadenza_emails_total{result="failed"} 0`} {
		if !strings.Contains(body, "\n"+want+"\n") {
			t.Errorf("metrics lack %s", want)
		}
	}
}

// The usage is read once a minute, failures included; while it can't be read
// its gauges are missing, the scrape works and the log says so once.
func TestUsageIsReadOnceAMinute(t *testing.T) {
	var logs bytes.Buffer
	reads, fail := 0, error(nil)
	u := usageCache{log: slog.New(slog.NewTextHandler(&logs, nil)), read: func(ctx context.Context) (int64, int64, error) {
		reads++
		if _, ok := ctx.Deadline(); !ok || ctx.Err() != nil {
			t.Error("a reading is bounded in time, and a scraper that hung up doesn't end it")
		}
		return 2, int64(reads), fail
	}}
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	scrape := func(wantReads, wantFamilies int) {
		t.Helper()
		if fams := u.families(gone); len(fams) != wantFamilies || reads != wantReads {
			t.Fatalf("%d families after %d reads, want %d after %d", len(fams), reads, wantFamilies, wantReads)
		}
	}
	aMinuteLater := func() { u.at = u.at.Add(-usageEvery) }
	scrape(1, 2)
	scrape(1, 2)
	aMinuteLater()
	scrape(2, 2)
	fail = errors.New("too slow")
	aMinuteLater()
	scrape(3, 0)
	scrape(3, 0)
	aMinuteLater()
	scrape(4, 0)
	if n := strings.Count(logs.String(), "too slow"); n != 1 {
		t.Fatalf("logged %d times:\n%s", n, logs.String())
	}
	fail = nil
	aMinuteLater()
	scrape(5, 2)
}
