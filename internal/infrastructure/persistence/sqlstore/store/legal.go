package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
)

// Legal returns the repo for package legal.
func (s *Store) Legal() legal.Repo { return s.base() }

var _ legal.Repo = (*repo)(nil)

func (r *repo) CreateReport(ctx context.Context, x *legal.Report) error {
	return wrap(r.q.CreateReport(ctx, db.CreateReportParams{ID: x.ID, Reason: x.Reason, Path: x.Path, Name: x.Name,
		Email: x.Email, Details: x.Details, Signature: x.Signature, Status: x.Status, CreatedAt: ms(x.CreatedAt),
		ShownTitle: x.Shown.Title, ShownSummary: x.Shown.Summary, ShownVersion: int64(x.Shown.Version), ShownAt: msOrZero(x.Shown.At),
		SeenVersion: int64(x.SeenVersion)}), "create report")
}

func (r *repo) GetReport(ctx context.Context, id string) (*legal.Report, error) {
	x, err := r.q.GetReport(ctx, id)
	if err := notFound(err, "report"); err != nil {
		return nil, err
	}
	out := toReport(x)
	return &out, nil
}

func (r *repo) UpdateReport(ctx context.Context, x *legal.Report, from string) error {
	p := db.UpdateReportParams{ID: x.ID, FromStatus: from, Status: x.Status, Note: x.Note}
	if !x.DecidedAt.IsZero() {
		p.DecidedAt = nullMS(&x.DecidedAt)
	}
	if c := x.Counter; c != nil {
		p.CounterName, p.CounterEmail, p.CounterAddress, p.CounterDetails, p.CounterSignature =
			c.Name, c.Email, c.Address, c.Details, c.Signature
		p.CounterAt, p.RestoreAfter = nullMS(&c.At), nullMS(&c.RestoreAfter)
	}
	n, err := r.q.UpdateReport(ctx, p)
	if err != nil {
		return wrap(err, "update report")
	}
	if n == 0 {
		return kernel.Conflict("report %s changed meanwhile", x.ID).WithFix("reload the reports and decide again")
	}
	return nil
}

func (r *repo) MoveReports(ctx context.Context, from, to string) error {
	return wrap(r.q.MoveReports(ctx, db.MoveReportsParams{FromPath: from, ToPath: to}), "move a page's reports")
}

func (r *repo) ListReports(ctx context.Context, limit int) ([]legal.Report, error) {
	rs, err := r.q.ListReports(ctx, int64(limit))
	if err != nil {
		return nil, wrap(err, "list reports")
	}
	out := make([]legal.Report, 0, len(rs))
	for _, x := range rs {
		out = append(out, toReport(db.Report(x)))
	}
	return out, nil
}

func (r *repo) DisablingReports(ctx context.Context) ([]legal.Takedown, error) {
	rs, err := r.q.DisablingReports(ctx)
	if err != nil {
		return nil, wrap(err, "list takedowns")
	}
	out := make([]legal.Takedown, 0, len(rs))
	for _, x := range rs {
		out = append(out, legal.Takedown{ReportID: x.ID, Path: x.Path, Status: x.Status})
	}
	return out, nil
}

func (r *repo) CountReports(ctx context.Context, now time.Time) (open, restoreDue int, err error) {
	c, err := r.q.CountReports(ctx, nullMS(&now))
	return int(c.Open), int(c.RestoreDue), wrap(err, "count reports")
}

func (r *repo) AcceptTerms(ctx context.Context, subject, version string, at time.Time) error {
	return wrap(r.q.AcceptTerms(ctx, db.AcceptTermsParams{Subject: subject, Version: version, AcceptedAt: ms(at)}), "record accepted terms")
}

func (r *repo) AcceptedTerms(ctx context.Context, subject string) (string, time.Time, error) {
	x, err := r.q.AcceptedTerms(ctx, subject)
	if errors.Is(err, sql.ErrNoRows) {
		return "", time.Time{}, nil
	}
	if err != nil {
		return "", time.Time{}, wrap(err, "read accepted terms")
	}
	return x.Version, tm(x.AcceptedAt), nil
}

// msOrZero is t in milliseconds, and 0 for a time that was not recorded.
func msOrZero(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return ms(t)
}

// tmOrZero is the inverse of msOrZero.
func tmOrZero(v int64) time.Time {
	if v == 0 {
		return time.Time{}
	}
	return tm(v)
}

func toReport(x db.Report) legal.Report {
	out := legal.Report{ID: x.ID, Reason: x.Reason, Path: x.Path, Name: x.Name, Email: x.Email, Details: x.Details,
		Signature: x.Signature, Status: x.Status, Note: x.Note, CreatedAt: tm(x.CreatedAt),
		Shown: legal.Shown{Title: x.ShownTitle, Summary: x.ShownSummary, Version: int(x.ShownVersion), At: tmOrZero(x.ShownAt)}, SeenVersion: int(x.SeenVersion)}
	if t := nullTime(x.DecidedAt); t != nil {
		out.DecidedAt = *t
	}
	if x.CounterAt.Valid {
		out.Counter = &legal.Counter{Name: x.CounterName, Email: x.CounterEmail, Address: x.CounterAddress,
			Details: x.CounterDetails, Signature: x.CounterSignature, At: tm(x.CounterAt.Int64), RestoreAfter: tm(x.RestoreAfter.Int64)}
	}
	return out
}
