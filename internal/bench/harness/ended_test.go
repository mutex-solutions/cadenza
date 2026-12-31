package harness

import (
	"bytes"
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/app"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// storesAfterTheEnd are the calls that may store something for a session that
// ended meanwhile, and why.
var storesAfterTheEnd = map[string]string{
	"session-end":     "it ends the session",
	"upload":          "a leave to upload is no content and ends by itself: only a post, which is refused, uses the bytes",
	"responses-ack":   "it says that the session has what it was given before",
	"share/publishes": "a page goes to its source in several steps, and one that began is finished",
}

// storesBesideTheEnd are the calls that store nothing for a session that has
// ended, but don't keep it from ending while they store, and why.
var storesBesideTheEnd = map[string]string{
	"artifact/shared": "the history says that it was opened, and it was",
}

// refusedAs are the calls whose session's grant ended with it and that answer
// so, before they store anything. The others answer 401.
var refusedAs = map[string]int{"draw": http.StatusForbidden, "artifact/shared": http.StatusNotFound}

// What an agent's call was about to store when its session was revoked or its
// computer removed is refused, and nothing of it is stored. This goes through
// every call in the spec a session key reaches, so a new one is in it too.
func TestAnEndedSessionStoresNothing(t *testing.T) {
	t.Run("SQLite", func(t *testing.T) { endedSessions(t, "sqlite:"+t.TempDir()+"/ended.db") })
}

func TestAnEndedSessionStoresNothingPostgres(t *testing.T) { endedSessions(t, sharingPostgres(t)) }

func endedSessions(t *testing.T, path string) {
	w := newEndedWorld(t, path)
	for _, e := range spec.AgentReachable() {
		for how, call := range agentCalls[e.Name] {
			name := strings.TrimSuffix(e.Name+"/"+how, "/")
			t.Run(name, func(t *testing.T) { w.on(t).check(name, e, call) })
		}
	}
}

// sessionEnds are what a session's end leaves, without what the owner's call
// closes beside it: that alone has to be enough.
var sessionEnds = map[string]string{
	"revoked":          "UPDATE agent_sessions SET revoked_at = 1 WHERE id = '%s'",
	"computer removed": "UPDATE machines SET removed_at = 1 WHERE id = (SELECT machine_id FROM agent_sessions WHERE id = '%s')",
}

type endedAgent struct{ key, session string }

// lastUsed is when each session and its computer were last used: in 2100. A call
// notes that anew once it is a minute old, so for these the clock stands still,
// however long the calls take. It says that a call came, not what it stores.
const lastUsed = 4102444800000

// endedWorld is a server with two people, and a connection of its own to the
// server's database.
type endedWorld struct {
	t             *testing.T
	p             readProbe
	owner, friend string // their sign-ins
	machine       string // the key of the owner's computer
	turns         *writeTurns
	db            *sql.DB
	postgres      bool
	host          string
	n             int
}

func newEndedWorld(t *testing.T, path string) *endedWorld {
	people, _, machine := readAccounts(t, path, 1)
	cfg, err := app.LoadConfig(func(k string) string {
		return map[string]string{"CADENZA_DATA_DIR": t.TempDir(), "CADENZA_PUBLIC_URL": exchangeURL, "CADENZA_MODE": "public", "CADENZA_DATABASE": path}[k]
	})
	must(t, err)
	turns := &writeTurns{}
	s, err := app.New(t.Context(), cfg, "test", slog.New(slog.DiscardHandler), app.WithDriverWrapper(turns.wrap))
	must(t, err)
	t.Cleanup(func() { s.Close() })
	w := &endedWorld{t: t, p: readProbe{t: t, h: s.Handler()}, owner: people[0].token, friend: people[1].token, machine: machine, turns: turns}
	if file, ok := strings.CutPrefix(path, "sqlite:"); ok {
		w.db, err = sql.Open("sqlite", "file:"+file+"?_pragma=busy_timeout(5000)")
	} else {
		w.postgres = true
		w.db, err = sql.Open("pgx", path)
	}
	must(t, err)
	t.Cleanup(func() { w.db.Close() })
	var host spec.ShareHost
	w.p.post(w.owner, "share-hosts/here", nil, &host)
	w.host = host.ID
	// Agents may ask for the notes that people make.
	for _, person := range []string{w.owner, w.friend} {
		w.p.newNotesFollowLevel(person)
	}
	return w
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (w *endedWorld) on(t *testing.T) *endedWorld {
	x := *w
	x.t, x.p.t = t, t
	x.n = len(t.Name()) * 1000 // names and files of its own
	return &x
}

func (w *endedWorld) exec(query string) {
	w.t.Helper()
	_, err := w.db.ExecContext(w.t.Context(), query)
	must(w.t, err)
}

func (w *endedWorld) agentsPublish(may bool) {
	w.p.post(w.owner, "share-hosts/"+w.host, spec.ShareHostSettings{AgentsMayPublish: &may}, nil)
}

// agent is a new session on the owner's computer.
func (w *endedWorld) agent() endedAgent {
	name := kernel.NewID("x")
	var out spec.SessionKeyOutput
	w.p.post(w.machine, "sessions", spec.SessionKeyInput{Agent: "codex", AgentSessionID: name}, &out)
	a := endedAgent{key: out.SessionKey}
	arg := "?"
	if w.postgres {
		arg = "$1"
	}
	must(w.t, w.db.QueryRowContext(w.t.Context(), "SELECT id FROM agent_sessions WHERE external_id = "+arg, name).Scan(&a.session))
	w.exec(fmt.Sprintf("UPDATE agent_sessions SET last_used_at = %d WHERE id = '%s'", lastUsed, a.session))
	w.exec(fmt.Sprintf("UPDATE machines SET last_seen_at = %d", lastUsed))
	return a
}

func (w *endedWorld) call(e spec.Endpoint, a endedAgent, path string, body any) (int, string) {
	w.t.Helper()
	req, err := newRequest(w.t.Context(), "", Call{Method: e.Method, Token: a.key, Path: "/api/v1/" + path, Body: body})
	must(w.t, err)
	req.RemoteAddr = "127.0.0.1:40000"
	rec := httptest.NewRecorder()
	w.p.h.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func (w *endedWorld) check(name string, e spec.Endpoint, call agentCall) {
	t := w.t
	reason := storesAfterTheEnd[name]
	if !w.stores(e, call, reason == "" && storesBesideTheEnd[name] == "") {
		if e.Method != http.MethodGet {
			t.Error("it stored nothing, so nothing is shown: give it something to store")
		}
		return
	}
	if reason != "" {
		return
	}
	for how, end := range sessionEnds {
		a := w.agent()
		path, body := call(w, a)
		var before map[string][]string
		w.turns.set(func() {
			w.exec(fmt.Sprintf(end, a.session))
			before = w.rows()
		}, nil)
		code, said := w.call(e, a, path, body)
		w.turns.set(nil, nil)
		if before == nil {
			t.Fatalf("%s: it never came to store anything: %d %s", how, code, said)
		}
		if want := cmp.Or(refusedAs[name], http.StatusUnauthorized); code != want {
			t.Errorf("%s: %d %s; want %d", how, code, said, want)
		}
		if tables := changed(before, w.rows()); len(tables) > 0 {
			t.Errorf("%s: it still stored in %v", how, tables)
		}
		w.exec("UPDATE machines SET removed_at = NULL")
	}
}

// stores makes the call with a session that goes on and says whether it stores
// anything. On PostgreSQL, where two transactions store at once, each one that
// does must hold the computer's lock when it commits: revoking the session and
// removing the computer wait for that.
func (w *endedWorld) stores(e spec.Endpoint, call agentCall, holds bool) bool {
	a := w.agent()
	path, body := call(w, a)
	before := w.rows()
	w.turns.set(nil, func(tables []string) {
		if w.postgres && holds && !w.held(a) {
			w.t.Errorf("it stores in %v without the computer's lock, so the session can end beside it", tables)
		}
	})
	code, said := w.call(e, a, path, body)
	w.turns.set(nil, nil)
	if code >= 300 {
		w.t.Fatalf("a live session: %d %s", code, said)
	}
	return len(changed(before, w.rows())) > 0
}

// held is whether somebody has the lock that ending the session takes.
func (w *endedWorld) held(a endedAgent) bool {
	ctx := w.t.Context()
	tx, err := w.db.BeginTx(ctx, nil)
	must(w.t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, "SET LOCAL lock_timeout = '100ms'")
	must(w.t, err)
	_, err = tx.ExecContext(ctx, `INSERT INTO request_locks (owner_id, machine_id) SELECT owner_id, machine_id FROM agent_sessions WHERE id = $1
		ON CONFLICT (owner_id, machine_id) DO UPDATE SET machine_id = excluded.machine_id`, a.session)
	if err != nil && !strings.Contains(err.Error(), "55P03") {
		w.t.Error(err)
	}
	return err != nil
}

// rows are all rows of all tables, as text. The rows of request_locks are
// locks and no data.
func (w *endedWorld) rows() map[string][]string {
	w.t.Helper()
	ctx := context.WithoutCancel(w.t.Context())
	list := "SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' AND name NOT LIKE '%fts%'"
	if w.postgres {
		list = "SELECT table_name FROM information_schema.tables WHERE table_schema = current_schema()"
	}
	out := map[string][]string{}
	for _, name := range w.texts(ctx, list) {
		if name = strings.Trim(name, "[]"); name != "request_locks" {
			out[name] = w.texts(ctx, `SELECT * FROM "`+name+`"`)
		}
	}
	return out
}

func (w *endedWorld) texts(ctx context.Context, query string) []string {
	w.t.Helper()
	rows, err := w.db.QueryContext(ctx, query)
	must(w.t, err)
	defer rows.Close()
	cols, err := rows.Columns()
	must(w.t, err)
	var out []string
	for rows.Next() {
		row, to := make([]sql.RawBytes, len(cols)), make([]any, len(cols))
		for i := range row {
			to[i] = &row[i]
		}
		must(w.t, rows.Scan(to...))
		out = append(out, "["+string(bytes.Join(raw(row), []byte("|")))+"]")
	}
	must(w.t, rows.Err())
	slices.Sort(out)
	return out
}

func raw(row []sql.RawBytes) [][]byte {
	out := make([][]byte, len(row))
	for i := range row {
		out[i] = row[i]
	}
	return out
}

func changed(before, after map[string][]string) []string {
	var tables []string
	for name, rows := range after {
		if !slices.Equal(before[name], rows) {
			tables = append(tables, name)
		}
	}
	slices.Sort(tables)
	return tables
}

// fileOf is the hash of a file of an artifact's latest version.
func (w *endedWorld) fileOf(id string) string {
	arg := "?"
	if w.postgres {
		arg = "$1"
	}
	var sha string
	must(w.t, w.db.QueryRowContext(w.t.Context(), "SELECT sha256 FROM artifact_files WHERE thread_id = "+arg+" LIMIT 1", id).Scan(&sha))
	return sha
}
