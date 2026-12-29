package budget

import "time"

// Latency is an action's budget at three quantiles.
type Latency struct {
	P50, P95, P99 time.Duration
	// Commits marks an action whose answer waits for a transaction to commit.
	Commits bool
}

func ms(p50, p95, p99 float64) Latency {
	d := func(v float64) time.Duration { return time.Duration(v * float64(time.Millisecond)) }
	return Latency{P50: d(p50), P95: d(p95), P99: d(p99)}
}

// write is the budget of an action that commits a transaction.
func write(p50, p95, p99 float64) Latency {
	l := ms(p50, p95, p99)
	l.Commits = true
	return l
}

// Actions are the latency budgets, by action name (internal/bench/harness).
// Measured on SQLite on a GitHub-hosted runner; Postgres gets EngineFactor.
var Actions = map[string]Latency{
	"reply-take-back":     write(2, 5, 25),
	"session-end":         write(2, 5, 25),
	"withdraw":            write(2, 5, 25),
	"access-request-wait": ms(1, 3, 8),
	"post-answers":        ms(1, 3, 8),
	"send-answers":        write(4, 10, 25),
	// Lists the owner opens: the library is the first 500 of 10,000 artifacts.
	"library":          ms(15, 25, 40),
	"library-archived": ms(15, 25, 40),
	// The library in pages: a first page with its counts, later
	// pages, the filter line and search, each on the 10,000 artifacts.
	"library-page":   ms(15, 25, 40),
	"library-scroll": ms(15, 25, 40),
	"library-filter": ms(15, 25, 40),
	"library-search": ms(18, 25, 40), // every search matches rows, so each pays for its row facts
	// Words found only inside artifacts. Some are in every one of the
	// 10,000, and a search that matches them all counts them all.
	"library-search-text": ms(24, 34, 54),
	"sessions":            ms(8, 12, 20),
	"machines":            ms(3, 5, 15),
	"agent-threads":       ms(6, 10, 20),
	"events":              ms(5, 10, 20),
	"inbox":               ms(10, 15, 30), // each reply loads its question: 3–4.5 ms, twice that on slow runners
	// Opening one thing.
	"thread-view":  ms(3, 6, 15),
	"file-url":     ms(1, 3, 8),
	"template":     ms(1, 3, 8),
	"catalog":      ms(1, 3, 8),
	"catalog-item": ms(1, 3, 8),
	"templates":    ms(1, 3, 8),
	"wait":         ms(1, 3, 8),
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
	"session-usage": ms(5, 10, 20),
	"usage":         ms(5, 10, 20),
	"accounts":      ms(10, 20, 40),
	// POST /api/v1/uploads signs the upload and records the grant: about 1.2 ms,
	// 2.2 ms on the slowest runners (where every action takes about twice as long).
	"upload":        write(3, 4, 10),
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
	"artifact-request":    write(2, 5, 25),
	"artifact-access-set": write(2, 5, 25),
	"access-level":        write(2, 5, 25),
	"access-agents-edit":  write(2, 5, 25),
	"post":                write(2, 5, 25),
	"post-new":            write(2, 5, 25),
	"ask":                 write(2, 5, 25),
	"ask-decision":        write(3, 8, 25), // a question on its own also posts a decision version
	"answer":              write(2, 5, 25),
	"dismiss":             write(2, 5, 25),
	"done":                write(2, 5, 25),
	"add-reply":           write(2, 5, 25),
	"reply":               write(2, 5, 25),
	"thread-read":         write(2, 5, 25),
	"thread-status":       write(2, 5, 25),
	"machine-rename":      write(2, 5, 25),
	"session-revoke":      write(2, 5, 25),
	"pair-approve":        write(2, 5, 25),
	"pair-start":          write(2, 5, 25), // inserts a pairing
	"session-key":         write(2, 5, 25), // writes the session and its key hash
	"star":                write(2, 5, 25),
	"unstar":              write(2, 5, 25),
	// The owner's uploads and canvases. Uploading checks each
	// file is stored before its transaction; publishing renders the
	// canvas's Markdown; a delete also removes stars, access and the draft.
	"owner-upload":        write(3, 6, 25),
	"owner-draft-save":    write(2, 5, 25),
	"owner-draft-publish": write(3, 6, 25),
	"owner-draft-discard": write(2, 5, 25),
	"owner-rename":        write(2, 5, 25),
	"owner-unpublish":     write(2, 5, 25),
	"owner-publish":       write(2, 5, 25),
	"owner-delete":        write(3, 6, 25),
	"owner-draft":         ms(1, 3, 8),
	"owner-drafts":        ms(2, 4, 10), // up to 500 titles, never their content
	// Settings, sharing and activity outside the background mix.
	"account-export-status":        ms(1, 3, 8),
	"agent-links":                  ms(2, 4, 12),
	"agent-publishing":             ms(1, 3, 8),
	"agent-publishing-seen":        write(2, 5, 25),
	"artifact-copies":              ms(1, 3, 8),
	"artifact-unsent":              write(2, 5, 25),
	"discover-pending":             ms(1, 3, 8),
	"files":                        ms(2, 4, 12),
	"first-share":                  ms(2, 4, 12),
	"host-keys":                    ms(1, 3, 8),
	"hosts":                        ms(1, 3, 8),
	"invites-stopped":              ms(1, 3, 8),
	"settings-mentions":            ms(1, 3, 8),
	"notification-settings":        ms(1, 3, 8),
	"notification-settings-change": write(2, 5, 25),
	"notification-settings-set":    write(2, 5, 25),
	"passkeys":                     ms(1, 3, 8),
	"people":                       ms(2, 4, 12),
	"pictures":                     ms(1, 3, 8),
	"pictures-set":                 write(2, 5, 25),
	"publish-requests":             ms(2, 4, 12),
	"reports":                      ms(2, 4, 12),
	"retention":                    ms(1, 3, 8),
	"retention-set":                write(2, 5, 25),
	"security-log":                 ms(2, 4, 12),
	"share-hosts":                  ms(2, 4, 12),
	"shared":                       ms(2, 4, 12),
	"sharing":                      ms(2, 4, 12),
	"signin-devices":               ms(1, 3, 8),
	"signin-methods":               ms(1, 3, 8),
	"signin-settings":              ms(1, 3, 8),
	"synced-settings":              ms(1, 3, 8),
	"synced-settings-merge":        write(2, 5, 25),
	"trace":                        ms(2, 4, 12),
	"trusted-device-requests":      ms(1, 3, 8),
	"trusted-devices":              ms(1, 3, 8),
	"update-check":                 ms(1, 3, 8),
	// End to end across two clients.
	"answer-to-wait": write(5, 10, 50),
	"post-to-stream": write(5, 10, 50),
	// Hashing the password is slow on purpose (Argon2id).
	"login": ms(300, 400, 500),
}

