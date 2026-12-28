package sharing

import (
	"context"
	"fmt"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
)

// report tells the admins about a copy its recipient blocked and reported
// with a snapshot of what was sent: the one piece of the
// copy's content an admin sees. It runs after the block committed, since
// the report is the account context's to store.
func (s *Service) report(ctx context.Context, row *Shared, why string) error {
	return s.fileReport(ctx, blockReport(row, why))
}

// blockReport is what the admins get when row's recipient blocks its sender.
func blockReport(row *Shared, why string) account.NewReport {
	return newReport(row, account.ReportAccount, "Blocked and reported by the person it was sent to", why)
}

// checkBlockReason refuses a reason for blocking who sent copy id that the
// admins would not get, before anybody is blocked.
func (s *Service) checkBlockReason(ctx context.Context, owner kernel.OwnerID, id, why string) error {
	if err := checkReason(why); err != nil || strings.TrimSpace(why) == "" {
		return err
	}
	row, err := s.visible(ctx, s.d.Store, owner, id)
	if err != nil {
		return err
	}
	return s.d.Accounts.CheckRoom(ctx, blockReport(row, why))
}

// checkReason refuses a reason the account context would cut.
func checkReason(why string) error {
	return kernel.CheckChars("the reason", strings.TrimSpace(why), account.MaxPersonReason)
}

// ReportShared tells the admins about a copy sent to owner, with their reason
// and the version they had open (0 when they don't say).
// The copy stays and nobody is blocked: reporting is also for content from
// someone the person wants to keep hearing from.
func (s *Service) ReportShared(ctx context.Context, owner kernel.OwnerID, id, why string, seen int) error {
	if err := checkReason(why); err != nil {
		return err
	}
	row, err := s.visible(ctx, s.d.Store, owner, id)
	if err != nil {
		return err
	}
	in := newReport(row, account.ReportCopy, "Reported by the person it was sent to", why)
	in.SeenVersion = legal.OlderVersion(seen, row.Copy.Content.Version)
	return s.fileReport(ctx, in)
}

// newReport is a report about row's copy by its recipient, without their
// name. Every admin sees a report's title and reads it in the log, so the
// copy's own title goes into the snapshot, which only the admin handling the
// report opens.
func newReport(row *Shared, kind, reason, why string) account.NewReport {
	why = strings.TrimSpace(why)
	if why != "" {
		reason += ": " + why
	}
	title := "A copy sent to a person"
	if row.Recipient.Page {
		title = "A public page a person was told about"
	}
	return account.NewReport{Kind: kind, AccountID: row.Copy.Owner,
		TargetRef: row.Copy.ID, Title: title, Reason: reason, NoWords: why == "",
		By: row.Recipient.Person, Snapshot: snapshotOf(row.Copy.Content), ShownAt: row.Copy.UpdatedAt}
}

func (s *Service) fileReport(ctx context.Context, in account.NewReport) error {
	reporter, err := s.d.Store.GetProfile(ctx, in.By)
	if err != nil {
		return err
	}
	in.Reporter = reporter.Label()
	if _, err = s.d.Accounts.FileReport(ctx, in); err != nil {
		return fmt.Errorf("report a shared copy: %w", err)
	}
	return nil
}

// snapshotOf is what the admin handling a report sees: the copy's title,
// which version was reported (its sender may update it since) and its text,
// and what else it holds by name, since its files stay closed to them.
func snapshotOf(c CopyContent) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\nVersion %d\n\n%s", c.Title, c.Version, c.Summary)
	for _, a := range c.Post.Attachments {
		switch {
		case a.File != nil:
			fmt.Fprintf(&b, "\n[file: %s, %s]", a.File.Name, a.File.Type)
		case a.Template != "":
			name := template.ViewTitle(a.Data)
			if name == "" {
				name = a.Template
			}
			fmt.Fprintf(&b, "\n[filled template: %s]", name)
		}
	}
	return b.String()
}
