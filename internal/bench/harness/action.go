package harness

import (
	"context"
	"sort"
	"time"
)

// Action is one thing a person or an agent does, measured on its own.
type Action struct {
	// Name is what reports and budgets call it.
	Name string
	// Endpoint is the spec endpoint it exercises (internal/spec).
	Endpoint string
	// Setup prepares n calls before they are measured (not timed). Optional.
	Setup func(ctx context.Context, w *World, n int) error
	// SetupFor caps how many calls one Setup prepares: more calls run Setup
	// again in between (not timed). Zero prepares them all at once.
	SetupFor int
	// Call returns the i-th measured call.
	Call func(w *World, i int) Call
	// Background returns the i-th call of this action in the background mix,
	// when it differs from Call (agents use their own sessions and threads,
	// while measured calls use fixtures of a fixed shape). Calls of actions
	// with a Rate must be safe to make concurrently.
	Background func(w *World, i int) Call
	// Measure replaces Call for actions timed across several requests, such
	// as an answer reaching a waiting agent.
	Measure func(ctx context.Context, w *World, i int) (time.Duration, error)
	// Rate is this action's share of the expected load in requests per
	// second; zero keeps it out of the background mix.
	Rate float64
	// MaxSamples caps the timed calls of an action that is slow by design
	// (password hashing); zero means the run's sample count.
	MaxSamples int
	// KnownIssue links an open issue for a defect this action shows: its
	// errors are reported but do not fail the run until the issue is fixed.
	KnownIssue string
	// Rotates is set for calls rate-limited per source address; they are
	// skipped where only one loopback address works.
	Rotates bool
}

// Actions is every server action the benchmark measures, by name.
func Actions() []Action {
	var all []Action
	all = append(all, readActions()...)
	all = append(all, agentActions()...)
	all = append(all, accessActions()...)
	all = append(all, libraryActions()...)
	all = append(all, artifactActions()...)
	all = append(all, permissionActions()...)
	all = append(all, liveActions()...)
	sort.Slice(all, func(i, j int) bool { return all[i].Name < all[j].Name })
	return all
}