// EngineFactor scales the budgets per database engine.
// Postgres commits sync to disk on every write (SQLite in WAL mode syncs at
// checkpoints), so its writes take a few milliseconds more.
var EngineFactor = map[string]float64{"sqlite": 1, "postgres": 2.5}

// CommitP99 is the least p99 budget of an action that commits, per engine.
// A Postgres commit waits for the disk, and on a shared runner the disk
// stops for 50 to 160 ms a few times a run: whichever write is waiting then
// has that as its p99. Lowered 2026-12-22; raise after optimisation.
var CommitP99 = map[string]time.Duration{"postgres": 200 * time.Millisecond}

// MinSustainedRPS is the least capacity the full tier accepts per engine, far
// above the expected load of a busy install. Postgres: lowered 2026-12-22;
// raise after optimisation.
var MinSustainedRPS = map[string]float64{"sqlite": 200, "postgres": 75}

const (
	// MaxStartup is server start on the standard library.
	MaxStartup = time.Second
	// MaxBinaryBytes is the cadenza-server binary as `make build` makes it
	// (about 43 MB), with headroom before the budget is revisited.
	MaxBinaryBytes = 48 << 20
	// MaxImageBytes is the container image.
	MaxImageBytes = 60 << 20
	// LeakBytesPerRequest is the steady heap growth per request a soak tolerates.
	LeakBytesPerRequest = 512
)

// P99 returns the action's p99 budget on engine.
func P99(engine, action string) (time.Duration, bool) {
	b, ok := For(engine, action)
	return b.P99, ok
}

// For returns the action's budget on engine.
func For(engine, action string) (Latency, bool) {
	b, ok := Actions[action]
	if !ok {
		b, ok = standalone[action]
	}
	if !ok {
		return Latency{}, false
	}
	f := EngineFactor[engine]
	if f == 0 {
		f = 1
	}
	scale := func(d time.Duration) time.Duration { return time.Duration(float64(d) * f) }
	out := Latency{P50: scale(b.P50), P95: scale(b.P95), P99: scale(b.P99), Commits: b.Commits}
	if b.Commits {
		out.P99 = max(out.P99, CommitP99[engine])
	}
	return out, true
}
