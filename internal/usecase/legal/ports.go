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
	// OpenReportsOf returns the ids of the undecided reports about a page
	// and what is under it, newest first, at most limit.
	OpenReportsOf(ctx context.Context, page string, limit int) ([]string, error)
	// CountOpenNotices counts the undecided legal notices (IsNotice) about a
	// page and what is under it.
	CountOpenNotices(ctx context.Context, page string) (int, error)
	// CountOnReport adds one to an undecided report's More; false when it is
	// decided by now.
	CountOnReport(ctx context.Context, id string) (bool, error)
	// MissingReports returns the undecided reports about private links that
	// showed nothing when they arrived, at most limit: those that are no legal
	// notice (IsNotice) first, each oldest first. It fills ID, Reason, Path and
	// CreatedAt.
	MissingReports(ctx context.Context, limit int) ([]Report, error)
	// CountMissingReports counts those reports up to limit.
	CountMissingReports(ctx context.Context, limit int) (int, error)
	// MissingReportsAfter returns the next of them after the one that arrived at
	// at with this id, of any reason, oldest first, at most limit.
	MissingReportsAfter(ctx context.Context, at time.Time, id string, limit int) ([]Report, error)
	// ReportShows records on such a report that its address, now path, shows
	// something at at: it is none of them any more. One decided or gone by now
	// stays as it is.
	ReportShows(ctx context.Context, id, path string, at time.Time) error
	// DropMissingReport deletes such a report; false when it is decided or
	// gone by now.
	DropMissingReport(ctx context.Context, id string) (bool, error)
	// ListReports returns at most limit reports after the cursor (zero for
	// the first page): undecided legal notices first, then the other
	// undecided ones, then counter-notices, then what else is down, then the
	// decided, each newest first. Of a longer page text it reads only the first ListedText+1 characters.
	ListReports(ctx context.Context, after ReportCursor, limit int) (ReportPage, error)
	// SaveCounterLink stores the link to a report's counter-notice. It takes the
	// place of an earlier one, whose hash still finds the report. An empty hash
	// ends the link.
	SaveCounterLink(ctx context.Context, report string, l CounterLink) error
	// CounterLinkReport is the report a link with this hash was made for, and
	// whether it is still that report's link; a kernel NotFound error without one.
	CounterLinkReport(ctx context.Context, hash string) (report string, current bool, err error)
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

// CounterLink is what is stored of the reporter's link to a counter-notice.
type CounterLink struct {
	Hash        string // of the secret that opens it
	Sent        bool   // its email went out
	SenderShown bool   // Counter.SenderShown
}

// Notifier tells people what happens to a report (by email). It is nil when
// the server has no way to send.
type Notifier interface {
	// ReportReceived tells the owner and admins that a report arrived.
	ReportReceived(ctx context.Context, r Report) error
	// MoreReports tells the owner and admins how many reports arrived since
	// the last email about one.
	MoreReports(ctx context.Context, n int) error
	// AccountReported tells the owner and admins that someone reported what
	// another person sent them.
	AccountReported(ctx context.Context, id string) error
	// TakenDown tells the account whose content was taken down.
	TakenDown(ctx context.Context, r Report, account kernel.OwnerID) error
	// CounterLink emails the reporter the link with this secret to the
	// counter-notice; false when the server can't send email now.
	CounterLink(ctx context.Context, r Report, secret string) (sent bool, err error)
	// CounterReceived tells the owner and admins that a counter-notice arrived.
	CounterReceived(ctx context.Context, r Report) error
}
