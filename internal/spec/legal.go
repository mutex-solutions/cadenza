package spec

// Why someone reports content (the report form's choices).
const (
	ReasonCopyright  = "copyright"  // a takedown notice: the content infringes the reporter's copyright
	ReasonMalware    = "malware"    // the content spreads malicious software
	ReasonPhishing   = "phishing"   // the content tricks people into giving away secrets
	ReasonIllegal    = "illegal"    // the content is illegal for another reason
	ReasonHarassment = "harassment" // the content harasses or threatens someone
	ReasonOther      = "other"
)

// Where a report stands.
const (
	ReportReceived  = "received"  // waiting for the operator's decision
	ReportDisabled  = "disabled"  // the content is taken down (the address answers 451)
	ReportRejected  = "rejected"  // the operator found nothing to take down
	ReportCountered = "countered" // taken down, and the poster sent a counter-notice
	ReportRestored  = "restored"  // the content is back
	ReportUpheld    = "upheld"    // stays down for good (the reporter went to court, or the content is plainly unlawful)
)

// The operator's decisions on a report.
const (
	ActionDisable = "disable" // received → disabled
	ActionReject  = "reject"  // received → rejected
	ActionRestore = "restore" // disabled → restored at once; countered → restored after the waiting period
	ActionUphold  = "uphold"  // disabled or countered → upheld
)

// ReportInput is the public report form: a takedown notice or an abuse
// report about one address on this server.
type ReportInput struct {
	URL     string `json:"url"`    // the address of the content, on this server
	Reason  string `json:"reason"` // one of the Reason constants
	Name    string `json:"name"`
	Email   string `json:"email"`
	Details string `json:"details"` // what is wrong; for copyright, the work it copies
	// For copyright only: the reporter's statements, and their full name as signature.
	GoodFaith bool   `json:"good_faith,omitempty"` // believes in good faith the use is not authorised
	Accurate  bool   `json:"accurate,omitempty"`   // the notice is accurate, under penalty of perjury, and they may act for the owner
	Signature string `json:"signature,omitempty"`
	// Version is the version the reporter had open, when they came from the page.
	Version int `json:"version,omitempty"`
	// Turnstile is the human check's token, when Version.TurnstileSiteKey is set.
	Turnstile string `json:"turnstile,omitempty"`
}

// ReportOutput is what the reporter gets back.
type ReportOutput struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

// CounterInput is a counter-notice from the person whose content was taken
// down, against one report.
type CounterInput struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Address string `json:"address"` // postal address, as a takedown counter-notice needs
	Details string `json:"details"` // why the takedown was a mistake
	// GoodFaithMistake: believes, under penalty of perjury, the content was
	// removed by mistake or misidentification.
	GoodFaithMistake bool `json:"good_faith_mistake"`
	// ConsentJurisdiction: accepts the jurisdiction named in the takedown
	// policy and service of process from the reporter.
	ConsentJurisdiction bool   `json:"consent_jurisdiction"`
	Signature           string `json:"signature"`
}

// CounterOutput says when the content may come back at the earliest.
type CounterOutput struct {
	ID           string `json:"id"`
	Status       string `json:"status"`
	RestoreAfter int64  `json:"restore_after"` // ms; unless the reporter goes to court
}

// DecideReportInput is the operator's decision on a report.
type DecideReportInput struct {
	Action string `json:"action"`         // one of the Action constants
	Note   string `json:"note,omitempty"` // why, for the record
}

// Report is one report as the operator sees it.
type Report struct {
	ID        string `json:"id"`
	Reason    string `json:"reason"`
	Path      string `json:"path"` // the address on this server, e.g. /p/abc
	Name      string `json:"name"`
	Email     string `json:"email"`
	Details   string `json:"details"`
	Signature string `json:"signature,omitempty"`
	Status    string `json:"status"`
	Note      string `json:"note,omitempty"`
	CreatedAt int64  `json:"created_at"`
	DecidedAt int64  `json:"decided_at,omitempty"`
	// Counter is the counter-notice, once one arrives.
	Counter *Counter `json:"counter,omitempty"`
	// Shown is what the address showed when the report arrived; absent on
	// reports from before v0.3.6.
	Shown *ShownPage `json:"shown,omitempty"`
	// Own is a report about a page of the admin who asks, for another admin to decide:
	// who sent it and their words are left out.
	Own bool `json:"own,omitempty"`
}

// ShownPage is what a reported address showed when the report arrived, so an
// admin can compare it with the page as it is now.
type ShownPage struct {
	Title       string `json:"title,omitempty"` // absent, like Summary, for a copy sent to a person
	Summary     string `json:"summary,omitempty"`
	Version     int    `json:"version"`
	At          int64  `json:"at"`                     // ms; since when it showed that version
	SeenVersion int    `json:"seen_version,omitempty"` // the older version the reporter had open
	Cut         bool   `json:"cut,omitempty"`          // Summary is only the beginning: report-view has all of it
}

// Counter is a counter-notice as the operator sees it.
type Counter struct {
	Name         string `json:"name"`
	Email        string `json:"email"`
	Address      string `json:"address"`
	Details      string `json:"details"`
	Signature    string `json:"signature"`
	At           int64  `json:"at"`
	RestoreAfter int64  `json:"restore_after"`
}

// ReportList is every report, newest first.
type ReportList struct {
	Reports []Report `json:"reports"`
}

// Legal is where a server's terms, privacy policy, support and status page
// live, for the apps to link to. Empty fields are not set on this server.
type Legal struct {
	TermsURL string `json:"terms_url,omitempty"`
	// TermsVersion is the version people must accept to get an account
	// (SetupInput.AcceptTerms); empty when the server has no terms.
	TermsVersion string `json:"terms_version,omitempty"`
	PrivacyURL   string `json:"privacy_url,omitempty"`
	SupportURL   string `json:"support_url,omitempty"`
	StatusURL    string `json:"status_url,omitempty"`
}
