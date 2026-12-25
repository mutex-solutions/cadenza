// Tests that /metrics tells the operator how many accounts there are, how
// much they store and how much email goes out.

package app

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/mail/smtpmail"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// The server counts what the SMTP mailer sends.
var _ mailCounter = (*smtpmail.Mailer)(nil)

func TestMetricsCountAccountsStorageAndEmail(t *testing.T) {
	s, srv := opsServer(t, io.Discard)
	has := func(want ...string) {
		t.Helper()
		_, body := fetch(t, srv.URL+"/metrics", "Authorization", "Bearer "+metricsToken)
		for _, w := range want {
			if !strings.Contains(body, "\n"+w+"\n") {
				t.Fatalf("metrics lack %q:\n%s", w, body)
			}
		}
	}
	// Without a mail server the email counter is there and stays 0, so an alert's rule finds it.
	has("cadenza_accounts 0", "cadenza_stored_bytes 0", `cadenza_emails_total{result="sent"} 0`, `cadenza_emails_total{result="failed"} 0`)

	ctx := context.Background()
	a, err := s.accounts.Create(ctx, account.NewAccount{Email: "ana@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	for i, size := range []int64{1000, 24} {
		rec := &files.Record{Owner: a.ID, SHA256: strings.Repeat(string(rune('a'+i)), 64), Size: size, Type: media.TypePNG, Name: "shot.png", CreatedAt: time.Now()}
		if err := s.store.Files().SaveFile(ctx, rec); err != nil {
			t.Fatal(err)
		}
	}
	has("cadenza_accounts 1", "cadenza_stored_bytes 1024")
}

func TestMetricsShowTheMailersCount(t *testing.T) {
	m := &metrics{s: newServer(t), mails: func() (uint64, uint64) { return 7, 2 }}
	var got []string
	for _, f := range m.growthFamilies(context.Background()) {
		if f.Name == "cadenza_emails_total" {
			for _, smp := range f.Samples {
				got = append(got, fmt.Sprint(strings.Join(smp.Labels, "="), " ", smp.Value))
			}
		}
	}
	if strings.Join(got, ", ") != "result=sent 7, result=failed 2" {
		t.Fatalf("emails = %v", got)
	}
}

// The assembled server shows what its own mailer counted, not only a number
// handed to the metrics.
func TestMetricsCountTheServersOwnMailer(t *testing.T) {
	cfg, err := LoadConfig(env(map[string]string{"CADENZA_DATA_DIR": t.TempDir(), "CADENZA_METRICS_TOKEN": metricsToken, "CADENZA_DISCOVERY": "off",
		"CADENZA_MODE": "public", "CADENZA_PUBLIC_URL": "https://cadenza.example.com",
		// Nothing listens on port 1: every email fails at once.
		"CADENZA_SMTP_URL": "smtp://127.0.0.1:1", "CADENZA_SMTP_FROM": "cadenza@example.com"}))
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(context.Background(), cfg, "test", slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(func() { srv.Close(); s.Close() })
	ctx := context.Background()
	ana, err := s.accounts.Create(ctx, account.NewAccount{Email: "ana@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.accounts.Invite(ctx, ana.ID, account.InviteInput{Email: "bo@example.com"}); err != nil {
		t.Fatal(err)
	}
	_, body := fetch(t, srv.URL+"/metrics", "Authorization", "Bearer "+metricsToken)
	if want := `cadenza_emails_total{result="failed"} 1`; !strings.Contains(body, "\n"+want+"\n") {
		t.Fatalf("metrics lack %q after an email that failed", want)
	}
}
