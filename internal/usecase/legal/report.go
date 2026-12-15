package legal

import (
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Limits on what a report may carry.
const (
	maxShort   = 200   // a name, email or signature
	maxURL     = 2048  // the reported address
	maxDetails = 10000 // the description
	maxAddress = 1000  // a postal address
)

// WaitBusinessDays is how long a counter-noticed takedown stays down before
// it may be restored: the reporter has this long to go to court (the DMCA
// allows 10 to 14 business days; we restore after the first 10).
const WaitBusinessDays = 10

// Report is one takedown notice or abuse report and its state.
type Report struct {
	ID        string
	Reason    string
	Path      string // the reported address on this server, cleaned (see TargetPath)
	Name      string
	Email     string
	Details   string
	Signature string
	Status    string
	Note      string    // the operator's reason for the last decision
	CreatedAt time.Time // when it arrived
	DecidedAt time.Time // zero until the operator decides
	Counter   *Counter  // nil until a counter-notice arrives
}

// Counter is a counter-notice from the person whose content was taken down.
type Counter struct {
	Name, Email, Address, Details, Signature string
	At                                       time.Time
	// RestoreAfter is the earliest the content may come back.
	RestoreAfter time.Time
}

// NewReport validates a report from the public form. hosts are the host
// names this server answers on: a report about anywhere else is refused.
func NewReport(in spec.ReportInput, hosts []string, now time.Time) (*Report, error) {
	if !validReason(in.Reason) {
		return nil, kernel.Invalid("unknown reason %q", in.Reason).
			WithFix("use one of copyright, malware, phishing, illegal, harassment or other")
	}
	if err := checkFields(reportFields(in)); err != nil {
		return nil, err
	}
	path, err := TargetPath(in.URL, hosts)
	if err != nil {
		return nil, err
	}
	if err := requireAll(reportFields(in)[1:4]); err != nil {
		return nil, err
	}
	if err := checkEmail(in.Email); err != nil {
		return nil, err
	}
	if in.Reason == spec.ReasonCopyright {
		if !in.GoodFaith || !in.Accurate || in.Signature == "" {
			return nil, kernel.Invalid("a copyright notice needs both statements and your signature").
				WithFix("confirm the good-faith and accuracy statements and type your full name as signature")
		}
	}
	return &Report{ID: kernel.NewID("rp"), Reason: in.Reason, Path: path, Name: in.Name, Email: in.Email,
		Details: in.Details, Signature: in.Signature, Status: spec.ReportReceived, CreatedAt: now}, nil
}

// Disables reports whether the content is down while the report is in its
// current state.
func (r *Report) Disables() bool {
	switch r.Status {
	case spec.ReportDisabled, spec.ReportCountered, spec.ReportUpheld:
		return true
	}
	return false
}

// AddCounter records a counter-notice. Only a takedown in force can be
// countered, and only once.
func (r *Report) AddCounter(in spec.CounterInput, now time.Time) error {
	if r.Status != spec.ReportDisabled {
		return kernel.Conflict("report %s is %s; a counter-notice answers content that was taken down", r.ID, r.Status)
	}
	if err := checkFields(counterFields(in)); err != nil {
		return err
	}
	if err := requireAll(counterFields(in)); err != nil {
		return err
	}
	if err := checkEmail(in.Email); err != nil {
		return err
	}
	if !in.GoodFaithMistake || !in.ConsentJurisdiction {
		return kernel.Invalid("a counter-notice needs both statements").
			WithFix("confirm the good-faith statement and your consent to jurisdiction")
	}
	r.Counter = &Counter{Name: in.Name, Email: in.Email, Address: in.Address, Details: in.Details, Signature: in.Signature,
		At: now, RestoreAfter: AddBusinessDays(now, WaitBusinessDays)}
	r.Status = spec.ReportCountered
	return nil
}

// Decide applies the operator's action. Restoring countered content before
// the waiting period ends is refused: the reporter may still go to court.
func (r *Report) Decide(action, note string, now time.Time) error {
	if err := kernel.CheckText("note", note, maxDetails); err != nil {
		return err
	}
	next, err := r.next(action, now)
	if err != nil {
		return err
	}
	r.Status, r.Note, r.DecidedAt = next, note, now
	return nil
}

// next is the state action moves the report to, or why it can't.
func (r *Report) next(action string, now time.Time) (string, error) {
	switch {
	case action == spec.ActionDisable && r.Status == spec.ReportReceived:
		return spec.ReportDisabled, nil
	case action == spec.ActionReject && r.Status == spec.ReportReceived:
		return spec.ReportRejected, nil
	case action == spec.ActionRestore && r.Status == spec.ReportDisabled:
		return spec.ReportRestored, nil
	case action == spec.ActionRestore && r.Status == spec.ReportCountered:
		if now.Before(r.Counter.RestoreAfter) {
			return "", kernel.Conflict("the waiting period after the counter-notice runs until %s",
				r.Counter.RestoreAfter.Format(time.DateOnly)).
				WithFix("restore it after that date, or uphold the takedown if the reporter went to court")
		}
		return spec.ReportRestored, nil
	case action == spec.ActionUphold && (r.Status == spec.ReportDisabled || r.Status == spec.ReportCountered):
		return spec.ReportUpheld, nil
	}
	if !validAction(action) {
		return "", kernel.Invalid("unknown action %q", action).WithFix("use disable, reject, restore or uphold")
	}
	return "", kernel.Conflict("report %s is %s; it can't be %s", r.ID, r.Status, pastTense(action))
}

// AddBusinessDays is t plus n days, counting only Monday to Friday.
func AddBusinessDays(t time.Time, n int) time.Time {
	for n > 0 {
		t = t.AddDate(0, 0, 1)
		if wd := t.Weekday(); wd != time.Saturday && wd != time.Sunday {
			n--
		}
	}
	return t
}

func validReason(r string) bool {
	switch r {
	case spec.ReasonCopyright, spec.ReasonMalware, spec.ReasonPhishing, spec.ReasonIllegal, spec.ReasonHarassment, spec.ReasonOther:
		return true
	}
	return false
}

func validAction(a string) bool {
	switch a {
	case spec.ActionDisable, spec.ActionReject, spec.ActionRestore, spec.ActionUphold:
		return true
	}
	return false
}

func pastTense(action string) string {
	switch action {
	case spec.ActionDisable:
		return "disabled"
	case spec.ActionReject:
		return "rejected"
	case spec.ActionRestore:
		return "restored"
	}
	return "upheld"
}
