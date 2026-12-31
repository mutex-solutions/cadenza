package spec

// Auth is who may call an endpoint.
type Auth string

// Who may call an endpoint.
const (
	AuthNone    Auth = "none"     // anyone (pairing start, health)
	AuthMachine Auth = "machine"  // a paired machine's key, scoped to that machine
	AuthSession Auth = "session"  // an agent session key
	AuthOwner   Auth = "owner"    // the logged-in owner (web or Android app)
	AuthAny     Auth = "any"      // a session key or the owner
	AuthHostKey Auth = "host-key" // another server publishing copies with a host key
)

// Guard is how an endpoint decides what the caller may reach, beyond who may
// call it (Auth). Every endpoint declares one, and a test fails if an
// endpoint an agent can call has none or no test of it.
type Guard string

// The guards. An agent reaches artifact content only through GuardArtifact,
// GuardListed and GuardFile, which all go through the permission check.
const (
	// GuardPublic: no credentials; only the calls listed in PublicEndpoints.
	GuardPublic Guard = "public"
	// GuardOwnerOnly: a signed-in person (owner, admin or member) acting on
	// their own account only; an agent's key is refused. Anything that reads
	// or changes the whole server is GuardAdmin instead.
	GuardOwnerOnly Guard = "owner-only"
	// GuardMachineKey: a machine key for its own machine, not a session.
	GuardMachineKey Guard = "machine-key"
	// GuardArtifact: the artifact the call names (directly, or through a
	// question, reply or post in it) must pass the permission check. Hidden or
	// missing is "not found".
	GuardArtifact Guard = "artifact"
	// GuardListed: a list filtered by the permission check: hidden artifacts
	// are left out, the rest are marked read or ask.
	GuardListed Guard = "listed"
	// GuardFile: the file must belong to an artifact the caller can read.
	GuardFile Guard = "file"
	// GuardShared: a signed-in person, for an artifact of their own or one its
	// owner shares with them; the use case says which and with what role
	// (library.Resolve). Member files and the two shared agent writes admit sessions
	// through that person. Anything else is "not found", as a missing one is.
	GuardShared Guard = "shared"
	// GuardOwnSession: the calling session's own replies and account totals, never other sessions.
	GuardOwnSession Guard = "own-session"
	// GuardCatalog: the template catalog, which holds no artifact content.
	GuardCatalog Guard = "catalog"
	// GuardUpload: stores file bytes by hash, or says how to prepare them, and
	// returns no content; knowing a hash already means knowing the content.
	GuardUpload Guard = "upload"
	// GuardAdmin: a person whose account is an admin or the owner. It reaches
	// the server's settings (mode, sign-in, devices waiting in Local mode),
	// accounts, invites, quotas and reports, never anyone's content beyond a
	// report's snapshot.
	GuardAdmin Guard = "admin"
	// GuardSources: the share hosts' names and addresses, which hold no
	// artifact content.
	GuardSources Guard = "sources"
	// GuardHostKey: a host key, which reaches only the copies it made.
	GuardHostKey Guard = "host-key"
)

// PublicEndpoints are the only calls that need no credentials.
var PublicEndpoints = []string{"pair-start", "pair-poll", "version", "setup", "setup-email", "login",
	"signin-methods", "passkey-login-start", "passkey-login-finish", "email-link", "email-link-finish", "email-code",
	"recovery-signin", "sso-start", "app-token", "invite-link-check", "invite-link-join", "invite-check", "invite-stop", "report", "report-counter", "link-resolve",
	"trusted-device-request", "trusted-device-poll", "trusted-device-cancel", "connection-request", "connection-poll"}

// Endpoint is one HTTP call.
type Endpoint struct {
	Name   string // stable id, e.g. "post"; also the MCP tool name for agent calls
	Method string
	Path   string // Go 1.22 ServeMux pattern without the method, e.g. "/api/v1/questions/{id}/wait"
	Auth   Auth
	Guard  Guard
	// Role is the least role on the artifact a GuardShared call needs,
	// RoleView or RoleEdit; "" for every other guard. The server refuses who
	// has less, with the answer of an artifact that isn't there.
	Role    string
	Summary string // one line, shown in help, MCP and cadenza.md
	Input   any    // zero value of the request body type, or nil
	// OptionalInput marks a call that once took no body: older apps send none.
	OptionalInput bool
	Query         any // zero value of the query string's type (parameters named by json tags), or nil
	Output        any // zero value of the response body type, or nil
	// Agent marks calls agents make through the CLI and MCP.
	Agent bool
}

