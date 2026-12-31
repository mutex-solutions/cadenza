package spec

// Server modes.
const (
	// ModeLocal: one person's space, no accounts beyond the owner, reachable
	// only from this computer and your network.
	ModeLocal = "local"
	// ModePublic: sign-in, more than one account, public links and sharing.
	ModePublic = "public"
)

// Sign-up modes (Version.Signup, CADENZA_SIGNUP).
const (
	SignupInvite = "invite" // only invited people get accounts
	SignupOpen   = "open"   // any address an emailed code proves gets one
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

// ServerModeInput changes the mode.
type ServerModeInput struct {
	Mode string `json:"mode"`
}

// Usage is what an account stores, against its limits. A limit of 0 means
// no limit.
type Usage struct {
	Limits       *UsageLimits `json:"limits,omitempty"`
	Artifacts    int64        `json:"artifacts"`
	Bytes        int64        `json:"bytes"`
	Machines     int64        `json:"machines"`
	MaxArtifacts int64        `json:"max_artifacts"`
	MaxBytes     int64        `json:"max_bytes"`
}

// UsageLimits are the other limits of this account. Zero means no limit.
type UsageLimits struct {
	CommentsPerMinute  int `json:"comments_per_minute,omitempty"`
	InvitesPerDay      int `json:"invites_per_day"`
	ShareInvitesPerDay int `json:"share_invites_per_day"`
	CopiesPerHour      int `json:"copies_per_hour"`
	RepeatPerHour      int `json:"repeat_per_hour"`
	VersionsPerMinute  int `json:"versions_per_minute"`
	Streams            int `json:"streams"`
}

// SessionUsage tells an agent the account's limits, zero for none. What is
// stored is left out: it counts what is only the owner's, too.
type SessionUsage struct {
	MaxArtifacts int64 `json:"max_artifacts"`
	MaxBytes     int64 `json:"max_bytes"`
}

// Account is one account as admins see it: names and numbers, never content.
type Account struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
	// Handle is its live handle, empty when it has none.
	Handle    string `json:"handle,omitempty"`
	Role      string `json:"role"`
	Suspended bool   `json:"suspended"`
	// Status is active or disabled (AccountActive, AccountDisabled); a
	// disabled account is Suspended.
	Status    string `json:"status"`
	CreatedAt int64  `json:"created_at"`
	// LastActiveAt is when it last used a browser, phone, machine or agent
	// session (Unix milliseconds); 0 when never.
	LastActiveAt int64 `json:"last_active_at"`
	Usage        Usage `json:"usage"`
}

// Account statuses (Account.Status).
const (
	AccountActive   = "active"
	AccountDisabled = "disabled"
)

// ServerStatus is the server's health and settings as its admins see them
// (admin-status): never a secret.
type ServerStatus struct {
	FairUse    *bool  `json:"fair_use,omitempty"`
	Version    string `json:"version"`
	Mode       string `json:"mode"`   // ModeLocal or ModePublic
	Signup     string `json:"signup"` // SignupInvite or SignupOpen
	WebSources bool   `json:"web_sources"`
	Email      Check  `json:"email"`
	Storage    Check  `json:"storage"`
	Push       Check  `json:"push"`
	Turnstile  Check  `json:"turnstile"`
	// Quotas are the default limits of accounts without their own; 0 is no limit.
	Quotas AccountQuotaInput `json:"quotas"`
}

// Check is one part of the server: whether it is set up and working.
type Check struct {
	Configured bool   `json:"configured"`
	OK         bool   `json:"ok"`
	Detail     string `json:"detail,omitempty"`
	// At is when what OK tells happened: for email, the last sending. Without
	// it nothing was sent since the server started, and OK says only that
	// email is set up.
	At int64 `json:"at,omitempty"`
}

// AccountList is every account on the server.
type AccountList struct {
	Accounts []Account `json:"accounts"`
}

// AccountRoleInput makes an account an admin or a member.
type AccountRoleInput struct {
	Role string `json:"role"`
}

// AccountDeleteInput confirms deleting an account: Confirm is the account's
// email address, typed again, or its id when it has no address. Deleting
// your own account needs a sign-in from the last 10 minutes.
type AccountDeleteInput struct {
	Confirm string `json:"confirm"`
}

// AccountSuspendInput suspends an account or lifts the suspension.
type AccountSuspendInput struct {
	Suspended bool   `json:"suspended"`
	Reason    string `json:"reason,omitempty"`
}

// AccountQuotaInput sets one account's limits. Both 0 go back to the server's
// defaults; a single 0 is no limit for that one.
type AccountQuotaInput struct {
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

// Invite is a pending invitation.
type Invite struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	Role      string `json:"role"`
	InvitedBy string `json:"invited_by"` // the inviter's name or email
	CreatedAt int64  `json:"created_at"`
	ExpiresAt int64  `json:"expires_at"`
	Ended     bool   `json:"ended,omitempty"` // whoever sent it is suspended or no admin: it doesn't work until they are one again
}

// InviteOutput is a new invite. Link is shown once, in case delivery fails.
type InviteOutput struct {
	Invite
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
	Invites []Invite     `json:"invites"`
}

// InviteJoinInput deliberately accepts neither a role nor an address.
type InviteJoinInput struct {
	NoPasskey   bool   `json:"no_passkey,omitempty"` // this browser cannot create a passkey
	Turnstile   string `json:"turnstile,omitempty"`
	AcceptTerms string `json:"accept_terms,omitempty"`
	Token       string `json:"token"`
	Name        string `json:"name"`
}

