package legal

import (
	"context"
	"log/slog"
	"path"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Deps are what the service needs.
type Deps struct {
	// CheckTarget is what the address shows now, and KindNotFound when it
	// shows nothing.
	CheckTarget func(ctx context.Context, path string) (Shown, error)
	Store       Repo
	Clock       kernel.Clock
	Log         *slog.Logger
	// Hosts are the host names this server answers on (the API's and the
	// web app's); reports name addresses on them.
	Hosts []string
	// TermsVersion is the version of the terms people must accept; empty
	// when the server has none.
	TermsVersion string
	// Contact is the https or mailto address where people reach the operator;
	// empty when the server names none.
	Contact string
	// Notify, when set, emails the people a report, takedown or
	// counter-notice concerns.
	Notify Notifier
	// TellTakenDown, when set, puts a notice in the apps of the account
	// whose content at the path was taken down, and returns that account.
	TellTakenDown func(ctx context.Context, path string) (kernel.OwnerID, error)
	// PageOwner, when set, is the account the content at the path belongs
	// to, and OtherAdmin whether the server has an admin besides this one.
	// With both, DecideAs keeps an admin from deciding about their own page.
	PageOwner  func(ctx context.Context, path string) (kernel.OwnerID, error)
	OtherAdmin func(ctx context.Context, admin kernel.OwnerID) (bool, error)
	// CheckAdmin, when set, refuses an account that is not an admin who can act
	// now: DecideAs asks, since the request may have come in while it was.
	CheckAdmin func(ctx context.Context, admin kernel.OwnerID) error
	// TraceTakedown, when set, writes that the content at the path went down, or
	// is back, where its owner reads what was done on it.
	TraceTakedown func(ctx context.Context, path string, down bool) error
	// TellReaders, when set, tells the apps of the people the content at the
	// path was sent to that it went down or came back.
	TellReaders func(ctx context.Context, path string) error
}

// takedowns is what is down by path, and the length of the longest path.
type takedowns struct {
	byPath  map[string]Takedown
	longest int
}

// Service runs reports, takedowns and terms acceptance.
type Service struct {
	d Deps
	// down holds what is down, by path. The server is the database's only
	// writer, so the copy here stays current.
	down atomic.Pointer[takedowns]
	// loading holds one token while down is loaded, so an older read never
	// replaces a newer one.
	loading chan struct{}
	// mails limits the emails about reports people make while signed in.
	mails mailLimit
	// keeping lets one report at a time find out whether its page has room.
	keeping sync.Mutex
	// looked is the last report makeRoom looked at again; keeping guards it.
	looked lookedAt
	// reports gathers the emails about the public form's reports.
	reports gathered
}

// NewService loads which content is down, so Disabled answers from memory.
func NewService(ctx context.Context, d Deps) (*Service, error) {
	s := &Service{d: d, loading: make(chan struct{}, 1)}
	return s, s.reload(ctx)
}

// Report stores a report from the public form. It changes nothing until the
// operator decides it.
func (s *Service) Report(ctx context.Context, in ReportInput) (ReportOutput, error) {
	r, err := NewReport(in, s.d.Hosts, s.d.Clock.Now())
	if err != nil {
		return ReportOutput{}, err
	}
	if s.d.CheckTarget == nil {
		return ReportOutput{}, kernel.Unavailable("reporting is unavailable")
	}
	shown, err := s.d.CheckTarget(ctx, r.Path)
	missing := kernel.Is(err, kernel.KindNotFound)
	// A private link looks the same whether it exists or not, so its report is
	// kept either way. The log tells the operator.
	if err != nil && (!missing || !strings.HasPrefix(r.Path, "/s/")) {
		if missing {
			return ReportOutput{}, kernel.Invalid("there is no content at this address").WithFix("paste the link to the copy or file")
		}
		return ReportOutput{}, err
	}
	r.keepShown(shown, in.Version)
	on, err := s.keep(ctx, r, missing)
	if err != nil {
		return ReportOutput{}, err
	}
	if on != "" { // only counted
		s.d.Log.WarnContext(ctx, "content reported again; its page has many open reports, so this one is only counted", "report", on, "reason", r.Reason, "path", r.Path)
		s.reports.add()
		return ReportOutput{ID: on, Status: ReportCounted}, nil
	}
	s.d.Log.WarnContext(ctx, "content reported; the operator must decide it", "report", r.ID, "reason", r.Reason, "path", r.Path, "exists", !missing)
	s.notify(ctx, *r)
	return ReportOutput{ID: r.ID, Status: r.Status}, nil
}

// notify tells the admins about a stored report, at once or together with
// others (MailWaiting). A failed email never fails
// the report: it is stored, the log says so, and Settings lists it. The
// reporter hanging up must not cancel the email, so ctx's end is ignored.
func (s *Service) notify(ctx context.Context, r Report) {
	if s.d.Notify == nil || !s.reports.first(s.d.Clock.Now()) {
		return
	}
	s.logUnsent(ctx, r.ID, s.d.Notify.ReportReceived(context.WithoutCancel(ctx), r))
}

func (s *Service) logUnsent(ctx context.Context, report string, err error) {
	if err != nil {
		s.d.Log.ErrorContext(ctx, "emailing the admins about a report failed", "report", report, "err", err)
	}
}

// Counter records a counter-notice against a takedown in force.
func (s *Service) Counter(ctx context.Context, id string, in CounterInput) (CounterOutput, error) {
	r, err := s.get(ctx, id)
	if err != nil {
		return CounterOutput{}, err
	}
	from := r.Status
	if err := r.AddCounter(in, s.d.Clock.Now()); err != nil {
		return CounterOutput{}, err
	}
	if err := s.d.Store.UpdateReport(ctx, r, from); err != nil {
		return CounterOutput{}, err
	}
	s.d.Log.WarnContext(ctx, "counter-notice received", "report", r.ID, "restore_after", r.Counter.RestoreAfter)
	// The notice is stored: a failure here only leaves the page offering one.
	if err := s.reload(context.WithoutCancel(ctx)); err != nil {
		s.d.Log.ErrorContext(ctx, "reloading what is taken down failed", "report", r.ID, "err", err)
	}
	if s.d.Notify != nil {
		if err := s.d.Notify.CounterReceived(context.WithoutCancel(ctx), *r); err != nil {
			s.d.Log.ErrorContext(ctx, "emailing the reporter and the admins about a counter-notice failed", "report", r.ID, "err", err)
		}
	}
	return CounterOutput{ID: r.ID, Status: r.Status, RestoreAfter: kernel.Millis(r.Counter.RestoreAfter)}, nil
}

// checkAdmin refuses an account that is no admin now: its request may have
// come in while it still was one.
func (s *Service) checkAdmin(ctx context.Context, admin kernel.OwnerID) error {
	if s.d.CheckAdmin == nil {
		return nil
	}
	return s.d.CheckAdmin(ctx, admin)
}

// DecideAs is Decide by one admin. A report about that admin's own page is
// for another admin, if the server has one.
func (s *Service) DecideAs(ctx context.Context, admin kernel.OwnerID, id string, in DecideReportInput) (OperatorReport, error) {
	if err := s.checkAdmin(ctx, admin); err != nil {
		return OperatorReport{}, err
	}
	r, err := s.get(ctx, id)
	if err != nil {
		return OperatorReport{}, err
	}
	other, err := s.otherAdmin(ctx, admin)
	if err != nil {
		return OperatorReport{}, err
	}
	if other {
		own, err := s.ownPage(ctx, admin, r.Path)
		if err != nil {
			return OperatorReport{}, err
		}
		if own {
			return OperatorReport{}, kernel.Forbidden("this report is about your own page").WithFix("another admin of this server decides it")
		}
	}
	return s.Decide(ctx, id, in)
}

// otherAdmin reports whether an admin besides this one can decide.
func (s *Service) otherAdmin(ctx context.Context, admin kernel.OwnerID) (bool, error) {
	if s.d.PageOwner == nil || s.d.OtherAdmin == nil {
		return false, nil
	}
	return s.d.OtherAdmin(ctx, admin)
}

// ownPage reports whether the page at path belongs to admin.
func (s *Service) ownPage(ctx context.Context, admin kernel.OwnerID, path string) (bool, error) {
	owner, err := s.d.PageOwner(ctx, path)
	if kernel.Is(err, kernel.KindNotFound) {
		return false, nil
	}
	return err == nil && owner == admin, err
}

// Decide applies the operator's decision and takes the content down or
// brings it back at once.
func (s *Service) Decide(ctx context.Context, id string, in DecideReportInput) (OperatorReport, error) {
	r, err := s.get(ctx, id)
	if err != nil {
		return OperatorReport{}, err
	}
	from := r.Status
	if r.Decided(in.Action) {
		// Decided so in another tab or by another admin: that decision stands.
		return toSpec(*r), s.reload(context.WithoutCancel(ctx))
	}
	if err := r.Decide(in.Action, in.Note, s.d.Clock.Now()); err != nil {
		return OperatorReport{}, err
	}
	_, was := s.Disabled(r.Path)
	if err := s.d.Store.UpdateReport(ctx, r, from); err != nil {
		if kernel.Is(err, kernel.KindConflict) {
			return s.overtaken(ctx, id, from, in.Action, err)
		}
		return OperatorReport{}, err
	}
	s.d.Log.InfoContext(ctx, "report decided", "report", r.ID, "action", in.Action, "status", r.Status)
	// The decision is stored: the caller hanging up must not leave the page as it was.
	if err := s.reload(context.WithoutCancel(ctx)); err != nil {
		return OperatorReport{}, err
	}
	s.traceTakedown(context.WithoutCancel(ctx), *r, was)
	if from == ReportReceived && r.Status == ReportDisabled {
		s.tellTakenDown(context.WithoutCancel(ctx), *r)
	}
	if s.d.TellReaders != nil && isDown(from) != isDown(r.Status) {
		if err := s.d.TellReaders(context.WithoutCancel(ctx), r.Path); err != nil {
			s.d.Log.ErrorContext(ctx, "telling the readers about a takedown failed", "report", r.ID, "err", err)
		}
	}
	return toSpec(*r), nil
}

// overtaken answers a decision that another one, or a counter-notice, came
// before: the same decision stands and nobody is told again, any other says
// where the report is now.
func (s *Service) overtaken(ctx context.Context, id, from, action string, lost error) (OperatorReport, error) {
	r, err := s.get(ctx, id)
	if err != nil {
		return OperatorReport{}, err
	}
	if r.Decided(action) {
		return toSpec(*r), s.reload(context.WithoutCancel(ctx))
	}
	if r.Status == from {
		return OperatorReport{}, lost
	}
	return OperatorReport{}, kernel.Conflict("report %s changed meanwhile: %s", id, standing(r.Status)).
		WithFix("reload the reports to see where it stands")
}

// isDown reports whether a report with this status keeps its content down.
func isDown(status string) bool {
	return status == ReportDisabled || status == ReportCountered || status == ReportUpheld
}

// traceTakedown writes the line of a decision that took r's content down or
// brought it back; was is whether it was down before. Another report can hold
// the same content down already, or still.
func (s *Service) traceTakedown(ctx context.Context, r Report, was bool) {
	_, down := s.Disabled(r.Path)
	if s.d.TraceTakedown == nil || down == was {
		return
	}
	if err := s.d.TraceTakedown(ctx, r.Path, down); err != nil {
		s.d.Log.ErrorContext(ctx, "writing a takedown into the trace failed", "report", r.ID, "err", err)
	}
}

// tellTakenDown tells the account whose content went down: a notice in
// their apps, and an email when the server can send. The takedown stands
// whether or not they could be told; the log says when they could not.
func (s *Service) tellTakenDown(ctx context.Context, r Report) {
	if s.d.TellTakenDown == nil {
		return
	}
	account, err := s.d.TellTakenDown(ctx, r.Path)
	if err != nil {
		s.d.Log.ErrorContext(ctx, "telling the account about a takedown failed", "report", r.ID, "err", err)
		return
	}
	if s.d.Notify == nil {
		return
	}
	if err := s.d.Notify.TakenDown(ctx, r, account); err != nil {
		s.d.Log.ErrorContext(ctx, "emailing the account about a takedown failed", "report", r.ID, "err", err)
	}
}

// Down reports whether the content at link, an address on this server, is
// taken down.
func (s *Service) Down(link string) bool {
	if len(s.down.Load().byPath) == 0 {
		return false
	}
	p, err := TargetPath(link, s.d.Hosts)
	if err != nil {
		return false
	}
	_, down := s.Disabled(p)
	return down
}

// List is one page of reports for the operator, the ones to decide first. Of
// a long page it has only the beginning.
func (s *Service) List(ctx context.Context, q ReportsQuery) (ReportList, error) {
	after, err := parseReportCursor(q.Cursor)
	if err != nil {
		return ReportList{}, err
	}
	limit, err := listed(q.Limit)
	if err != nil {
		return ReportList{}, err
	}
	page, err := s.d.Store.ListReports(ctx, after, limit)
	if err != nil {
		return ReportList{}, err
	}
	out := ReportList{Reports: make([]OperatorReport, 0, len(page.Reports)), Pending: page.Pending, Decided: page.Decided}
	if page.Next != nil {
		out.Next = page.Next.String()
	}
	for _, r := range page.Reports {
		whole := r.Shown.Summary
		r.Shown.Summary = kernel.ClipChars(whole, ListedText)
		listed := toSpec(r)
		if listed.Shown != nil {
			listed.Shown.Cut = r.Shown.Summary != whole
		}
		out.Reports = append(out.Reports, listed)
	}
	return out, nil
}

// ListAs is List for one admin. Of a report about that admin's own page,
// while another admin can decide it, it leaves out who sent it and their
// words, which can say it too.
func (s *Service) ListAs(ctx context.Context, admin kernel.OwnerID, q ReportsQuery) (ReportList, error) {
	if err := s.checkAdmin(ctx, admin); err != nil {
		return ReportList{}, err
	}
	out, err := s.List(ctx, q)
	if err != nil {
		return ReportList{}, err
	}
	other, err := s.otherAdmin(ctx, admin)
	if err != nil || !other {
		return out, err
	}
	own := map[string]bool{} // by path: a page is often reported more than once
	for i := range out.Reports {
		r := &out.Reports[i]
		mine, known := own[r.Path]
		if !known {
			if mine, err = s.ownPage(ctx, admin, r.Path); err != nil {
				return ReportList{}, err
			}
			own[r.Path] = mine
		}
		if mine {
			hideReporter(r)
		}
	}
	return out, nil
}

// hideReporter leaves out of a report about an admin's own page who sent it,
// and their words and the deciding admin's note, which can say it too. The
// counter-notice, with its sender's address, is for the admins who decide.
func hideReporter(r *OperatorReport) {
	r.Counter = nil
	r.Own, r.Name, r.Email, r.Details, r.Signature, r.Note = true, "", "", "", "", ""
}

// ViewAs is one report for one admin, with all of the page's text. It hides
// what ListAs hides.
func (s *Service) ViewAs(ctx context.Context, admin kernel.OwnerID, id string) (OperatorReport, error) {
	if err := s.checkAdmin(ctx, admin); err != nil {
		return OperatorReport{}, err
	}
	r, err := s.get(ctx, id)
	if err != nil {
		return OperatorReport{}, err
	}
	out := toSpec(*r)
	other, err := s.otherAdmin(ctx, admin)
	if err != nil || !other {
		return out, err
	}
	own, err := s.ownPage(ctx, admin, r.Path)
	if err != nil {
		return OperatorReport{}, err
	}
	if own {
		hideReporter(&out)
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
func (s *Service) Disabled(p string) (t Takedown, down bool) {
	m := s.down.Load()
	if len(m.byPath) == 0 {
		return Takedown{}, false
	}
	p = path.Clean("/" + p)
	// What is deeper than every path that is down is skipped at once: a
	// request's path may have hundreds of thousands of parts.
	if len(p) > m.longest {
		p = p[:strings.LastIndexByte(p[:m.longest+1], '/')]
	}
	for ; len(p) > 1; p = p[:strings.LastIndexByte(p, '/')] {
		if t, ok := m.byPath[p]; ok {
			return t, true
		}
	}
	return Takedown{}, false
}

// IsDown reports whether a path of this server is taken down.
func (s *Service) IsDown(p string) bool {
	_, down := s.Disabled(p)
	return down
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

// reload reads what is down and publishes it, one caller at a time from
// before the read on: the last to read has seen every decision stored so far.
func (s *Service) reload(ctx context.Context) error {
	s.loading <- struct{}{}
	defer func() { <-s.loading }()
	downs, err := s.d.Store.DisablingReports(ctx)
	if err != nil {
		return err
	}
	m := takedowns{byPath: make(map[string]Takedown, len(downs))}
	for _, t := range downs {
		// Of several reports about one path, one that can still be countered counts.
		if old, ok := m.byPath[t.Path]; !ok || !old.TakesCounter() {
			m.byPath[t.Path] = t
			m.longest = max(m.longest, len(t.Path))
		}
	}
	s.down.Store(&m)
	return nil
}

func toSpec(r Report) OperatorReport {
	out := OperatorReport{ID: r.ID, Reason: r.Reason, Path: r.Path, Name: r.Name, Email: r.Email, Details: r.Details,
		Signature: r.Signature, Status: r.Status, Note: r.Note, More: r.More, CreatedAt: kernel.Millis(r.CreatedAt)}
	if !r.DecidedAt.IsZero() {
		out.DecidedAt = kernel.Millis(r.DecidedAt)
	}
	if r.Shown.Version > 0 {
		out.Shown = &ShownPage{Title: r.Shown.Title, Summary: r.Shown.Summary, Version: r.Shown.Version,
			At: kernel.Millis(r.Shown.At), SeenVersion: r.SeenVersion}
	}
	if c := r.Counter; c != nil {
		out.Counter = &OperatorCounter{Name: c.Name, Email: c.Email, Address: c.Address, Details: c.Details,
			Signature: c.Signature, At: kernel.Millis(c.At), RestoreAfter: kernel.Millis(c.RestoreAfter)}
	}
	return out
}
