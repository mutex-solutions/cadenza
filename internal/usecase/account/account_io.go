package account

// Server modes.
const (
	// ModeLocal: one person's space, no accounts beyond the owner, reachable
	// only from this computer and your network.
	ModeLocal = "local"
	// ModePublic: sign-in, more than one account, public links and sharing.
	ModePublic = "public"
)

// Account roles.
const (
	RoleOwner  = "owner"  // the first account; there is one
	RoleAdmin  = "admin"  // manages accounts, invites, sign-in, quotas and reports
	RoleMember = "member" // its own workspace, nothing more
)

// ServerMode is how the server runs.
type ServerMode struct {
	Mode string `json:"mode"` // local or public
	// Locked is true when CADENZA_MODE sets the mode; the setting can't change it.
	Locked bool `json:"locked"`
	// PublicURL is the address phones, agents and invitees use.
	PublicURL string `json:"public_url"`
	// Email is true when the server can send email (SMTP is set up).
	Email bool `json:"email"`
	// OpenSignup is true when anyone who proves an email address gets an
	// account in Public mode (CADENZA_SIGNUP=open), also while it is Local.
	OpenSignup bool `json:"open_signup,omitempty"`
}

// Usage is what an account stores, against its limits. A limit of 0 means
// no limit.
type Usage struct {
	Artifacts int64 `json:"artifacts"`
	Bytes     int64 `json:"bytes"`
	// Definitions is the part of Bytes that is templates and blocks.
	Definitions int64 `json:"-"`
	// KeptBytes are the files that are stored and used by nothing: not in Bytes,
	// and held to a limit of their own, as large as MaxBytes.
	KeptBytes    int64 `json:"-"`
	Machines     int64 `json:"machines"`
	MaxArtifacts int64 `json:"max_artifacts"`
	MaxBytes     int64 `json:"max_bytes"`
}

// View is one account as admins see it: names and numbers, never content.
type View struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	Name      string `json:"name"`
	Handle    string `json:"handle,omitempty"` // the live one
	Role      string `json:"role"`
	Suspended bool   `json:"suspended"`
	// Status is StatusActive or StatusDisabled.
	Status    string `json:"status"`
	CreatedAt int64  `json:"created_at"`
	// LastActiveAt is the last use of any of its sign-ins, machines or
	// agent sessions, in Unix milliseconds; 0 when never.
	LastActiveAt int64 `json:"last_active_at"`
	Usage        Usage `json:"usage"`
}

// Account statuses (View.Status).
const (
	StatusActive   = "active"
	StatusDisabled = "disabled"
)

// List is every account on the server.
type List struct {
	Accounts []View `json:"accounts"`
}

// SuspendInput suspends an account or lifts the suspension.
type SuspendInput struct {
	Suspended bool   `json:"suspended"`
	Reason    string `json:"reason,omitempty"`
}

// QuotaInput sets one account's limits. Both 0 go back to the server's
// defaults; a single 0 is no limit for that one.
type QuotaInput struct {
	MaxArtifacts int64 `json:"max_artifacts"`
	MaxBytes     int64 `json:"max_bytes"`
}

// InviteInput invites someone by email.
type InviteInput struct {
	Email string `json:"email"`
	Role  string `json:"role"` // member (default) or admin
	// Resends is the pending invite to the same address and role that ends when
	// the new one is made. When none can be made, it stays as it is.
	Resends string `json:"resends,omitempty"`
}

// InviteView is a pending invitation.
type InviteView struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	Role      string `json:"role"`
	InvitedBy string `json:"invited_by"` // the inviter's name or email
	CreatedAt int64  `json:"created_at"`
	ExpiresAt int64  `json:"expires_at"`
	// Ended is an invite that doesn't work while whoever sent it is suspended
	// or no admin.
	Ended bool `json:"ended,omitempty"`
}

// InviteOutput is a new invite. Link is shown once, in case delivery fails.
type InviteOutput struct {
	InviteView
	Link    string `json:"link"`
	Emailed bool   `json:"emailed"`
}

// InviteLinkInput reserves one place per person against the daily invite limit.
type InviteLinkInput struct {
	People int `json:"people,omitempty"`
	Days   int `json:"days,omitempty"` // 1, 7 or 30
}

// InviteLinkOutput is the only response that contains the secret.
type InviteLinkOutput struct {
	ID   string `json:"id"`
	Link string `json:"link"`
}

// InviteLink is the history of one link, including after it ends.
type InviteLink struct {
	ID        string   `json:"id"`
	InvitedBy string   `json:"invited_by"`
	People    int64    `json:"people"`
	Used      int64    `json:"used"`
	ExpiresAt int64    `json:"expires_at"`
	Ended     bool     `json:"ended"`
	Joined    []string `json:"joined"`
}

// InviteList includes pending email invites and member links.
type InviteList struct {
	Links   []InviteLink `json:"links"`
	Invites []InviteView `json:"invites"`
}

