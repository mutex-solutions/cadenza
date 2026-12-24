// Tests that the admins hear about reports made while signed in, without a
// flood of emails.

package legal

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// The admins hear about the report even when the reporter has hung up, and a
// failed email only shows in the log.
func TestAccountReportTellsTheAdmins(t *testing.T) {
	s, n, logs := newNotified(t, errors.New("smtp refused"))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s.AccountReported(ctx, "rp_1", "o_chi")
	if len(n.accounts) != 1 || n.accounts[0] != "rp_1" || !n.ctxOK {
		t.Fatalf("told = %v ctxOK=%v", n.accounts, n.ctxOK)
	}
	if !strings.Contains(logs.String(), "content reported") || !strings.Contains(logs.String(), "smtp refused") {
		t.Fatalf("logs = %s", logs)
	}
}

// One person reporting again and again causes five emails a minute at most;
// other people's reports still reach the admins.
func TestRepeatedAccountReportsDoNotFloodTheAdmins(t *testing.T) {
	clock := kernel.NewFakeClock(monday)
	repo := newMemRepo()
	n := &fakeNotifier{repo: repo}
	s, err := NewService(context.Background(), Deps{Store: repo, Clock: clock, Log: slog.New(slog.DiscardHandler), Notify: n})
	if err != nil {
		t.Fatal(err)
	}
	for i := range 8 {
		s.AccountReported(context.Background(), fmt.Sprintf("rp_%d", i), "o_chi")
	}
	if len(n.accounts) != 5 {
		t.Fatalf("emails for eight reports in a minute = %v", n.accounts)
	}
	s.AccountReported(context.Background(), "rp_bao", "o_bao")
	clock.Advance(mailWindow)
	s.AccountReported(context.Background(), "rp_later", "o_chi")
	if got := n.accounts[5:]; len(got) != 2 || got[0] != "rp_bao" || got[1] != "rp_later" {
		t.Fatalf("someone else's and a later report = %v", got)
	}
}
