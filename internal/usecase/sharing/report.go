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

// maxReportReason leaves room for the words fileReport puts before the reason:
// the account context cuts a longer one without saying so.
const maxReportReason = 900

// ReportShared tells the admins about a copy sent to owner, with their reason.
// The copy stays and nobody is blocked: reporting is also for content from
// someone the person wants to keep hearing from.
func (s *Service) ReportShared(ctx context.Context, owner kernel.OwnerID, id, why string) error {
	if err := kernel.CheckText("reason", why, maxReportReason); err != nil {
		return err
	}
	row, err := s.visible(ctx, s.d.Store, owner, id)
	if err != nil {
		return err
	}
	return s.fileReport(ctx, row, account.ReportCopy, "Reported by the person it was sent to", why)
}

// fileReport files a report about row's copy, as its recipient. Every admin
// sees a report's title and reads it in the log, so the copy's own title goes
// into the snapshot, which only the admin handling the report opens.
func (s *Service) fileReport(ctx context.Context, row *Shared, kind, reason, why string) error {
	reporter, err := s.d.Store.GetProfile(ctx, row.Recipient.Person)
	if err != nil {
		return err
	}
	if why = strings.TrimSpace(why); why != "" {
		reason += ": " + why
	}
	_, err = s.d.Accounts.FileReport(ctx, account.NewReport{Kind: kind, AccountID: row.Copy.Owner,
		TargetRef: row.Copy.ID, Title: "A copy sent to a person", Reason: reason,
		Reporter: reporter.Label(), By: row.Recipient.Person, Snapshot: snapshotOf(row.Copy.Content)})
	if err != nil {
		return fmt.Errorf("report a shared copy: %w", err)
	}
	return nil
}

// snapshotOf is what the admin handling a report sees: the copy's title,
// which version was reported (its sender may update it since) and its text,
// and what else it holds by name, since its files stay closed to them.
func snapshotOf(c CopyContent) string {
	return fmt.Sprintf("%s\nVersion %d\n\n%s", c.Title, c.Version, textOf(c))
}

// textOf is a snapshot's part below its heading.
func textOf(c CopyContent) string {
	var b strings.Builder
	b.WriteString(c.Summary)
	for _, a := range c.Post.Attachments {
		switch {
		case a.File != nil:
			fmt.Fprintf(&b, "\n[file: %s, %s]", a.File.Name, a.File.Type)
		case a.Template != "":
			fmt.Fprintf(&b, "\n[filled template: %s]", a.Template)
		}
	}
	return b.String()
}