// StoppedInvites says whether the account's own address stopped all invites.
type StoppedInvites struct {
	// Email is the account's confirmed address while it takes no invites, else "".
	Email string `json:"email,omitempty"`
}

// InviteInfo is what the sign-up page shows for an invite link.
type InviteInfo struct {
	Email     string `json:"email"`
	Role      string `json:"role"`
	InvitedBy string `json:"invited_by"`
	ExpiresAt int64  `json:"expires_at"`
}

// Report kinds: what was reported.
const (
	ReportCopy    = "copy"    // a public or sent copy
	ReportAccount = "account" // a person (Block and report)
)

// Report statuses and actions.
const (
	ReportOpen      = "open"
	ReportDismissed = "dismissed"
	ReportRemoved   = "removed"   // the reported copy was taken down
	ReportSuspended = "suspended" // the account behind it was suspended
)

// What became of a reported copy since its report.
const (
	CopySame    = "same"
	CopyChanged = "changed" // its sender updated it
	CopyGone    = "gone"    // taken back or removed
)

// ReportSummary is a report in the admins' list: never the snapshot.
type ReportSummary struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Title       string `json:"title"`
	Reason      string `json:"reason"`
	Reporter    string `json:"reporter"` // a name, or "a visitor"
	AccountID   string `json:"account_id"`
	AccountName string `json:"account_name"`
	Status      string `json:"status"`
	HandledBy   string `json:"handled_by,omitempty"` // the admin handling it
	CreatedAt   int64  `json:"created_at"`
	// Own is a report about the admin who asks, for another admin to handle:
	// who sent it and their words are left out.
	Own bool `json:"own,omitempty"`
}

// ReportList is the reports, open first.
type ReportList struct {
	Reports []ReportSummary `json:"reports"`
}

// ReportView is one report with its snapshot. Only the admin handling the
// report sees it.
type ReportView struct {
	ReportSummary
	Snapshot string `json:"snapshot"` // text of the reported copy as it was
	// Artifact says that the report is about an artifact shared with people:
	// removed then closes it to everybody but its owner.
	Artifact bool `json:"artifact,omitempty"`
	// CopyState is what became of the copy since (CopySame, CopyChanged or
	// CopyGone), while the report is open.
	CopyState string `json:"copy_state,omitempty"`
	// CopyNow is the text of a changed copy as it is now, made as Snapshot was.
	CopyNow string `json:"copy_now,omitempty"`
	// ShownAt is since when the copy held that text (ms); 0 when not kept.
	ShownAt int64 `json:"shown_at,omitempty"`
	// SeenVersion is the older version the reporter had open, or 0.
	SeenVersion int `json:"seen_version,omitempty"`
}

// ReportResolveInput closes a report: dismiss, remove or suspend.
type ReportResolveInput struct {
	Action string `json:"action"`
	Note   string `json:"note,omitempty"`
}

// AdminAction is one entry of the admins' log.
type AdminAction struct {
	At     int64  `json:"at"`
	Actor  string `json:"actor"`
	Action string `json:"action"`
	// Target is who or what it was about, in words: of a deleted account or
	// a report, what it was with the end of its id. The id of an invite link;
	// empty when the action or Detail says it all.
	Target string `json:"target"`
	Detail string `json:"detail,omitempty"`
}

// AdminLogQuery asks for one page of the admins' log.
type AdminLogQuery struct {
	// Cursor is the previous page's next; empty for the newest entries.
	Cursor string `json:"cursor,omitempty"`
	// Limit is the page size, 1 to 200; 200 when unset.
	Limit int `json:"limit,omitempty"`
}

// AdminLog is one page of what admins did, newest first.
type AdminLog struct {
	Items []AdminAction `json:"items"`
	// Next is the cursor of the following page; empty on the last one.
	Next string `json:"next,omitempty"`
}

// ImportOutput says what an import added.
type ImportOutput struct {
	Artifacts int `json:"artifacts"`
	Files     int `json:"files"`
	// Missing is how many files the export lacks or has damaged.
	Missing int `json:"missing_files,omitempty"`
	// LeftOut are the templates and blocks whose definition can't be used here,
	// and the attachments an artifact has more than one can have.
	LeftOut []LeftOut `json:"left_out,omitempty"`
}

// LeftOut is a template or block an import didn't add, or not every version of,
// or attachments of an artifact.
type LeftOut struct {
	Kind string `json:"kind"` // "template", "block" or "attachments"
	Name string `json:"name"`
}

// Export states (ExportStatus.State).
const (
	ExportUnknown = "unknown" // not started yet, or no longer remembered
	ExportRunning = "running"
	ExportBusy    = "busy" // not started: another export of the account runs
	ExportDone    = "done"
	ExportFailed  = "failed" // it stopped: the file is not complete
)

// ExportStatus is how one download of an account's export went.
type ExportStatus struct {
	State string `json:"state"`
	Files int    `json:"files"`
	// Missing is how many files the server didn't have, or had damaged.
	Missing int `json:"missing_files"`
}