// HeaderRequestID names a request in the server's logs. The server keeps a
// well-formed one it is sent (from a proxy) and makes one otherwise, and
// returns it on every response and in error bodies.
const HeaderRequestID = "X-Request-Id"

// Error is the body of every non-2xx response.
type Error struct {
	Error ErrorBody `json:"error"`
}

// ErrorBody is the kind, message and fix of an error.
type ErrorBody struct {
	Kind    string `json:"kind"`
	Message string `json:"message"`
	Fix     string `json:"fix,omitempty"`
	// RequestID names the request in the server's logs (X-Request-Id).
	RequestID string `json:"request_id,omitempty"`
	// ArtifactID names the existing artifact a conflict is about, when one
	// does (an upload retry with a different audience, a newer version).
	ArtifactID string `json:"artifact_id,omitempty"`
	// Reason names the cause where the kind alone doesn't tell it apart:
	// "nobody" when nobody has the handle a copy was sent to,
	// "nobody_too_often" when no more can go to handles for now, after too many
	// that nobody has (an email still goes), "not_uploaded"
	// when a file has to be uploaded (again) first, "deleted" when a wait ends
	// because the owner deleted the artifact, "handle_not_free"
	// when a handle can't be had, "handle_too_soon" when yours changed less
	// than 30 days ago, "handle_changed" when the one the app showed isn't
	// yours any more, "off" when a link was switched off or ended, "old_host"
	// when the server that holds a page is too old to set it, "other_address"
	// when an invite went to another email address, "used" when somebody already
	// accepted a link for one person, "too_many" when there are as many as
	// allowed, "stale" when a note has another version than the one a save was
	// made from, or what notifications show was chosen since, "writing" while its owner writes in it, "wait" when
	// nothing was done yet and the same call works after RetryAfter,
	// "database_away" when the server's database is away for now and
	// "database_away_unsure" when it went away while it stored something, which
	// may be there, and
	// "needs_update" when the app can't show who wrote what.
	Reason string `json:"reason,omitempty"`
	// Free are handles that are free, when the one asked for is not
	// (reason "handle_not_free"), or the one you have now (reason
	// "handle_changed").
	Free []string `json:"free,omitempty"`
	// Notifications are the notification settings as they are, when
	// notification-settings-change refused a choice (reason "stale").
	Notifications *NotificationSettings `json:"notifications,omitempty"`
	// RetryAfter is how many seconds to wait before trying again, for a
	// rate_limited error (the Retry-After header says the same).
	RetryAfter int `json:"retry_after,omitempty"`
}

// ServerAddress is one address a client can reach the server at. Kind is
// lan, mdns (the computer's .local name), vpn, public or this_computer.
type ServerAddress struct {
	Kind string `json:"kind"`
	URL  string `json:"url"`
}

// LinkPlaces are the addresses, as scheme://host[:port], that a server's
// links point to, as the asking client gets them.
type LinkPlaces struct {
	// Files is where files are read from and uploaded to: this server, or its
	// object storage.
	Files []string `json:"files"`
	// Pages is where the pages of copies and the web app are.
	Pages []string `json:"pages"`
}

