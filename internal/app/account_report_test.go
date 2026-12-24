// Tests that a report from someone who blocked a sender reaches the operator
// as one from the public form does.

package app

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

func TestAccountReportsCountAsOpenAndAreAnnounced(t *testing.T) {
	var logs bytes.Buffer
	s, srv := opsServer(t, &logs)
	open := func(want string) {
		t.Helper()
		if _, body := fetch(t, srv.URL+"/metrics", "Authorization", "Bearer "+metricsToken); !strings.Contains(body, "cadenza_reports_open "+want+"\n") {
			t.Fatalf("want %s open:\n%s", want, body)
		}
	}
	open("0")
	ctx := context.Background()
	id, err := s.accounts.FileReport(ctx, account.NewReport{Kind: account.ReportAccount, AccountID: "o_ana", By: "o_chi", Title: "Private title"})
	if err != nil {
		t.Fatal(err)
	}
	open("1")
	if !strings.Contains(logs.String(), "content reported") || !strings.Contains(logs.String(), id) || strings.Contains(logs.String(), "Private title") {
		t.Fatalf("logs = %s", logs.String())
	}
	if _, err := s.accounts.OpenReport(ctx, "o_admin", id); err != nil {
		t.Fatal(err)
	}
	if err := s.accounts.ResolveReport(ctx, "o_admin", id, account.ReportResolveInput{Action: account.ReportDismissed}); err != nil {
		t.Fatal(err)
	}
	open("0")
}
