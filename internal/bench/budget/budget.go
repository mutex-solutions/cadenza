package budget

import "time"

// Latency is an action's budget at three quantiles.
type Latency struct {
	P50, P95, P99 time.Duration
}

func ms(p50, p95, p99 float64) Latency {
	d := func(v float64) time.Duration { return time.Duration(v * float64(time.Millisecond)) }
	return Latency{P50: d(p50), P95: d(p95), P99: d(p99)}
}

// Actions are the latency budgets, by action name (internal/bench/harness).
// Measured on SQLite on a GitHub-hosted runner; Postgres gets EngineFactor.
var Actions = map[string]Latency{
	// Lists the owner opens: the library is the first 500 of 10,000 artifacts.
	"library":          ms(15, 25, 40),
	"library-archived": ms(15, 25, 40),
	// The library in pages (ADR-0010): a first page with its counts, later
	// pages, the filter line and search, each on the 10,000 artifacts.
	"library-page":   ms(15, 25, 40),
	"library-scroll": ms(15, 25, 40),
	"library-filter": ms(15, 25, 40),
	"library-search": ms(15, 25, 40),
	"sessions":       ms(8, 12, 20),
	"machines":       ms(3, 5, 15),
	"agent-threads":  ms(6, 10, 20),
	"events":         ms(5, 10, 20),
	"inbox":          ms(8, 15, 30),
	// Opening one thing.
	"thread-view": ms(3, 6, 15),
	"file-url":    ms(1, 3, 8),
	"template":    ms(1, 3, 8),
	"templates":   ms(1, 3, 8),
	"wait":        ms(1, 3, 8),
	// Checks and small reads.
	"me":              ms(1, 3, 8),
	"version":         ms(1, 3, 8),
	"push-config":     ms(1, 3, 8),
	"devices":         ms(1, 3, 8),
	"notifications":   ms(1, 3, 8),
	"pair-poll":       ms(1, 3, 8),
	"server-mode":     ms(1, 3, 8),
	"invites":         ms(1, 3, 8),
	"account-reports": ms(1, 3, 8),
	"admin-log":       ms(1, 3, 8),
	// Admins' numbers: counts and sums over every artifact and file.
	"usage":    ms(5, 10, 20),
	"accounts": ms(10, 20, 40),
	// POST /api/v1/uploads signs the upload and records the grant: about 1.2 ms
	// since the upload proof (v0.2), so 1 ms left no room for CI noise.
	"upload":        ms(2, 4, 10),
	"responses-ack": ms(1, 3, 8),
	// Who can read what. An agent's reads pay for the permission check (one
	// query for the whole list), so these stay as cheap as the reads above.
	"artifacts":       ms(8, 15, 30), // an agent's list of 200, each marked read or ask
	"artifact":        ms(3, 6, 15),
	"file-url-agent":  ms(2, 4, 10), // the file check, then the signed link
	"access":          ms(1, 3, 8),
	"grants":          ms(1, 3, 8),
	"access-requests": ms(1, 3, 8),
	"mutes":           ms(1, 3, 8),
	"artifact-access": ms(1, 3, 8),
	// Writes: one transaction each; the tail is the database syncing its log.
	"artifact-request":    ms(2, 5, 25),
	"artifact-access-set": ms(2, 5, 25),
	"access-level":        ms(2, 5, 25),
	"post":                ms(2, 5, 25),
	"post-new":            ms(2, 5, 25),
	"ask":                 ms(2, 5, 25),
	"ask-decision":        ms(3, 8, 25), // a question on its own also posts a decision version
	"answer":              ms(2, 5, 25),
	"dismiss":             ms(2, 5, 25),
	"done":                ms(2, 5, 25),
	"add-reply":           ms(2, 5, 25),
	"reply":               ms(2, 5, 25),
	"thread-read":         ms(2, 5, 25),
	"thread-status":       ms(2, 5, 25),
	"machine-rename":      ms(2, 5, 25),
	"session-revoke":      ms(2, 5, 25),
	"pair-approve":        ms(2, 5, 25),
	"pair-start":          ms(2, 5, 25), // inserts a pairing
	"session-key":         ms(2, 5, 25), // writes the session and its key hash
	"star":                ms(2, 5, 25),
	"unstar":              ms(2, 5, 25),
	// The owner's uploads and canvases (ADR-0002). Uploading checks each
	// file is stored before its transaction; publishing renders the
	// canvas's Markdown; a delete also removes stars, access and the draft.
	"owner-upload":        ms(3, 6, 25),
	"owner-draft-save":    ms(2, 5, 25),
	"owner-draft-publish": ms(3, 6, 25),
	"owner-draft-discard": ms(2, 5, 25),
	"owner-rename":        ms(2, 5, 25),
	"owner-unpublish":     ms(2, 5, 25),
	"owner-publish":       ms(2, 5, 25),
	"owner-delete":        ms(3, 6, 25),
	"owner-draft":         ms(1, 3, 8),
	"owner-drafts":        ms(2, 4, 10), // up to 500 titles, never their content
	// End to end across two clients.
	"answer-to-wait": ms(5, 10, 50),
	"post-to-stream": ms(5, 10, 50),
	// Hashing the password is slow on purpose (Argon2id).
	"login": ms(300, 400, 500),
}

// EngineFactor scales the budgets per database engine.
// Postgres commits sync to disk on every write (SQLite in WAL mode syncs at
// checkpoints), so its writes take a few milliseconds more.
var EngineFactor = map[string]float64{"sqlite": 1, "postgres": 2.5}

// Health limits.
const (
	// MaxStartup is server start on the standard library: open, migrate, wire.
	MaxStartup = time.Second
	// MaxBinaryBytes is the cadenza-server binary as `make build` makes it:
	// accounts, SSO, passkeys, sharing, notifications and the Postgres store
	// took v0.2 from 40 MB to about 43 MB; 48 MB leaves headroom for one
	// more feature round before the budget is revisited.
	MaxBinaryBytes = 48 << 20
	// MaxImageBytes is the container image.
	MaxImageBytes = 60 << 20
	// LeakBytesPerRequest is the steady heap growth per request a soak tolerates.
	LeakBytesPerRequest = 512
	// MinSustainedRPS is the least capacity the full tier accepts, far above
	// the expected load of a busy install.
	MinSustainedRPS = 200
)

// P99 returns the action's p99 budget on SQLite.
func P99(action string) (time.Duration, bool) {
	b, ok := Actions[action]
	return b.P99, ok
}

// For returns the action's budget on engine.
func For(engine, action string) (Latency, bool) {
	b, ok := Actions[action]
	if !ok {
		return Latency{}, false
	}
	f := EngineFactor[engine]
	if f == 0 {
		f = 1
	}
	scale := func(d time.Duration) time.Duration { return time.Duration(float64(d) * f) }
	return Latency{P50: scale(b.P50), P95: scale(b.P95), P99: scale(b.P99)}, true
}
