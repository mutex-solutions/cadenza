package account

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/textform"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// NewReport is something reported to the admins: by a person (Block and
// report) or a visitor (Report this page). Snapshot is the reported copy's
// text, the one piece of content the handling admin sees.
type NewReport struct {
	Kind      string         // spec.ReportCopy or spec.ReportAccount
	AccountID kernel.OwnerID // whose copy, or who was reported
	TargetRef string
	Title     string
	Reason    string
	// NoWords says that Reason is only what the server puts before a person's
	// words, and they gave none.
	NoWords  bool
	Reporter string // the reporter's name, or "" for a visitor
	Snapshot string
	By       kernel.OwnerID // the reporter's account, or "" for a visitor
	// ShownAt is since when the copy held what Snapshot shows.
	ShownAt time.Time
	// SeenVersion is the older version the reporter had open, or 0.
	SeenVersion int
}

// OnReport sets what tells the admins about a report once it is stored.
func (s *Service) OnReport(f func(ctx context.Context, id string, by kernel.OwnerID)) { s.onReport = f }

// Limits on a report's reason, in characters.
const (
	// maxReportReason leaves room for what the sharing context puts before a
	// person's reason.
	maxReportReason = MaxPersonReason + 100
	// maxReasons is how long an open report's reason grows as the same person
	// reports the same copy again with other reasons.
	maxReasons = 3 * maxReportReason
)

// MaxPersonReason is how long the reason a person gives with a report may be.
const MaxPersonReason = 1000

// FileReport records a report for the admins (the hook for blocking and
// Report this page). It returns the report's id. The same person reporting the
// same copy again while their report is open gets that one and tells nobody,
// unless the copy holds something else by now; a reason the open report
// doesn't have yet is added to it, or refused when it has no room for more.
func (s *Service) FileReport(ctx context.Context, in NewReport) (string, error) {
	if in.Kind != ReportCopy && in.Kind != ReportAccount {
		return "", kernel.Invalid("a report is about a copy or an account, not %q", in.Kind)
	}
	reporter := kernel.ClipChars(textform.Compose(kernel.ShortName(strings.TrimSpace(in.Reporter))), maxName)
	if reporter == "" {
		reporter = "a visitor"
	}
	r := &Report{ID: kernel.NewID("rp"), Kind: in.Kind, AccountID: in.AccountID, TargetRef: clip(in.TargetRef, 128),
		Title: kernel.ClipTitle(textform.Compose(kernel.ShortName(strings.TrimSpace(in.Title))), 200), Reason: storedReason(in.Reason), Reporter: reporter, Snapshot: cutSnapshot(in.Snapshot),
		Status: ReportOpen, CreatedAt: s.d.Clock.Now(), ShownAt: in.ShownAt, SeenVersion: in.SeenVersion, ReporterID: in.By}
	first := r.ID
	err := s.d.Store.InTx(ctx, func(repo Repo) error {
		if in.By != "" {
			if err := repo.LockOwner(ctx, in.By); err != nil {
				return err
			}
			id, err := repo.OpenAccountReportOn(ctx, in.By, r.Kind, r.TargetRef, r.Snapshot)
			if err != nil && !kernel.Is(err, kernel.KindNotFound) {
				return err
			}
			if err == nil {
				open, err := addToReport(ctx, repo, id, r, in.NoWords)
				if err != nil {
					return err
				}
				if open {
					first = id
					return nil
				}
			}
		}
		return repo.CreateAccountReport(ctx, r)
	})
	if err != nil {
		return "", err
	}
	if first != r.ID {
		return first, nil
	}
	if s.onReport != nil {
		s.onReport(ctx, r.ID, in.By)
	}
	return r.ID, nil
}

// cutSnapshot keeps a copy's text within MaxSnapshot.
func cutSnapshot(text string) string {
	if len(text) > MaxSnapshot {
		return clip(text, MaxSnapshot)
	}
	return text
}

