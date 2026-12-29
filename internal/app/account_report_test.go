// Tests that a report from someone who blocked a sender reaches the operator
// as one from the public form does.

package app

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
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
	admin := adminOf(t, s)
	id, err := s.accounts.FileReport(ctx, account.NewReport{Kind: account.ReportAccount, AccountID: "o_ana", By: "o_chi", Title: "Private title"})
	if err != nil {
		t.Fatal(err)
	}
	open("1")
	if !strings.Contains(logs.String(), "content reported") || !strings.Contains(logs.String(), id) || strings.Contains(logs.String(), "Private title") {
		t.Fatalf("logs = %s", logs.String())
	}
	if _, err := s.accounts.OpenReport(ctx, admin, id); err != nil {
		t.Fatal(err)
	}
	if err := s.accounts.ResolveReport(ctx, admin, id, account.ReportResolveInput{Action: account.ReportDismissed}); err != nil {
		t.Fatal(err)
	}
	open("0")
}

// adminOf adds an admin to a server without accounts.
func adminOf(t *testing.T, s *Server) kernel.OwnerID {
	t.Helper()
	a := &account.Account{ID: "o_admin", Role: account.RoleAdmin, CreatedAt: time.Now()}
	if err := s.store.Account().CreateAccount(t.Context(), a); err != nil {
		t.Fatal(err)
	}
	return a.ID
}

func TestAReportThatRemovesACopyTellsItsReader(t *testing.T) {
	s, _ := splitServer(t, nil)
	ctx, now := context.Background(), time.Now()
	admin := adminOf(t, s)
	c, err := sharing.NewCopy("o_ana", sharingdomain.AudiencePerson, sharing.CopyContent{Title: "Plan", Version: 1}, sharing.CopyOrigin{}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.store.Sharing().CreateCopy(ctx, c); err != nil {
		t.Fatal(err)
	}
	if err := s.store.Sharing().CreateRecipient(ctx, sharingdomain.NewRecipient(c.ID, "o_chi", sharingdomain.Accept, false, now)); err != nil {
		t.Fatal(err)
	}
	id, err := s.accounts.FileReport(ctx, account.NewReport{Kind: account.ReportCopy, AccountID: "o_ana", By: "o_chi", TargetRef: c.ID, Title: "Plan"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.accounts.OpenReport(ctx, admin, id); err != nil {
		t.Fatal(err)
	}
	if err := s.accounts.ResolveReport(ctx, admin, id, account.ReportResolveInput{Action: account.ReportRemoved}); err != nil {
		t.Fatal(err)
	}
	evs, err := s.store.Events().ListEvents(ctx, "o_chi", 0, 100)
	if err != nil || len(evs) != 1 || evs[0].Kind != sharingdomain.EventSharedChanged || evs[0].RefID != c.ID {
		t.Fatalf("the reader's apps heard %+v, %v", evs, err)
	}
}