// InviteJoinOutput includes one-use codes even when the member can add a passkey.
type InviteJoinOutput struct {
	SigninOutput
	RecoveryCodes []string `json:"recovery_codes,omitempty"`
}

// InviteLinkCheckOutput says that this browser is signed in to the account it
// made with the link.
type InviteLinkCheckOutput struct {
	Joined bool `json:"joined,omitempty"`
}

// InviteTokenInput names an invite by the token in its link.
type InviteTokenInput struct {
	Token string `json:"token"`
}

// StoppedInvites says whether your own address stopped all invites.
type StoppedInvites struct {
	// Email is your confirmed address while it takes no invites; left out
	// when it takes them.
	Email string `json:"email,omitempty"`
}

// AllowInvitesInput names the address StoppedInvites said, which has to be
// your account's confirmed one still.
type AllowInvitesInput struct {
	Email string `json:"email"`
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

// AccountReportList is the reports, open first.
type AccountReportList struct {
	Reports []ReportSummary `json:"reports"`
}

// ReportView is one report with the snapshot of what was reported. Only the
// admin handling the report sees it.
type ReportView struct {
	ReportSummary
	Snapshot string `json:"snapshot"` // text of the reported copy as it was
	// Artifact says that the report is about an artifact shared with people:
	// removed then closes it to everybody but its owner.
	Artifact bool `json:"artifact,omitempty"`
	// CopyState is what became of the copy since, while the report is open:
	// same, changed (its sender updated it) or gone (taken back or removed).
	CopyState string `json:"copy_state,omitempty"`
	// CopyNow is the text of a changed copy as it is now, made as Snapshot was.
	CopyNow string `json:"copy_now,omitempty"`
	// ShownAt is since when the copy held that text (ms); absent on reports
	// from before v0.3.6.
	ShownAt int64 `json:"shown_at,omitempty"`
	// SeenVersion is the older version the reporter had open.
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

// AdminLogQuery is the query string of GET /api/v1/admin/log.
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

// ImportQuery is the query string of POST /api/v1/account/import.
type ImportQuery struct {
	// Account is the id (owner_id from /api/v1/me) of the account the import is
	// meant for. When it names another account than the caller's, the import
	// is refused and nothing changes: the session changed after the file was
	// chosen, for example by signing in as someone else in another tab.
	Account string `json:"account,omitempty"`
}

// ImportOutput says what an import added.
type ImportOutput struct {
	Artifacts int `json:"artifacts"`
	Files     int `json:"files"`
	// Missing is how many files the export lacks or has damaged; what used
	// them was added without them.
	Missing int `json:"missing_files,omitempty"`
	// LeftOut are the templates and blocks the import left out, or a version
	// of them, because this server couldn't use their definition, and the
	// attachments an artifact has more than one can have; at most 100 of each.
	LeftOut []LeftOut `json:"left_out,omitempty"`
}

// LeftOut names a template or block an import left out, or says which
// attachments of an artifact it did.
type LeftOut struct {
	Kind string `json:"kind"` // "template", "block" or "attachments"
	Name string `json:"name"`
}

// ExportQuery is the query string of GET /api/v1/account/export and of its
// status.
type ExportQuery struct {
	// ID is any text the client makes up for one download, at most 64
	// characters. With it, account-export-status says how the download went.
	ID string `json:"id,omitempty"`
}

// ExportStatus is how the account's last export went.
type ExportStatus struct {
	// State is unknown (not started, or forgotten), running, busy (refused,
	// since another export of the account is running), done (the server sent
	// all of it) or failed (the download stopped halfway).
	State string `json:"state"`
	// Files is how many files the server put in whole.
	Files int `json:"files"`
	// Missing is how many files the server didn't have, or had damaged. An
	// import leaves them out.
	Missing int `json:"missing_files"`
}

// States of the daily update check (UpdateCheck.State).
const (
	UpdateCheckOn     = "on"
	UpdateCheckAsk    = "ask"     // off until an admin says yes or no
	UpdateCheckOff    = "off"     // switched off in the web app
	UpdateCheckEnvOff = "env_off" // CADENZA_UPDATE_CHECK or DO_NOT_TRACK
	UpdateCheckLog    = "log"     // the request goes to the log only
	UpdateCheckNoKey  = "no_key"  // not a release of the project: it never asks
)

// UpdateCheck is the daily question for the newest version. Only on, off and
// ask can be switched.
type UpdateCheck struct {
	State string `json:"state"`
	// Request is an example of what this server sends, a line per part.
	Request []string `json:"request,omitempty"`
	// FirstAt is the earliest time of the first request, in Unix milliseconds:
	// after a day of running since the check came on. It moves on while the
	// server is not running; 0 once that request left, and while the check is
	// not on.
	FirstAt int64 `json:"first_at,omitempty"`
	// LastAt is the last try in Unix milliseconds, stored before the request
	// leaves; 0 when it never asked.
	LastAt int64 `json:"last_at,omitempty"`
	// LastResult is ok, unreachable, bad_answer or http_<status>; empty
	// while no answer is stored.
	LastResult string `json:"last_result,omitempty"`
	// NewVersion is set when a newer version than this server's is out, and
	// NewVersionURL is its release page.
	NewVersion    string `json:"new_version,omitempty"`
	NewVersionURL string `json:"new_version_url,omitempty"`
}

// UpdateCheckInput switches the daily update check.
type UpdateCheckInput struct {
	On bool `json:"on"`
}
