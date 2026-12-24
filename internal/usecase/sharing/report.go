package sharing

import (
	"context"
	"fmt"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// report tells the admins about a copy its recipient blocked and reported
// with a snapshot of what was sent: the one piece of the
// copy's content an admin sees. It runs after the block committed, since
// the report is the account context's to store.
func (s *Service) report(ctx context.Context, row *Shared, why string) error {
	return s.fileReport(ctx, row, account.ReportAccount, "Blocked and reported by the person it was sent to", why)
}

// ReportShared tells the admins about a copy sent to owner, with their reason.
// The copy stays and nobody is blocked: reporting is also for content from
// someone the person wants to keep hearing from.
func (s *Service) ReportShared(ctx context.Context, owner kernel.OwnerID, id, why string) error {
	row, err := s.visible(ctx, s.d.Store, owner, id)
	if err != nil {
		return err
	}
	return s.fileReport(ctx, row, account.ReportCopy, "Reported by the person it was sent to", why)
}

// fileReport files a report about row's copy, as its recipient.
func (s *Service) fileReport(ctx context.Context, row *Shared, kind, reason, why string) error {
	reporter, err := s.d.Store.GetProfile(ctx, row.Recipient.Person)
	if err != nil {
		return err
	}
	if why = strings.TrimSpace(why); why != "" {
		reason += ": " + why
	}
	_, err = s.d.Accounts.FileReport(ctx, account.NewReport{Kind: kind, AccountID: row.Copy.Owner,
		TargetRef: row.Copy.ID, Title: row.Copy.Content.Title, Reason: reason,
		Reporter: reporter.Label(), By: row.Recipient.Person, Snapshot: row.Copy.Content.Title + "\n\n" + row.Copy.Content.Summary})
	if err != nil {
		return fmt.Errorf("report a shared copy: %w", err)
	}
	return nil
}
