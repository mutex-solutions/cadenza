package sharing

import (
	"context"
	"fmt"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// report tells the admins about a copy its recipient blocked and reported
// with a snapshot of what was sent: the one piece of the
// copy's content an admin sees. It runs after the block committed, since
// the report is the account context's to store.
func (s *Service) report(ctx context.Context, row *Shared, why string) error {
	reporter, err := s.d.Store.GetProfile(ctx, row.Recipient.Person)
	if err != nil {
		return err
	}
	reason := "Blocked and reported by the person it was sent to"
	if why = strings.TrimSpace(why); why != "" {
		reason += ": " + why
	}
	_, err = s.d.Accounts.FileReport(ctx, account.NewReport{Kind: account.ReportAccount, AccountID: row.Copy.Owner,
		TargetRef: row.Copy.ID, Title: row.Copy.Content.Title, Reason: reason,
		Reporter: reporter.Label(), By: row.Recipient.Person, Snapshot: row.Copy.Content.Title + "\n\n" + row.Copy.Content.Summary})
	if err != nil {
		return fmt.Errorf("report a blocked sender: %w", err)
	}
	return nil
}
