package legal

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Repo is the storage the legal context needs. Reports belong to the server,
// not to one account.
type Repo interface {
	CreateReport(ctx context.Context, r *Report) error
	// GetReport returns a kernel NotFound error when there is no such report.
	GetReport(ctx context.Context, id string) (*Report, error)
	// UpdateReport stores r's status, note, decision time and counter-notice
	// if the stored report still has status from; a Conflict error if
	// another decision changed it meanwhile.
	UpdateReport(ctx context.Context, r *Report, from string) error
	// ListReports returns the newest reports first, at most limit. Of a
	// longer page text it reads only the first ListedText+1 characters.
	ListReports(ctx context.Context, limit int) ([]Report, error)
	// DisablingReports returns every report whose content is down (disabled,
	// countered or upheld).
	DisablingReports(ctx context.Context) ([]Takedown, error)
	// CountReports counts reports waiting for a decision, and countered
	// takedowns whose waiting period ended before now.
	CountReports(ctx context.Context, now time.Time) (open, restoreDue int, err error)

	// AcceptTerms records that subject accepted a version of the terms. Accepting
	// the same version again keeps the first time.
	AcceptTerms(ctx context.Context, subject, version string, at time.Time) error
	// AcceptedTerms is the latest version subject accepted and when; "" if none.
	AcceptedTerms(ctx context.Context, subject string) (version string, at time.Time, err error)
}

// Notifier tells people what happens to a report (by email). It is nil when
// the server has no way to send.
type Notifier interface {
	// ReportReceived tells the owner and admins that a report arrived.
	ReportReceived(ctx context.Context, r Report) error
	// AccountReported tells the owner and admins that someone reported what
	// another person sent them.
	AccountReported(ctx context.Context, id string) error
	// TakenDown tells the account whose content was taken down.
	TakenDown(ctx context.Context, r Report, account kernel.OwnerID) error
	// CounterReceived passes the counter-notice on to the reporter and tells
	// the owner and admins it arrived.
	CounterReceived(ctx context.Context, r Report) error
}
