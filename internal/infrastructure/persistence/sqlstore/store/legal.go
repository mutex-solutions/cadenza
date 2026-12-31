package store

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
)

// Legal returns the repo for package legal.
func (s *Store) Legal() legal.Repo { return s.base() }

var _ legal.Repo = (*repo)(nil)

// CreateReport keeps the page's text only when no earlier report has it. Two at
// the same moment can both keep it, which only takes room: a report never
// names one whose text isn't stored.
func (r *repo) CreateReport(ctx context.Context, x *legal.Report) error {
	text, from := x.Shown.Summary, ""
	if text != "" && x.Shown.Version > 0 {
		first, err := r.q.ReportWithText(ctx, db.ReportWithTextParams{Page: x.Page(), ShownVersion: int64(x.Shown.Version),
			ShownAt: msOrZero(x.Shown.At), ShownSummary: text})
		if err != nil {
			return wrap(err, "look for the reported text")
		}
		if len(first) > 0 {
			text, from = "", first[0]
		}
	}
	var owner sql.NullString
	if x.PageOwner != nil {
		owner = sql.NullString{String: string(*x.PageOwner), Valid: true}
	}
	return wrap(r.q.CreateReport(ctx, db.CreateReportParams{PageOwner: owner, ID: x.ID, Reason: x.Reason, Path: x.Path, Name: x.Name,
		Email: x.Email, Details: x.Details, Signature: x.Signature, Status: x.Status, CreatedAt: ms(x.CreatedAt),
		ShownTitle: x.Shown.Title, ShownSummary: text, ShownVersion: int64(x.Shown.Version), ShownAt: msOrZero(x.Shown.At),
		SeenVersion: int64(x.SeenVersion), TextFrom: from}), "create report")
}

