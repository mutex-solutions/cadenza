package legal

import (
	"context"
	"log/slog"
	"path"
	"sync/atomic"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// listLimit is the most reports the operator's list shows.
const listLimit = 500

// Deps are what the service needs.
type Deps struct {
	Store Repo
	Clock kernel.Clock
	Log   *slog.Logger
	// Hosts are the host names this server answers on (the API's and the
	// web app's); reports name addresses on them.
	Hosts []string
	// TermsVersion is the version of the terms people must accept; empty
	// when the server has none.
	TermsVersion string
}

// Service runs reports, takedowns and terms acceptance.
type Service struct {
	d Deps
	// down maps each taken-down path to its report id. The server is the
	// database's only writer, so the copy here stays current.
	down atomic.Pointer[map[string]string]
}

// NewService loads which content is down, so Disabled answers from memory.
func NewService(ctx context.Context, d Deps) (*Service, error) {
	s := &Service{d: d}
	return s, s.reload(ctx)
}

// Report stores a report from the public form. It changes nothing until the
// operator decides it.
func (s *Service) Report(ctx context.Context, in spec.ReportInput) (spec.ReportOutput, error) {
	r, err := NewReport(in, s.d.Hosts, s.d.Clock.Now())
	if err != nil {
		return spec.ReportOutput{}, err
	}
	if err := s.d.Store.CreateReport(ctx, r); err != nil {
		return spec.ReportOutput{}, err
	}
	s.d.Log.Warn("content reported; the operator must decide it", "report", r.ID, "reason", r.Reason, "path", r.Path)
	return spec.ReportOutput{ID: r.ID, Status: r.Status}, nil
}

// Counter records a counter-notice against a takedown in force.
func (s *Service) Counter(ctx context.Context, id string, in spec.CounterInput) (spec.CounterOutput, error) {
	r, err := s.get(ctx, id)
	if err != nil {
		return spec.CounterOutput{}, err
	}
	from := r.Status
	if err := r.AddCounter(in, s.d.Clock.Now()); err != nil {
		return spec.CounterOutput{}, err
	}
	if err := s.d.Store.UpdateReport(ctx, r, from); err != nil {
		return spec.CounterOutput{}, err
	}
	s.d.Log.Warn("counter-notice received", "report", r.ID, "restore_after", r.Counter.RestoreAfter)
	return spec.CounterOutput{ID: r.ID, Status: r.Status, RestoreAfter: kernel.Millis(r.Counter.RestoreAfter)}, nil
}

// Decide applies the operator's decision and takes the content down or
// brings it back at once.
func (s *Service) Decide(ctx context.Context, id string, in spec.DecideReportInput) (spec.Report, error) {
	r, err := s.get(ctx, id)
	if err != nil {
		return spec.Report{}, err
	}
	from := r.Status
	if err := r.Decide(in.Action, in.Note, s.d.Clock.Now()); err != nil {
		return spec.Report{}, err
	}
	if err := s.d.Store.UpdateReport(ctx, r, from); err != nil {
		return spec.Report{}, err
	}
	s.d.Log.Info("report decided", "report", r.ID, "action", in.Action, "status", r.Status)
	return toSpec(*r), s.reload(ctx)
}

// List is every report, newest first, for the operator.
func (s *Service) List(ctx context.Context) (spec.ReportList, error) {
	rs, err := s.d.Store.ListReports(ctx, listLimit)
	if err != nil {
		return spec.ReportList{}, err
	}
	out := spec.ReportList{Reports: make([]spec.Report, 0, len(rs))}
	for _, r := range rs {
		out.Reports = append(out.Reports, toSpec(r))
	}
	return out, nil
}

// Counts are the reports waiting for a decision and the countered takedowns
// due for restoring (for metrics and alerts).
func (s *Service) Counts(ctx context.Context) (open, restoreDue int, err error) {
	return s.d.Store.CountReports(ctx, s.d.Clock.Now())
}

// Disabled reports whether p, or a path it is under, was taken down, and by
// which report.
func (s *Service) Disabled(p string) (reportID string, down bool) {
	m := *s.down.Load()
	if len(m) == 0 {
		return "", false
	}
	for p = path.Clean("/" + p); p != "/"; p = path.Dir(p) {
		if id, ok := m[p]; ok {
			return id, true
		}
	}
	return "", false
}

func (s *Service) get(ctx context.Context, id string) (*Report, error) {
	if !kernel.HasPrefix(id, "rp") {
		return nil, kernel.NotFound("report %s not found", id)
	}
	r, err := s.d.Store.GetReport(ctx, id)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, kernel.NotFound("report %s not found", id).WithFix("check the report id in the takedown notice")
	}
	return r, err
}

func (s *Service) reload(ctx context.Context) error {
	byID, err := s.d.Store.DisablingReports(ctx)
	if err != nil {
		return err
	}
	byPath := make(map[string]string, len(byID))
	for id, p := range byID {
		byPath[p] = id
	}
	s.down.Store(&byPath)
	return nil
}

func toSpec(r Report) spec.Report {
	out := spec.Report{ID: r.ID, Reason: r.Reason, Path: r.Path, Name: r.Name, Email: r.Email, Details: r.Details,
		Signature: r.Signature, Status: r.Status, Note: r.Note, CreatedAt: kernel.Millis(r.CreatedAt)}
	if !r.DecidedAt.IsZero() {
		out.DecidedAt = kernel.Millis(r.DecidedAt)
	}
	if c := r.Counter; c != nil {
		out.Counter = &spec.Counter{Name: c.Name, Email: c.Email, Address: c.Address, Details: c.Details,
			Signature: c.Signature, At: kernel.Millis(c.At), RestoreAfter: kernel.Millis(c.RestoreAfter)}
	}
	return out
}
