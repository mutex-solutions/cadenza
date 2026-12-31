package legal

import (
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/textform"
)

// Limits on what a report may carry.
const (
	maxShort   = 200    // a name, email or signature
	maxURL     = 2048   // the reported address
	maxDetails = 10000  // the description
	maxAddress = 1000   // a postal address
	maxShown   = 400000 // bytes kept of the reported page's text: the longest canvas whole
	// ListedText is how many characters of that text the list of reports has.
	ListedText = 5000
)

// maxOpen is how many undecided reports about one page are kept with their
// text; further ones are only counted, on the newest of them. A legal notice
// (IsNotice) is never only counted: up to maxNotices undecided ones about one
// page are kept, and its sender hears when one is not.
const (
	maxOpen    = 20
	maxNotices = 200
)

// maxMissing is how many undecided reports about addresses that showed nothing
// are kept in all: anybody can make up such an address. It is more than one
// page can have, so a page's own limits answer the same for any address.
const maxMissing = 500

// IsNotice reports whether a report for this reason claims that the content
// breaks the law. The store's queries name the same reasons.
func IsNotice(reason string) bool { return reason == ReasonCopyright || reason == ReasonIllegal }

// WaitBusinessDays is how long a counter-noticed takedown stays down before
// it may be restored: the reporter has this long to go to court (the DMCA
// allows 10 to 14 business days; we restore after the first 10).
const WaitBusinessDays = 10

// Report is one takedown notice or abuse report and its state.
type Report struct {
	// PageOwner is nil for older reports and empty for an unknown address.
	PageOwner *kernel.OwnerID
	ID        string
	Reason    string
	Path      string // the reported address on this server, cleaned (see TargetPath)
	Name      string
	Email     string
	Details   string
	Signature string
	Status    string
	Note      string    // the operator's reason for the last decision
	More      int       // further reports counted on this one while it is undecided (maxOpen)
	CreatedAt time.Time // when it arrived
	DecidedAt time.Time // zero until the operator decides
	// Counter is nil until a counter-notice arrives. One the operator set
	// aside stays on the disabled report until another replaces it.
	Counter *Counter
	// Shown is what the address showed when the report arrived. Its Version
	// is 0 on reports from before this was kept.
	Shown Shown
	// SeenVersion is the older version the reporter had open, or 0 when it
	// was the one in Shown or they didn't say.
	SeenVersion int
}

// Shown is what a reported address showed: the one piece of the page kept
// with the report. Title and Summary are empty for a copy sent to a person,
// which only its recipient may show to the admins.
type Shown struct {
	// Owner comes from the same page as the version, before any removal.
	Owner          kernel.OwnerID
	Title, Summary string
	Version        int
	// At is since when it showed that version. With no version it only says that
	// the address shows something: one that keeps none, or one that showed
	// nothing yet when the report arrived.
	At time.Time
	// Path is the page's lasting address when the reported one can change; a
	// report is about that one, so a takedown holds. Empty otherwise.
	Path string
}

// Page is the address of the page a report is about, also when it names a
// file under it: /p/abc.
func (r *Report) Page() string {
	parts := strings.SplitN(r.Path, "/", 4) // "", "p", "abc", the rest
	return strings.Join(parts[:min(len(parts), 3)], "/")
}

// pageKind is what the log calls the page: its address can open it, so a log
// line has the report's id, which leads an admin to it, and only this.
func (r *Report) pageKind() string {
	switch {
	case strings.HasPrefix(r.Path, "/p/"):
		return "public page"
	case strings.HasPrefix(r.Path, "/s/"):
		return "private link"
	case strings.HasPrefix(r.Path, "/l/"):
		return "share link"
	}
	return "other"
}

// keepShown records what the reported address shows now, and the version the
// reporter says they had open when that was an older one.
func (r *Report) keepShown(now Shown, seen int) {
	if len(now.Summary) > maxShown {
		now.Summary = strings.ToValidUTF8(kernel.ClipBytes(now.Summary, maxShown), "")
	}
	if now.Path != "" {
		r.Path, now.Path = now.Path, ""
	}
	r.Shown, r.SeenVersion = now, OlderVersion(seen, now.Version)
}

// OlderVersion is seen, the version a reporter says they had open, when it
// is older than the one kept with the report, and 0 otherwise: nothing checks
// what they say, so a number that can't be right is dropped.
func OlderVersion(seen, kept int) int {
	if seen < 1 || seen >= kept {
		return 0
	}
	return seen
}

// Counter is a counter-notice from the person whose content was taken down.
type Counter struct {
	Name, Email, Address, Details, Signature string
	At                                       time.Time
	// RestoreAfter is the earliest the content may come back.
	RestoreAfter time.Time
	// PassedOn is whether the email with its link went out to the reporter.
	PassedOn bool
	// SenderShown is whether its form said that the reporter sees who sent it;
	// kept with the link.
	SenderShown bool
}

// NewReport validates a report from the public form. hosts are the host
// names this server answers on: a report about anywhere else is refused.
func NewReport(in ReportInput, hosts []string, now time.Time) (*Report, error) {
	if !validReason(in.Reason) {
		return nil, kernel.Invalid("unknown reason %q", in.Reason).
			WithFix("use one of copyright, malware, phishing, illegal, harassment or other")
	}
	in.Name = textform.Compose(kernel.ShortName(in.Name))
	if err := checkFields(reportFields(in)); err != nil {
		return nil, err
	}
	in.Name, in.Signature = plainLine(in.Name), plainLine(in.Signature)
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
	if in.Reason == ReasonCopyright {
		if !in.GoodFaith || !in.Accurate || in.Signature == "" {
			return nil, kernel.Invalid("a copyright notice needs both statements and your signature").
				WithFix("confirm the good-faith and accuracy statements and type your full name as signature")
		}
	}
	return &Report{ID: kernel.NewID("rp"), Reason: in.Reason, Path: path, Name: in.Name, Email: in.Email,
		Details: in.Details, Signature: in.Signature, Status: ReportReceived, CreatedAt: now}, nil
}