// Unmeasured lists the spec endpoints the benchmark leaves out, and why.
var Unmeasured = map[string]string{
	"session-end":               "the same writes as session-revoke, which is measured; once when an MCP client closes",
	"synced-settings":           "settings sync: a few small calls per client per change, measured with the sync load model",
	"synced-settings-merge":     "settings sync: a few small calls per client per change, measured with the sync load model",
	"synced-settings-clear":     "settings sync: a few small calls per client per change, measured with the sync load model",
	"connection-start":          "connecting servers by code: once per connection, never on a hot path",
	"connection-status":         "connecting servers by code: once per connection, never on a hot path",
	"connection-request":        "connecting servers by code: once per connection, never on a hot path",
	"connection-poll":           "connecting servers by code: once per connection, never on a hot path",
	"connection-pending":        "connecting servers by code: once per connection, never on a hot path",
	"connection-approve":        "connecting servers by code: once per connection, never on a hot path",
	"connection-deny":           "connecting servers by code: once per connection, never on a hot path",
	"share-link-create":         "one press of Copy link: rare, one artifact's links and one insert",
	"share-link-set":            "once per change of a link by its owner",
	"share-link-renew":          "once per new address of a link",
	"share-link-address":        "one row by its key, once per press of Copy link",
	"share-link-delete":         "once per link",
	"share-link-look":           "one link by its unique token hash, once per person who opens it",
	"share-link-accept":         "once per person and link",
	"share-host-here":           "connecting servers by code: once per connection, never on a hot path",
	"agent-publishing":          "one read of the few connected sources, like share-hosts",
	"agent-publishing-seen":     "once per account after an update",
	"agent-links":               "like share-hosts, measured in BenchmarkSharingReads: only the links agents made",
	"device-badge":              "one small read per push, on the relay's path, not a person's",
	"hosts":                     "sharing (v0.2.2): measured once its load model exists",
	"share":                     "sharing (v0.2.2): measured once its load model exists",
	"share-wait":                "sharing (v0.2.2): measured once its load model exists",
	"share-hosts":               "measured separately in BenchmarkSharingReads on a multi-account server",
	"share-host-add":            "sharing (v0.2.2): measured once its load model exists",
	"share-host-set":            "sharing (v0.2.2): measured once its load model exists",
	"share-host-remove":         "sharing (v0.2.2): measured once its load model exists",
	"artifact-delete-copies":    "a delete that first removes the copies: once per artifact, on nobody's hot path",
	"artifact-restore":          "undo of a delete: once per undo, on nobody's hot path",
	"artifact-put-back":         "one version put back: rare, the same writes as a publish",
	"files":                     "an agent fetching the files of one reply again: rare, the same reads as wait",
	"archive":                   "an agent tidying up: once per artifact, on nobody's hot path",
	"archived-seen":             "one small write when Archived is opened, not on every page",
	"artifact-unsent":           "one small write when an answer is started and when it is sent",
	"artifact-copies":           "measured separately in BenchmarkSharingReads on a multi-account server",
	"copy-publish":              "sharing (v0.2.2): measured once its load model exists",
	"copy-send":                 "sharing (v0.2.2): measured once its load model exists",
	"copy-update":               "sharing (v0.2.2): measured once its load model exists",
	"copy-sync":                 "sharing (v0.2.2): measured once its load model exists",
	"copy-remove":               "sharing (v0.2.2): measured once its load model exists",
	"share-host-can":            "one question to another server when Share opens for it, like connecting",
	"note-save":                 "one save of a note by an invited person, the same writes as a publish",
	"shared-note-save":          "an invited agent's text-only note-save, the same version writes without new files",
	"shared-comment":            "an invited agent's plain comment, the same reply writes as add-reply without attachments",
	"note-text":                 "one read of a note, the same reads as thread",
	"sharing":                   "read when Share opens: who has the artifact, and its copies",
	"member-agents-set":         "one member changing their own switch, one update",
	"member-file":               "one signed link, the same reads as file-url",
	"first-share":               "once before an artifact's first share: every version, for 3 seconds at most",
	"trace":                     "read when an owner opens the history of an artifact: one indexed page",
	"share-give":                "one call for each person given an artifact, the same writes as copy-send",
	"share-person-set":          "one person given another role or removed by the owner: rare, a few writes",
	"shared-leave":              "once for each person and artifact, a few writes",
	"copy-set":                  "a public page set by its owner: rare, one update",
	"copy-renew":                "a public page moved by its owner: rare, one update",
	"copy-link-create":          "a copy by link made by its owner: rare, the same writes as copy-publish",
	"copy-link-accept":          "once for each person and copy, a few writes",
	"copy-readers":              "read by the owner in Share: one call to the copy's host",
	"copy-reader-remove":        "one person taken out by the owner: rare, one update",
	"copy-status":               "asked by the owner's server in Share: one indexed read",
	"copy-recipient-remove":     "one person taken out by the owner: rare, one update",
	"publish-tell":              "one call for each person told, the same writes as copy-send",
	"incoming-copy-set":         "a public page set by its owner: rare, one update",
	"incoming-copy-tell":        "one call for each person told, the same writes as copy-send",
	"host-keys":                 "sharing (v0.2.2): measured once its load model exists",
	"host-key-add":              "sharing (v0.2.2): measured once its load model exists",
	"host-key-set":              "sharing (v0.2.2): measured once its load model exists",
	"host-key-remove":           "sharing (v0.2.2): measured once its load model exists",
	"incoming-upload":           "sharing (v0.2.2): measured once its load model exists",
	"incoming-copy":             "sharing (v0.2.2): measured once its load model exists",
	"incoming-copy-update":      "sharing (v0.2.2): measured once its load model exists",
	"incoming-handle":           "one profile read, asked once before a send through a source",
	"share-host-handle":         "one call to another server, once before a send through it",
	"incoming-copy-remove":      "sharing (v0.2.2): measured once its load model exists",
	"shared":                    "measured separately in BenchmarkSharingReads on a multi-account server",
	"shared-copy":               "sharing (v0.2.2): measured once its load model exists",
	"shared-file":               "sharing (v0.2.2): measured once its load model exists",
	"shared-title":              "sharing (v0.2.2): measured once its load model exists",
	"shared-decide":             "sharing (v0.2.2): measured once its load model exists",
	"shared-undo":               "sharing (v0.2.2): measured once its load model exists",
	"shared-remove":             "sharing (v0.3.6): rare, one update",
	"shared-report":             "sharing (v0.3.2): rare, one insert",
	"shared-artifact-report":    "sharing (v0.3.10): rare, one insert",
	"people":                    "measured separately in BenchmarkSharingReads on a multi-account server",
	"people-find":               "at most 60 a minute per account, so a load run would measure the limit; one read of the handles here",
	"people-set":                "sharing (v0.2.2): measured once its load model exists",
	"person":                    "measured separately in BenchmarkSharingReads on a multi-account server",
	"person-always":             "sharing (v0.2.2): measured once its load model exists",
	"person-always-remove":      "sharing (v0.2.2): measured once its load model exists",
	"person-block":              "sharing (v0.2.2): measured once its load model exists",
	"person-unblock":            "sharing (v0.2.2): measured once its load model exists",
	"person-take-back":          "sharing (v0.2.2): measured once its load model exists",
	"invite-claim":              "sharing (v0.2.2): measured once its load model exists",
	"publish-requests":          "sharing (v0.2.2): measured once its load model exists",
	"publish-request-decide":    "sharing (v0.2.2): measured once its load model exists",
	"publish-request-undo":      "each call needs a request just denied; one conditional update and its event, like access-request-undo",
	"link-resolve":              "one lookup when someone pastes a link; not on a hot path",
	"report":                    "public abuse report form; rare and rate limited",
	"report-counter":            "counter-notice to a takedown; rare",
	"reports":                   "admin review list; rare",
	"report-view":               "one admin review; rare",
	"report-decide":             "admin decision on a report; rare",
	"setup":                     "runs once per install",
	"setup-email":               "runs once per install, before setup, and sends an email",
	"logout":                    "each call needs a fresh login, which is measured",
	"machine-remove":            "destructive admin action; its cost is one update",
	"device-register":           "needs a real push subscription",
	"device-remove":             "needs a registered device",
	"notification-test":         "sends to external push providers",
	"notification-settings":     "Settings screen read; one primary-key lookup per owner",
	"notification-settings-set": "rare; one upsert of a small JSON row",
	"add-template":              "rare; each call adds a template version for good",
	"grant-remove":              "one indexed delete and its event, like session-revoke",
	"grant-edit":                "one indexed update under the artifact's lock and its event, like grant-remove",
	"grant-add":                 "each call needs a live session not yet granted; one insert and its event, like session-revoke",
	"mute-remove":               "needs a mute; one indexed delete and its event",
	"mute-add":                  "each call needs a live session or machine not yet muted; one insert and its event, like grant-add",
	"access-request-decide": "each call needs an open request, at most 5 per session; " +
		"asking (artifact-request) and granting (grant-add) are measured",
	"access-request-undo": "each call needs a request answered moments ago; the grant's delete and one conditional update, " +
		"like access-request-decide",
	"access-request-wait": "holds the call until the owner answers; its check is one indexed read of the request",
	"reply-take-back": "each call needs a reply the agent has not picked up; one conditional delete and its event, " +
		"like grant-remove",
	"send-answers": "each call needs open questions, used up by the call; per item the writes of answer, which is measured, " +
		"in one transaction",
	"post-answers":            "asked by an agent that waits for a post's answers; indexed reads of its questions and their replies, like show",
	"withdraw":                "each call needs the agent's own open questions, used up by the call; one conditional update per question",
	"server-mode-set":         "an admin's rare switch; one count and one settings write",
	"account-export":          "streams the whole account once; its cost is the account's size, not a request's",
	"account-export-status":   "asked while an export downloads; one read from memory",
	"account-import":          "once per move between servers; each call needs a fresh export",
	"account-handle-remove":   "needs a second account; rare, one profile update and two log rows",
	"account-role":            "needs a second account; one conditional update and a log row",
	"account-suspend":         "needs a second account; one conditional update and a log row",
	"account-delete":          "deletes the caller's account and everything in it; can't repeat on one data set",
	"account-remove":          "deletes another account and everything in it; can't repeat on one data set",
	"admin-status":            "admin page: two health checks (storage and email), no database query per call",
	"update-check":            "admin page and menu: two primary-key reads of settings rows",
	"update-check-set":        "an admin's rare switch; one settings write and a log row",
	"account-quota":           "rare admin setting; one upsert and a log row",
	"invite-create":           "limited per inviter per day, and sends email",
	"invite-revoke":           "needs an open invite; one conditional update and a log row",
	"invite-check":            "needs an invite token; one indexed read",
	"invite-stop":             "needs an invite token; two writes, once per address",
	"account-report":          "needs a report; one indexed read and a log row",
	"account-report-resolve":  "needs a report the admin handles; one conditional update and a log row",
	"trusted-device-request":  "rate-limited like pair-start, which is measured; one insert and its event",
	"trusted-device-poll":     "needs a device request each; one indexed read, like pair-poll",
	"trusted-device-cancel":   "needs a device request each; one indexed read and one conditional update",
	"trusted-device-lookup":   "needs a pending request; one indexed read, like pair-poll",
	"trusted-device-approve":  "each call needs a pending request; one insert, one conditional update and an event",
	"trusted-device-deny":     "each call needs a pending request; one conditional update and an event",
	"trusted-device-remove":   "destructive; each call needs an approved device",
	"trusted-devices":         "one indexed read of a short list, like devices",
	"trusted-device-requests": "one indexed read of a short list, like devices",
	"discover-pending":        "Settings screen read; one indexed read of pending pairings",
	"retention":               "one primary-key read of a settings row",
	"retention-set":           "one upsert of a settings row; changed rarely, from Settings",
	"pictures":                "one primary-key read of a settings row, like retention",
	"pictures-set":            "one upsert of a settings row; changed rarely, from Settings",
	"artifact-export":         "packs and stores a whole artifact's files; bounded by the file limits, rare and owner-only",
	"artifact-file-open":      "reads and unpacks an uploaded file; bounded by the file limits, rare and owner-only",
}