func (r *repo) GetReport(ctx context.Context, id string) (*legal.Report, error) {
	x, err := r.q.GetReport(ctx, id)
	if err := notFound(err, "report"); err != nil {
		return nil, err
	}
	if x.Report.TextFrom != "" {
		x.Report.ShownSummary = x.FirstText
	}
	out := toReport(x.Report, x.CounterLink)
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

func (r *repo) OpenReportsOf(ctx context.Context, page string, limit int) ([]string, error) {
	ids, err := r.q.OpenReportsOf(ctx, db.OpenReportsOfParams{Page: page, RowLimit: int64(limit)})
	return ids, wrap(err, "list a page's open reports")
}

func (r *repo) CountOpenNotices(ctx context.Context, page string) (int, error) {
	n, err := r.q.CountOpenNotices(ctx, page)
	return int(n), wrap(err, "count a page's open notices")
}

func (r *repo) CountOnReport(ctx context.Context, id string) (bool, error) {
	n, err := r.q.CountOnReport(ctx, id)
	return n > 0, wrap(err, "count a further report")
}

func (r *repo) MissingReports(ctx context.Context, limit int) ([]legal.Report, error) {
	rs, err := r.q.MissingReports(ctx, int64(limit))
	out := make([]legal.Report, 0, len(rs))
	for _, x := range rs {
		out = append(out, legal.Report{ID: x.ID, Reason: x.Reason, Path: x.Path, Status: legal.ReportReceived, CreatedAt: tm(x.CreatedAt)})
	}
	return out, wrap(err, "list reports about nothing")
}

func (r *repo) CountMissingReports(ctx context.Context, limit int) (int, error) {
	n, err := r.q.CountMissingReports(ctx, int64(limit))
	return int(n), wrap(err, "count reports about nothing")
}

func (r *repo) MissingReportsAfter(ctx context.Context, at time.Time, id string, limit int) ([]legal.Report, error) {
	rs, err := r.q.MissingReportsAfter(ctx, db.MissingReportsAfterParams{AfterAt: ms(at), AfterID: id, RowLimit: int64(limit)})
	out := make([]legal.Report, 0, len(rs))
	for _, x := range rs {
		out = append(out, legal.Report{ID: x.ID, Reason: x.Reason, Path: x.Path, Status: legal.ReportReceived, CreatedAt: tm(x.CreatedAt)})
	}
	return out, wrap(err, "list the next reports about nothing")
}

func (r *repo) ReportShows(ctx context.Context, id, path string, at time.Time) error {
	return wrap(r.q.ReportShows(ctx, db.ReportShowsParams{ID: id, Path: path, ShownAt: ms(at)}), "record that a reported address shows something")
}

func (r *repo) DropMissingReport(ctx context.Context, id string) (bool, error) {
	n, err := r.q.DropMissingReport(ctx, id)
	return n > 0, wrap(err, "drop a report about nothing")
}

func (r *repo) ListReports(ctx context.Context, after legal.ReportCursor, limit int) (legal.ReportPage, error) {
	rs, err := r.q.ListReports(ctx, db.ListReportsParams{AfterPlace: int64(after.Place), AfterAt: after.CreatedAt, AfterID: after.ID,
		RowLimit: int64(limit) + 1})
	if err != nil {
		return legal.ReportPage{}, wrap(err, "list reports")
	}
	var out legal.ReportPage
	if len(rs) > 0 {
		out.Pending, out.Decided = int(rs[0].Pending), int(rs[0].Decided)
	}
	if len(rs) > limit {
		rs = rs[:limit]
		last := rs[limit-1]
		out.Next = &legal.ReportCursor{Place: int(last.Place), CreatedAt: last.CreatedAt, ID: last.ID}
	}
	for _, x := range rs {
		out.Reports = append(out.Reports, toReport(db.Report{PageOwner: x.PageOwner, ID: x.ID, Reason: x.Reason, Path: x.Path, Name: x.Name, Email: x.Email,
			Details: x.Details, Signature: x.Signature, Status: x.Status, Note: x.Note, CreatedAt: x.CreatedAt, DecidedAt: x.DecidedAt,
			CounterName: x.CounterName, CounterEmail: x.CounterEmail, CounterAddress: x.CounterAddress, CounterDetails: x.CounterDetails,
			CounterSignature: x.CounterSignature, CounterAt: x.CounterAt, RestoreAfter: x.RestoreAfter, ShownTitle: x.ShownTitle,
			ShownSummary: x.ShownSummary, ShownVersion: x.ShownVersion, ShownAt: x.ShownAt, SeenVersion: x.SeenVersion}, x.CounterLink))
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

// A report's row in the settings has the hash of its link to the
// counter-notice, after counterSent once the email went out and counterShown
// when the reporter sees who sent the notice. Every link made has a row that
// names its report.
const (
	counterNotice = "counter_notice:"
	counterLink   = "counter_link:"
	counterSent   = "sent:"
	counterShown  = "shown:"
)

func (r *repo) SaveCounterLink(ctx context.Context, report string, l legal.CounterLink) error {
	value := l.Hash
	if l.SenderShown {
		value = counterShown + value
	}
	if l.Sent {
		value = counterSent + value
	}
	if l.Hash != "" {
		if err := r.SetSetting(ctx, counterLink+l.Hash, report); err != nil {
			return err
		}
	}
	return r.SetSetting(ctx, counterNotice+report, value)
}

// readCounterLink is the inverse of the value SaveCounterLink stores.
func readCounterLink(value string) (l legal.CounterLink) {
	value, l.Sent = strings.CutPrefix(value, counterSent)
	l.Hash, l.SenderShown = strings.CutPrefix(value, counterShown)
	return l
}

func (r *repo) CounterLinkReport(ctx context.Context, hash string) (string, bool, error) {
	report, err := r.GetSetting(ctx, counterLink+hash)
	if err != nil {
		return "", false, err
	}
	now, err := r.GetSetting(ctx, counterNotice+report)
	return report, readCounterLink(now).Hash == hash, err
}

// toReport is a stored report; link is its row in the settings, or "".
func toReport(x db.Report, link string) legal.Report {
	out := legal.Report{ID: x.ID, Reason: x.Reason, Path: x.Path, Name: x.Name, Email: x.Email, Details: x.Details,
		Signature: x.Signature, Status: x.Status, Note: x.Note, CreatedAt: tm(x.CreatedAt),
		Shown: legal.Shown{Title: x.ShownTitle, Summary: x.ShownSummary, Version: int(x.ShownVersion), At: tmOrZero(x.ShownAt)}, SeenVersion: int(x.SeenVersion)}
	if x.PageOwner.Valid {
		out.PageOwner = new(kernel.OwnerID(x.PageOwner.String))
	}
	if x.Status == legal.ReportReceived { // its note is a number, see CountOnReport
		out.Note = ""
		out.More, _ = strconv.Atoi(x.Note)
	}
	if t := nullTime(x.DecidedAt); t != nil {
		out.DecidedAt = *t
	}
	if x.CounterAt.Valid {
		l := readCounterLink(link)
		out.Counter = &legal.Counter{Name: x.CounterName, Email: x.CounterEmail, Address: x.CounterAddress,
			Details: x.CounterDetails, Signature: x.CounterSignature, At: tm(x.CounterAt.Int64), RestoreAfter: tm(x.RestoreAfter.Int64),
			PassedOn: l.Sent, SenderShown: l.SenderShown}
	}
	return out
}