// Disables reports whether the content is down while the report is in its
// current state.
func (r *Report) Disables() bool {
	switch r.Status {
	case ReportDisabled, ReportCountered, ReportUpheld:
		return true
	}
	return false
}

// Takedown is content that is down and the report that took it down.
type Takedown struct {
	ReportID, Path, Status string
}

// TakesCounter reports whether the takedown still accepts a counter-notice.
func (t Takedown) TakesCounter() bool { return takesCounter(t.Status) }

// takesCounter: only a takedown in force can be countered, and only once,
// unless the operator opens it again.
func takesCounter(status string) bool { return status == ReportDisabled }

// AddCounter records a counter-notice.
func (r *Report) AddCounter(in CounterInput, now time.Time) error {
	if !takesCounter(r.Status) {
		return kernel.Conflict("report %s is %s; a counter-notice answers content that was taken down", r.ID, r.Status)
	}
	in.Name = textform.Compose(kernel.ShortName(in.Name))
	if err := checkFields(counterFields(in)); err != nil {
		return err
	}
	in.Name, in.Address, in.Signature = plainLine(in.Name), plainLine(in.Address), plainLine(in.Signature)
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
		At: now, RestoreAfter: AddBusinessDays(now, WaitBusinessDays), SenderShown: in.SenderShown}
	r.Status = ReportCountered
	return nil
}

// Decide applies the operator's action. Restoring countered content before
// the waiting period ends is refused: the reporter may still go to court.
func (r *Report) Decide(action, note string, now time.Time) error {
	if err := kernel.CheckChars("note", note, maxDetails); err != nil {
		return err
	}
	next, err := r.next(action, now)
	if err != nil {
		return err
	}
	r.Status, r.Note, r.DecidedAt = next, note, now
	return nil
}

// Decided reports whether action is the decision the report already has.
func (r *Report) Decided(action string) bool {
	return action == ActionDisable && r.Status == ReportDisabled ||
		action == ActionReject && r.Status == ReportRejected ||
		action == ActionRestore && r.Status == ReportRestored ||
		action == ActionUphold && r.Status == ReportUpheld ||
		action == ActionReopen && r.Status == ReportDisabled && r.Counter != nil
}

// next is the state action moves the report to, or why it can't.
func (r *Report) next(action string, now time.Time) (string, error) {
	switch {
	case action == ActionDisable && r.Status == ReportReceived:
		return ReportDisabled, nil
	case action == ActionReject && r.Status == ReportReceived:
		return ReportRejected, nil
	case action == ActionRestore && (r.Status == ReportDisabled || r.Status == ReportCountered):
		return r.restore(now)
	case action == ActionUphold && (r.Status == ReportDisabled || r.Status == ReportCountered):
		return ReportUpheld, nil
	case action == ActionReopen && r.Status == ReportCountered:
		return ReportDisabled, nil
	}
	if !validAction(action) {
		return "", kernel.Invalid("unknown action %q", action).WithFix("use disable, reject, restore, uphold or reopen")
	}
	return "", kernel.Conflict("report %s can't be %s: %s", r.ID, pastTense(action), standing(r.Status)).
		WithFix("reload the reports to see where it stands")
}

// restore brings content back, after a counter-notice only once its waiting
// period ended, also when the operator set the counter-notice aside since.
func (r *Report) restore(now time.Time) (string, error) {
	if r.Counter != nil && now.Before(r.Counter.RestoreAfter) {
		return "", kernel.Conflict("the waiting period after the counter-notice runs until %s",
			DateText(r.Counter.RestoreAfter)).
			WithFix("restore it after that date, or uphold the takedown if the reporter went to court")
	}
	return ReportRestored, nil
}

// DateText is a day as every email writes it: 5 January 2027 UTC.
func DateText(t time.Time) string { return t.UTC().Format("2 January 2006 UTC") }

// CourtText tells the reporter how long a counter-noticed takedown stays down.
func CourtText(restoreAfter time.Time) string {
	return "Unless you tell us you went to court over it, the content can come back on or after " + DateText(restoreAfter) + "."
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
	case ReasonCopyright, ReasonMalware, ReasonPhishing, ReasonIllegal, ReasonHarassment, ReasonOther:
		return true
	}
	return false
}

func validAction(a string) bool {
	switch a {
	case ActionDisable, ActionReject, ActionRestore, ActionUphold, ActionReopen:
		return true
	}
	return false
}

// standing says where a report stands, for an admin whose list is old.
func standing(status string) string {
	switch status {
	case ReportReceived:
		return "nobody has decided it yet"
	case ReportDisabled:
		return "the content is taken down already"
	case ReportCountered:
		return "the content is taken down, and a counter-notice arrived"
	case ReportRejected:
		return "it was rejected already"
	case ReportRestored:
		return "the content was restored already"
	}
	return "the content is down for good"
}

func pastTense(action string) string {
	switch action {
	case ActionDisable:
		return "used to take the content down"
	case ActionReject:
		return "rejected"
	case ActionRestore:
		return "restored"
	case ActionReopen:
		return "opened for another counter-notice"
	}
	return "upheld"
}