// Version is returned by GET /api/v1/version.
type Version struct {
	Server        string `json:"server"`
	API           int    `json:"api"`
	MinCLIVersion string `json:"min_cli_version"`
	// MinAppVersion is the oldest phone app the server serves; older apps
	// ask to be updated.
	MinAppVersion string `json:"min_app_version"`
	// SetupNeeded is true until the server has an owner, except while
	// OwnerUnclaimed: the owner address then signs in instead.
	SetupNeeded bool `json:"setup_needed"`
	// SetupByEmail is true while setup is needed and only the owner address
	// the operator configured may do it: setup-email sends that address a
	// link, and setup takes the link's EmailToken instead of a setup token.
	SetupByEmail bool `json:"setup_by_email,omitempty"`
	// SetupTokenNeeded is true while setup from the asking client needs the
	// server's setup token: every client but a browser on a Local server's
	// own computer. A server in a container sees no such browser, since requests
	// through its published port come from the container network.
	SetupTokenNeeded bool `json:"setup_token_needed,omitempty"`
	// OwnerUnclaimed is true while the server has no owner and its owner
	// address (CADENZA_OWNER_EMAIL, Public mode) becomes the owner the first
	// time it signs in with an emailed code or link; SetupNeeded is false and
	// sign-in works as usual. Until then email-link needs AcceptTerms when
	// Legal has terms.
	OwnerUnclaimed bool `json:"owner_unclaimed,omitempty"`
	// Signup is invite or open (SignupInvite, SignupOpen). With open, any
	// address that asks for an emailed sign-in code gets one, and using it
	// makes the account when there is none: the sign-in screen says "Sign in
	// or create an account", and email-link needs AcceptTerms when Legal has
	// terms. Local mode is always invite.
	Signup string `json:"signup"`
	// WebSources is true when this server's own web app may add other
	// servers as sources (CADENZA_WEB_SOURCES); other apps can always add
	// this one.
	WebSources bool `json:"web_sources"`
	// HostedOff is true when the operator turned Cadenza Hosted off
	// (CADENZA_HOSTED=off): the apps then never offer or mention it.
	HostedOff bool `json:"hosted_off,omitempty"`
	// TurnstileSiteKey is set when the web app's public forms (email-link,
	// setup-email, report) need a Cloudflare Turnstile token: the widget's
	// public site key. Requests from the phone app (app_key) need none.
	TurnstileSiteKey string `json:"turnstile_site_key,omitempty"`
	// Mode is local or public (ModeLocal, ModePublic). In Local mode a new
	// phone or browser asks to connect with a device request.
	Mode string `json:"mode"`
	// Addresses are where phones and browsers on your networks reach this
	// server: its LAN, VPN (Tailscale) and configured addresses. Local mode
	// only; a Public server shares just its public URL.
	Addresses []ServerAddress `json:"addresses,omitempty"`
	// Discovery says whether phones on the same Wi-Fi find this server on
	// their own. Local mode only, like Addresses.
	Discovery *Discovery `json:"discovery,omitempty"`
	// Legal links to the server's terms, privacy policy, support and status
	// page, when it has them.
	Legal Legal `json:"legal"`
	// SigninMethods are the ways the sign-in page offers, from passkey,
	// email, password and sso: only sso when SSO is the only way.
	SigninMethods []string `json:"signin_methods"`
	// ShareHosts are the hosts this server's links and shared pages use: a
	// pasted link on one of them is this server's.
	ShareHosts []string `json:"share_hosts"`
	// LinksAt says where the links this server gives point. A client opens a
	// link from it nowhere else; without the field (an older server) it can't
	// tell.
	LinksAt *LinkPlaces `json:"links_at,omitempty"`
	// Push says which notifications the server can send.
	Push PushCapability `json:"push"`
	// Features are what this server does that an older one would refuse or
	// ignore (ServerFeatures): an app offers each only where it is named.
	Features []string `json:"features,omitempty"`
	// ServerID is the server's own id, told only to somebody signed in
	// (Me.ServerID).
	ServerID string `json:"server_id,omitempty"`
}