// CheckRoom refuses in as FileReport would when their open report about the
// same copy has no room for its reason, and stores nothing.
func (s *Service) CheckRoom(ctx context.Context, in NewReport) error {
	id, err := s.d.Store.OpenAccountReportOn(ctx, in.By, in.Kind, clip(in.TargetRef, 128), cutSnapshot(in.Snapshot))
	if kernel.Is(err, kernel.KindNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	rep, err := s.d.Store.GetAccountReport(ctx, id)
	if err != nil {
		return err
	}
	_, err = withReason(rep.Reason, storedReason(in.Reason), in.NoWords)
	return err
}

// storedReason is a report's reason as it is kept.
func storedReason(reason string) string {
	return kernel.ClipChars(strings.TrimSpace(reason), maxReportReason)
}

// withReason is an open report's reasons with one more, unless they have it
// already. One without the reporter's own words is left out when there is no
// room; any other is then refused.
func withReason(reasons, reason string, noWords bool) (string, error) {
	// Reasons can hold empty lines themselves, so whole ones are compared.
	if reason == "" || strings.Contains("\n\n"+reasons+"\n\n", "\n\n"+reason+"\n\n") {
		return reasons, nil
	}
	if utf8.RuneCountInString(reasons)+utf8.RuneCountInString(reason)+2 <= maxReasons {
		return reasons + "\n\n" + reason, nil
	}
	if noWords {
		return reasons, nil
	}
	return "", kernel.Conflict("your open report about this has no room for another reason").
		WithFix("send a shorter one, or wait until an admin has answered the report")
}

// addToReport adds what reporting the same copy again says to the open report
// id: a reason it doesn't have, and the older version the reporter had open
// when it names none. It answers false when an admin closed the report
// meanwhile.
func addToReport(ctx context.Context, repo Repo, id string, again *Report, noWords bool) (bool, error) {
	rep, err := repo.GetAccountReport(ctx, id)
	if err != nil || rep.Status != ReportOpen {
		return false, err
	}
	reasons, err := withReason(rep.Reason, again.Reason, noWords)
	if err != nil {
		return false, err
	}
	seen := again.SeenVersion
	if rep.SeenVersion != 0 {
		seen = rep.SeenVersion
	}
	if reasons == rep.Reason && seen == rep.SeenVersion {
		return true, nil
	}
	return repo.AddToAccountReport(ctx, id, reasons, seen)
}

// CountOpenReports is how many reports wait for an admin (for metrics and
// alerts).
func (s *Service) CountOpenReports(ctx context.Context) (int64, error) {
	return s.d.Store.CountOpenAccountReports(ctx)
}

// Reports lists reports for one admin, open first, without their snapshots.
// Of a report about that admin, while another admin can handle it, it leaves
// out who sent it and their words, which can say it too.
func (s *Service) Reports(ctx context.Context, admin kernel.OwnerID) (ReportList, error) {
	list, err := s.d.Store.ListAccountReports(ctx)
	if err != nil {
		return ReportList{}, err
	}
	all, err := s.d.Store.ListAccounts(ctx)
	if err != nil {
		return ReportList{}, err
	}
	names, other := accountLabels(all), hasOtherAdmin(all, admin)
	out := ReportList{Reports: make([]ReportSummary, 0, len(list))}
	for i := range list {
		r := summary(&list[i], names)
		if other && list[i].AccountID == admin {
			r.Own, r.Reporter, r.Reason = true, "", ""
		}
		out.Reports = append(out.Reports, r)
	}
	return out, nil
}

func summary(r *Report, names map[kernel.OwnerID]string) ReportSummary {
	return ReportSummary{ID: r.ID, Kind: r.Kind, Title: r.Title, Reason: r.Reason, Reporter: r.Reporter,
		AccountID: string(r.AccountID), AccountName: names[r.AccountID], Status: r.Status, HandledBy: names[r.HandledBy],
		CreatedAt: kernel.Millis(r.CreatedAt)}
}

// mayHandle refuses who is no admin any more, and an admin the report about
// their own account while another admin can handle it.
func mayHandle(ctx context.Context, r Repo, admin kernel.OwnerID, rep *Report) error {
	if _, err := actingAdmin(ctx, r, admin); err != nil {
		return err
	}
	if rep.AccountID != admin {
		return nil
	}
	other, err := otherAdmin(ctx, r, admin)
	if err == nil && other {
		err = kernel.Forbidden("this report is about your own account").WithFix("another admin of this server handles it")
	}
	return err
}

// OtherAdmin reports whether the server has an admin besides this one who
// can act.
func (s *Service) OtherAdmin(ctx context.Context, admin kernel.OwnerID) (bool, error) {
	return otherAdmin(ctx, s.d.Store, admin)
}

func otherAdmin(ctx context.Context, r Repo, admin kernel.OwnerID) (bool, error) {
	all, err := r.ListAccounts(ctx)
	if err != nil {
		return false, err
	}
	return hasOtherAdmin(all, admin), nil
}

func hasOtherAdmin(all []Account, admin kernel.OwnerID) bool {
	for _, a := range all {
		if a.ID != admin && a.Admin() && !a.Suspended() {
			return true
		}
	}
	return false
}

// openedAgainAfter is how long after an admin opened a report the log says
// again that they did.
const openedAgainAfter = time.Hour

// logOpened writes that admin opened rep. Opening it again, or loading the
// page again, is no news.
func (s *Service) logOpened(ctx context.Context, r Repo, admin kernel.OwnerID, rep *Report) error {
	const opened = "report-open"
	logged, err := r.ActedSince(ctx, admin, opened, rep.ID, s.d.Clock.Now().Add(-openedAgainAfter))
	if err != nil || logged {
		return err
	}
	return s.log(ctx, r, admin, opened, rep.ID, rep.Title)
}

// OpenReport shows one report with its snapshot and, while it is open, what
// became of the copy since. The first admin to open a report handles it; to
// the others both stay closed. A report about an admin is for the other
// admins, if there are any.
func (s *Service) OpenReport(ctx context.Context, admin kernel.OwnerID, id string) (ReportView, error) {
	var rep *Report
	err := s.d.Store.InTx(ctx, func(r Repo) error {
		// Two tabs of the same admin check and write the log in turn.
		if err := r.LockOwner(ctx, admin); err != nil {
			return err
		}
		about, err := r.GetAccountReport(ctx, id)
		if err != nil {
			return err
		}
		if err := mayHandle(ctx, r, admin, about); err != nil {
			return err
		}
		if err := r.ClaimAccountReport(ctx, id, admin); err != nil {
			return err
		}
		if rep, err = r.GetAccountReport(ctx, id); err != nil {
			return err
		}
		if rep.HandledBy != admin {
			if rep.Status != ReportOpen {
				return kernel.Forbidden("another admin closed this report").WithFix("reload the list; only the admin who handled a report sees its snapshot")
			}
			return kernel.Forbidden("another admin is handling this report").WithFix("only the admin handling a report sees its snapshot")
		}
		return s.logOpened(ctx, r, admin, rep)
	})
	if err != nil {
		return ReportView{}, err
	}
	names, err := s.labels(ctx)
	if err != nil {
		return ReportView{}, err
	}
	view := ReportView{ReportSummary: summary(rep, names), Snapshot: rep.Snapshot, SeenVersion: rep.SeenVersion}
	if !rep.ShownAt.IsZero() {
		view.ShownAt = kernel.Millis(rep.ShownAt)
	}
	view.Artifact = s.d.Remover != nil && s.d.Remover.OfArtifact(*rep)
	if rep.Status == ReportOpen && s.d.Remover != nil && rep.TargetRef != "" {
		view.CopyState, view.CopyNow, err = s.copySince(ctx, rep)
	}
	return view, err
}

// copySince is what became of a reported copy since its report, with its
// present text if it changed. An update can leave the text as it was and
// change only the files, so the time of the last one counts too.
func (s *Service) copySince(ctx context.Context, rep *Report) (state, now string, err error) {
	now, updated, err := s.d.Remover.ReportedNow(ctx, *rep)
	if kernel.Is(err, kernel.KindNotFound) {
		return CopyGone, "", nil
	}
	if err != nil {
		return "", "", err
	}
	if now = cutSnapshot(now); now == rep.Snapshot && !updated.After(rep.CreatedAt) {
		return CopySame, "", nil
	}
	return CopyChanged, now, nil
}

// ResolveReport closes a report the admin handles: dismiss it, remove the
// copy (through the share host's Remover) or suspend the account behind it.
// Closing it and what that does are stored together, so of two answers at the
// same moment only one does anything. The same answer again is no error, and
// ends the sign-ins of a suspended account if that failed before.
func (s *Service) ResolveReport(ctx context.Context, admin kernel.OwnerID, id string, in ReportResolveInput) error {
	var done *Report // the report, once it is closed with this answer
	first := false   // whether this call closed it
	batch := s.d.Bus.Batch()
	err := eventlog.InTx(ctx, batch, s.d.Store.InTx, func(r Repo) error {
		rep, err := r.GetAccountReport(ctx, id)
		if err != nil {
			return err
		}
		// Both accounts, as suspending one takes them: the admin stays one until
		// the answer is stored.
		if err := r.LockOwners(ctx, admin, rep.AccountID); err != nil {
			return err
		}
		if err := mayHandle(ctx, r, admin, rep); err != nil {
			return err
		}
		if rep.Status != ReportOpen {
			done = rep
			return answered(rep, in.Action)
		}
		if rep.HandledBy != admin {
			return errNotHandling()
		}
		if in.Action != ReportDismissed && in.Action != ReportRemoved && in.Action != ReportSuspended {
			return kernel.Invalid("the action is dismissed, removed or suspended, not %q", in.Action)
		}
		won, err := r.CloseAccountReport(ctx, id, admin, in.Action, kernel.ClipChars(strings.TrimSpace(in.Note), maxReason), s.d.Clock.Now())
		if err != nil {
			return err
		}
		if !won {
			if rep, err = r.GetAccountReport(ctx, id); err != nil {
				return err
			}
			if rep.Status == ReportOpen { // released, or another admin's, since it was read
				return errNotHandling()
			}
			done = rep
			return answered(rep, in.Action)
		}
		if err := s.act(ctx, r, admin, rep, in.Action, batch); err != nil {
			return err
		}
		done, first = rep, true
		return s.log(ctx, r, admin, "report-"+in.Action, id, rep.Title)
	})
	if err != nil {
		return err
	}
	return s.actStored(ctx, done, in.Action, first)
}

func errNotHandling() error {
	return kernel.Forbidden("open the report first; only the admin handling it can close it")
}

// actStored does the part of an answer that follows once it is stored. The
// same answer again (not first) only finishes a suspension whose sign-ins
// could not be ended.
func (s *Service) actStored(ctx context.Context, rep *Report, action string, first bool) error {
	switch {
	case action == ReportSuspended && first:
		return s.applySuspended(ctx, rep.AccountID, true)
	case action == ReportSuspended:
		return s.endLeftSignIns(ctx, rep.AccountID)
	case !first:
		return nil
	case action == ReportRemoved && s.onRemoved != nil:
		// The copy is gone whether or not its readers hear of it, so the answer stands.
		if err := s.onRemoved(context.WithoutCancel(ctx), rep.AccountID, rep.TargetRef); err != nil {
			s.d.Log.ErrorContext(ctx, "the readers of a removed copy were not told", "copy", rep.TargetRef, "error", err)
		}
	}
	return nil
}

// OnCopyRemoved sets what tells the people a copy was sent to, or an artifact
// was shared with, that a report removed it, so what they have open closes. ref
// is Report.TargetRef. Set it before the server serves.
func (s *Service) OnCopyRemoved(f func(ctx context.Context, owner kernel.OwnerID, ref string) error) {
	s.onRemoved = f
}

// answered is what an admin hears who answers a closed report: nothing when
// it was closed with the same answer, else where it stands.
func answered(rep *Report, action string) error {
	if rep.Status == action {
		return nil
	}
	stands := "it was dismissed already"
	switch rep.Status {
	case ReportRemoved:
		stands = "the copy was removed already"
	case ReportSuspended:
		stands = "the account was suspended already"
	}
	return kernel.Conflict("this report is closed: %s", stands).WithFix("reload the reports to see where it stands")
}

// act stores what an answer does, in the transaction that closes the report.
func (s *Service) act(ctx context.Context, r Repo, admin kernel.OwnerID, rep *Report, action string, batch *eventlog.Batch) error {
	switch action {
	case ReportRemoved:
		if s.d.Remover == nil {
			return kernel.Unavailable("this server can't remove copies yet").WithFix("dismiss the report or suspend the account")
		}
		return s.d.Remover.RemoveReported(ctx, r, *rep, batch)
	case ReportSuspended:
		return s.storeSuspended(ctx, r, admin, rep.AccountID, SuspendInput{Suspended: true, Reason: "report " + rep.ID})
	}
	return nil
}
