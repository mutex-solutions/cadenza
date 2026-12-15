package account

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// NewReport is something reported to the admins: by a person (Block and
// report, R61) or a visitor (Report this page). Snapshot is the reported
// copy's text as it was, the one piece of content the handling admin sees.
type NewReport struct {
	Kind      string         // spec.ReportCopy or spec.ReportAccount
	AccountID kernel.OwnerID // whose copy, or who was reported
	TargetRef string
	Title     string
	Reason    string
	Reporter  string // the reporter's name, or "" for a visitor
	Snapshot  string
}

// FileReport records a report for the admins (the hook for blocking and
// Report this page). It returns the report's id.
func (s *Service) FileReport(ctx context.Context, in NewReport) (string, error) {
	if in.Kind != spec.ReportCopy && in.Kind != spec.ReportAccount {
		return "", kernel.Invalid("a report is about a copy or an account, not %q", in.Kind)
	}
	if len(in.Snapshot) > MaxSnapshot {
		in.Snapshot = clip(in.Snapshot, MaxSnapshot)
	}
	reporter := clip(in.Reporter, maxName)
	if reporter == "" {
		reporter = "a visitor"
	}
	r := &Report{ID: kernel.NewID("rp"), Kind: in.Kind, AccountID: in.AccountID, TargetRef: clip(in.TargetRef, 128),
		Title: clip(in.Title, 200), Reason: clip(in.Reason, maxReason), Reporter: reporter, Snapshot: in.Snapshot,
		Status: spec.ReportOpen, CreatedAt: s.d.Clock.Now()}
	return r.ID, s.d.Store.CreateAccountReport(ctx, r)
}

// Reports lists reports, open first, without their snapshots.
func (s *Service) Reports(ctx context.Context) (spec.AccountReportList, error) {
	list, err := s.d.Store.ListAccountReports(ctx)
	if err != nil {
		return spec.AccountReportList{}, err
	}
	names, err := s.labels(ctx)
	if err != nil {
		return spec.AccountReportList{}, err
	}
	out := spec.AccountReportList{Reports: make([]spec.ReportSummary, 0, len(list))}
	for i := range list {
		out.Reports = append(out.Reports, summary(&list[i], names))
	}
	return out, nil
}

func summary(r *Report, names map[kernel.OwnerID]string) spec.ReportSummary {
	return spec.ReportSummary{ID: r.ID, Kind: r.Kind, Title: r.Title, Reason: r.Reason, Reporter: r.Reporter,
		AccountID: string(r.AccountID), AccountName: names[r.AccountID], Status: r.Status, HandledBy: names[r.HandledBy],
		CreatedAt: kernel.Millis(r.CreatedAt)}
}

// OpenReport shows one report with its snapshot to the admin handling it.
// The first admin to open a report handles it; to the others the snapshot
// stays closed (R66).
func (s *Service) OpenReport(ctx context.Context, admin kernel.OwnerID, id string) (spec.ReportView, error) {
	var rep *Report
	err := s.d.Store.InTx(ctx, func(r Repo) error {
		if err := r.ClaimAccountReport(ctx, id, admin); err != nil {
			return err
		}
		var err error
		if rep, err = r.GetAccountReport(ctx, id); err != nil {
			return err
		}
		if rep.HandledBy != admin {
			return kernel.Forbidden("another admin is handling this report").WithFix("only the admin handling a report sees its snapshot")
		}
		return s.log(ctx, r, admin, "report-open", id, rep.Title)
	})
	if err != nil {
		return spec.ReportView{}, err
	}
	names, err := s.labels(ctx)
	if err != nil {
		return spec.ReportView{}, err
	}
	return spec.ReportView{ReportSummary: summary(rep, names), Snapshot: rep.Snapshot}, nil
}

// ResolveReport closes a report the admin handles: dismiss it, remove the
// copy (through the share host's Remover) or suspend the account behind it.
func (s *Service) ResolveReport(ctx context.Context, admin kernel.OwnerID, id string, in spec.ReportResolveInput) error {
	rep, err := s.d.Store.GetAccountReport(ctx, id)
	if err != nil {
		return err
	}
	if rep.HandledBy != admin {
		return kernel.Forbidden("open the report first; only the admin handling it can close it")
	}
	if rep.Status != spec.ReportOpen {
		return kernel.Conflict("this report is closed")
	}
	if err := s.act(ctx, admin, rep, in.Action); err != nil {
		return err
	}
	return s.d.Store.InTx(ctx, func(r Repo) error {
		ok, err := r.CloseAccountReport(ctx, id, in.Action, clip(in.Note, maxReason), s.d.Clock.Now())
		if err == nil && !ok {
			err = kernel.Conflict("this report is closed")
		}
		if err != nil {
			return err
		}
		return s.log(ctx, r, admin, "report-"+in.Action, id, rep.Title)
	})
}

// act does what closing a report with action means.
func (s *Service) act(ctx context.Context, admin kernel.OwnerID, rep *Report, action string) error {
	switch action {
	case spec.ReportDismissed:
		return nil
	case spec.ReportRemoved:
		if s.d.Remover == nil {
			return kernel.Unavailable("this server can't remove copies yet").WithFix("dismiss the report or suspend the account")
		}
		return s.d.Remover.RemoveReported(ctx, *rep)
	case spec.ReportSuspended:
		return s.Suspend(ctx, admin, rep.AccountID, spec.AccountSuspendInput{Suspended: true, Reason: "report " + rep.ID})
	}
	return kernel.Invalid("the action is dismissed, removed or suspended, not %q", action)
}