// The names in Version.Features.
const (
	// FeatureDeleteWithCopies: artifact-delete-copies.
	FeatureDeleteWithCopies = "delete-with-copies"
	// FeatureUndoDeny: publish-request-undo.
	FeatureUndoDeny = "undo-deny"
	// FeatureAllowVersion: publish-request-decide takes the version the
	// owner saw, and a request names its version and number.
	FeatureAllowVersion = "allow-version"
	// FeatureEditing: agents the owner allows edit an artifact (grant-edit,
	// the allow-edit decision, who made each version).
	FeatureEditing = "editing"
	// FeaturePutBack: artifact-put-back.
	FeaturePutBack = "put-back"
	// FeaturePictures: pictures and pictures-set.
	FeaturePictures = "pictures"
	// FeatureRemoveReceived: shared-remove.
	FeatureRemoveReceived = "remove-received"
	// FeatureAgentPublishing: agent-publishing, agent-publishing-seen and
	// agent-links; reading then includes publishing where that is on.
	FeatureAgentPublishing = "agent-publishing"
	// FeatureOneSetting: signin-settings-change and
	// notification-settings-change.
	FeatureOneSetting = "one-setting"
	// FeatureOneSSOSetting: sso_change in signin-settings-change.
	FeatureOneSSOSetting = "one-sso-setting"
	// FeatureArtifactLang: posts keep the language used by screen readers.
	FeatureArtifactLang = "artifact-lang"
	// FeaturePages: a post can have pages ($pages, the @pages template).
	FeaturePages = "pages"
	// FeatureAgentArchive: agents archive their own work, and other agents'
	// where the owner allows it (agents_archive_others in retention).
	FeatureAgentArchive = "agent-archive"
	// FeatureNotes: canvases save themselves (live in draft-save, keep in
	// draft-publish); the server keeps their versions.
	FeatureNotes     = "notes"
	FeatureTemplates = "templates"
	// FeatureTemplateTitles: catalog-check and catalog-save take a title.
	FeatureTemplateTitles = "template-titles"
	FeatureDrawings       = "drawings"
	// FeaturePictureSizes: a file in a template's data may say its width and
	// height; an older server refuses such a file.
	FeaturePictureSizes = "picture-sizes"
	// FeaturePictureAlt: a picture in a template's data may say what it shows
	// ("alt"); an older server refuses such data.
	FeaturePictureAlt = "picture-alt"
	// FeatureSearchText: search looks inside artifacts, and a library page
	// says while older ones are still read (still_reading).
	FeatureSearchText = "search-text"
	// FeatureSeveralLinks: several public pages of an artifact on one host,
	// each with a name, an end and a switch (copy-set, copy-renew).
	FeatureSeveralLinks = "several-links"
	// FeatureGive: publish-tell, and public pages in shared.
	FeatureGive = "give"
	// FeatureMemberAgents: invited people can let their agents open an artifact.
	FeatureMemberAgents = "member-agents"
	// FeatureInviteLinkCheck: a member invite can be checked before asking for a name.
	FeatureInviteLinkCheck = "invite-link-check"
	// FeatureInviteResend: invite-create ends the invite it resends (resends) in
	// the same step. An older server ignores that and refuses: revoke it first.
	FeatureInviteResend = "invite-resend"
	// FeatureAgentNotes: shared-comment and shared-note-save also work on a note
	// of the agent's own person that it may edit.
	FeatureAgentNotes = "agent-notes"
	// FeatureShare: Share opens the same artifact for other people (share-give,
	// share links, shared with what=original).
	FeatureShare = "share"
	// FeatureQueuedFiles: answers, comments and a review sent together
	// (send-answers) may have files; an older server drops them silently.
	FeatureQueuedFiles = "queued-files"
	// FeatureReplyFiles: files.
	FeatureReplyFiles = "reply-files"
	// FeatureSendOnce: copy-send knows a send by its send_id, so asking again
	// after a lost answer makes no second copy. An older server ignores the
	// id, and sends again to somebody whose copy was removed meanwhile.
	FeatureSendOnce = "send-once"
)

// ServerFeatures is what this server names in Version.Features.
func ServerFeatures() []string {
	return []string{FeatureDeleteWithCopies, FeatureUndoDeny, FeatureAllowVersion, FeatureQuestions, FeatureEditing, FeaturePutBack, FeaturePictures, FeatureAgentPublishing,
		FeaturePages, FeatureArtifactLang, FeatureAgentArchive, FeatureOneSetting, FeatureOneSSOSetting, FeatureRemoveReceived, FeaturePictureSizes, FeatureNotes, FeatureSearchText, FeatureDrawings,
		FeatureQueuedFiles, FeatureReplyFiles, FeatureSendOnce, FeaturePictureAlt, FeatureInviteLinkCheck, FeatureInviteResend,
		FeatureSeveralLinks, FeatureGive, FeatureMemberAgents, FeatureAgentNotes, FeatureShare, FeatureTemplates, FeatureTemplateTitles}
}

// Discovery is whether the server announces itself on the local network.
type Discovery struct {
	On bool `json:"on"`
	// Reason explains why discovery is off, for display beside the addresses.
	Reason string `json:"reason,omitempty"`
}

// PushCapability is which notifications a server can send.
type PushCapability struct {
	Web  bool `json:"web"`  // to browsers (Web Push); always on
	Apps bool `json:"apps"` // to the phone apps, through the push relay, Expo or Firebase
}

// APIVersion is bumped only for breaking changes; paths carry it as /v1.
const APIVersion = 1