// signinReason is why sign-in calls are left out: each needs a browser's
// passkey, an inbox, an SSO provider or a one-time code, and none is on the
// library's hot path; their checks are covered by the sign-in tests.
const signinReason = "a sign-in step: needs a passkey, an inbox, an SSO provider or a one-time code; not on the hot path"

func init() {
	for _, name := range []string{"signin-methods", "passkey-login-start", "passkey-login-finish", "email-link", "email-link-finish", "email-code",
		"email-verify", "recovery-signin", "sso-start", "app-token", "app-code", "passkeys", "passkey-add-start", "passkey-add-finish",
		"passkey-remove", "recovery-codes-new", "email-address", "email-verify-resend", "signin-devices", "signin-device-end",
		"signin-devices-end-others", "security-log", "signin-settings", "signin-settings-set", "signin-settings-change"} {
		Unmeasured[name] = signinReason
	}
	Unmeasured["notification-settings-change"] = "rare; one read and one upsert of a small JSON row"
}

func (a Action) background(w *World, i int) Call {
	if a.Background != nil {
		return a.Background(w, i)
	}
	return a.Call(w, i)
}

func (a Action) samples(n int) int {
	if a.MaxSamples > 0 {
		return min(n, a.MaxSamples)
	}
	return n
}

// SkipNoLoopback is the one reason an action may be skipped at run time:
// rate-limited calls need several loopback addresses, which only Linux has.
const SkipNoLoopback = "needs several loopback addresses (Linux) to stay under the per-address rate limit"

// ExpectedRPS is the expected load: the sum of the mix's rates.
func ExpectedRPS(actions []Action) float64 {
	total := 0.0
	for _, a := range actions {
		total += a.Rate
	}
	return total
}
