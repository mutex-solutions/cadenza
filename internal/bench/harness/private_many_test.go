package harness

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/bench/sqlcount"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// manyWorld is a server whose owner has 50 notes agents may read beside any
// number of private ones, and an agent session that asks about them.
type manyWorld struct {
	t      *testing.T
	s      *session
	db     *sql.DB
	key    string
	id     string // the session's
	shared string // a file every note holds
}

func (m *manyWorld) exec(query string) {
	m.t.Helper()
	if _, err := m.db.ExecContext(m.t.Context(), query); err != nil {
		m.t.Fatalf("%s: %v", query, err)
	}
}

func (m *manyWorld) one(query string) string {
	m.t.Helper()
	var s string
	if err := m.db.QueryRowContext(m.t.Context(), query).Scan(&s); err != nil {
		m.t.Fatalf("%s: %v", query, err)
	}
	return s
}

func openMany(t *testing.T, eng Engine) *manyWorld {
	t.Helper()
	o := smallOptions(t)
	s, err := open(t.Context(), o, eng, "private-many")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.close)
	driver, dsn := "sqlite", "file:"+filepath.Join(o.WorkDir, "sqlite-private-many", "cadenza.db")+"?_pragma=busy_timeout(10000)"
	if eng.Name == "postgres" {
		driver, dsn = "pgx", eng.PostgresURL
	}
	db, err := sql.Open(driver, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	m := &manyWorld{t: t, s: s, db: db, shared: strings.Repeat("ab", 32)}
	if m.key, err = s.w.mint(t.Context(), 0, "claude", "private-many"); err != nil {
		t.Fatal(err)
	}
	m.id = m.one(`SELECT id FROM agent_sessions ORDER BY created_at DESC, id LIMIT 1`)
	// Everything, so that only what is private keeps an agent out.
	if _, err := s.w.c.Do(t.Context(), Call{Method: "POST", Path: "/api/v1/access/level", Token: s.w.owner, Body: spec.AccessLevelInput{Level: spec.LevelEverything}}, nil); err != nil {
		t.Fatal(err)
	}
	owner := m.one(`SELECT owner_id FROM agent_sessions WHERE id = '` + m.id + `'`)
	m.exec(fmt.Sprintf(`INSERT INTO files (owner_id, sha256, size, type, name, created_at) VALUES ('%s', '%s', 1, 'image/png', 'a.png', 1)`, owner, m.shared))
	m.notes(owner, "z", 50, true)
	return m
}

// notes adds n notes with two versions, of which the session knows the first
// when it is read. All hold the shared file, and each is newer than every
// artifact before it. Private ones are named a, so that they come first by id too.
func (m *manyWorld) notes(owner, name string, n int, read bool) {
	m.t.Helper()
	from := fmt.Sprintf(`FROM (WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < %d) SELECT i FROM n) x, (SELECT MAX(updated_at) AS at FROM threads) latest`, n)
	id := "'t_" + name + "-' || i"
	m.exec(fmt.Sprintf(`INSERT INTO threads (id, owner_id, session_id, machine_id, title, status, next_seq, created_at, updated_at, author, kind)
		SELECT %s, '%s', '', '', 'Note %s ' || i, 'open', 3, latest.at + i, latest.at + i, 'owner', 'canvas' %s`, id, owner, name, from))
	for seq := 1; seq <= 2; seq++ {
		m.exec(fmt.Sprintf(`INSERT INTO posts (id, owner_id, thread_id, seq, title, summary, summary_html, session_id, retry_id, created_at)
			SELECT 'p%d_%s-' || i, '%s', %s, %d, 'Note', '', '', '', 'p%d_%s' || i, latest.at + i %s`, seq, name, owner, id, seq, seq, name, from))
	}
	m.exec(fmt.Sprintf(`INSERT INTO attachments (post_id, idx, template, version, data, view, file)
		SELECT 'p2_%s-' || i, 0, '', 0, '', '', '{"sha256":"%s","name":"a.png","type":"image/png","size":1}' %s`, name, m.shared, from))
	m.exec(fmt.Sprintf(`INSERT INTO artifact_files (owner_id, sha256, thread_id) SELECT '%s', '%s', %s %s`, owner, m.shared, id, from))
	if read {
		m.exec(fmt.Sprintf(`INSERT INTO artifact_reads (owner_id, session_id, artifact_id, version, updated_at) SELECT '%s', '%s', %s, 1, 1 %s`, owner, m.id, id, from))
	}
	if name == "a" {
		m.exec(fmt.Sprintf(`INSERT INTO artifact_access (owner_id, artifact_id, rule, machine_id, hidden, updated_at) SELECT '%s', %s, 'owner', '', 1, 1 %s`, owner, id, from))
	}
	m.exec("ANALYZE")
}

// private makes n the number of private notes there are.
func (m *manyWorld) private(n int, read bool) {
	m.t.Helper()
	m.exec(`DELETE FROM artifact_access WHERE artifact_id LIKE 't_a-%'`)
	for _, x := range []string{"threads WHERE id", "artifact_files WHERE thread_id", "artifact_reads WHERE artifact_id", "posts WHERE thread_id"} {
		m.exec("DELETE FROM " + x + " LIKE 't_a-%'")
	}
	m.exec(`DELETE FROM attachments WHERE post_id LIKE 'p2_a-%'`)
	m.notes(m.one(`SELECT owner_id FROM agent_sessions WHERE id = '`+m.id+`'`), "a", n, read)
}

// agentLists are the calls with which an agent lists or looks through what
// there is. Each answers the same however many private notes there are.
func (m *manyWorld) agentLists() map[string]Call {
	get := func(path string) Call { return Call{Method: "GET", Path: "/api/v1/" + path, Token: m.key} }
	return map[string]Call{
		"inbox": get("responses"), "list": get("artifacts"), "list with shared": get("artifacts?originals=true"), "artifacts": get("threads"),
		"templates": get("templates"), "template": get("templates/progress"), "status": get("session/usage"), "sources": get("hosts"),
		"pictures": get("pictures"), "file": get("files/" + m.shared), "open": get("artifacts/t_z-7"),
	}
}

// measured is what a call answered and what it took.
type measured struct {
	statements int64
	took       time.Duration
	answer     string
}

func (m *manyWorld) measure(call Call) measured {
	m.t.Helper()
	var out measured
	call.Then = func(b []byte) { out.answer = steady(b) }
	var times []time.Duration
	for range 3 { // the last one is counted: what the first keeps for later is there
		count := new(sqlcount.Call)
		began := time.Now()
		if err := serveDirect(sqlcount.WithCall(context.WithoutCancel(m.t.Context()), count), m.s.env.Handler, call); err != nil {
			m.t.Fatal(err)
		}
		times = append(times, time.Since(began))
		out.statements = count.Statements()
	}
	slices.Sort(times)
	out.took = times[len(times)/2]
	return out
}

// steady is an answer without a link's signature, which has the time in it.
func steady(b []byte) string {
	var v map[string]any
	if json.Unmarshal(b, &v) == nil {
		delete(v, "url")
		delete(v, "expires")
		b, _ = json.Marshal(v)
	}
	return string(b)
}

// An agent's calls answer the same, in as many statements, however many
// private notes stand beside what it may see, also when it opened them before
// they were private.
func TestPrivateNotesCostAnAgentNothing(t *testing.T) {
	for _, eng := range waitEngines(os.Getenv) {
		t.Run(eng.Name, func(t *testing.T) {
			m := openMany(t, eng)
			before := map[string]measured{}
			for name, call := range m.agentLists() {
				before[name] = m.measure(call)
			}
			for _, c := range []struct {
				what string
				n    int
				read bool
			}{{"private", 500, false}, {"private", 5000, false}, {"opened, now private", 500, true}, {"opened, now private", 5000, true}} {
				m.private(c.n, c.read)
				for name, call := range m.agentLists() {
					got, want := m.measure(call), before[name]
					t.Logf("%-17s %5d %s: %d statements in %s, %d in %s with none", name, c.n, c.what, got.statements, got.took, want.statements, want.took)
					if got.statements != want.statements {
						t.Errorf("%s with %d notes %s: %d statements, want %d as with none", name, c.n, c.what, got.statements, want.statements)
					}
					if got.answer != want.answer {
						t.Errorf("%s with %d notes %s answers otherwise:\n%.200s\nnot\n%.200s", name, c.n, c.what, got.answer, want.answer)
					}
				}
			}
			if inbox, list := before["inbox"], before["list"]; !strings.Contains(inbox.answer, "Note z 50") || strings.Count(list.answer, "Note z") != 50 ||
				inbox.statements > 7 || list.statements > 4 || before["artifacts"].statements > 3 {
				t.Errorf("the world proves nothing, or a call takes more statements than it may: %+v", before)
			}
		})
	}
}

// A file only private notes hold is, to an agent, a file that isn't there.
func TestAFileOfPrivateNotesIsUnknown(t *testing.T) {
	for _, eng := range waitEngines(os.Getenv) {
		t.Run(eng.Name, func(t *testing.T) {
			m := openMany(t, eng)
			m.private(500, false)
			m.exec(`DELETE FROM artifact_files WHERE thread_id LIKE 't_z-%'`)
			ask := func(sha256 string) (string, int64) {
				count := new(sqlcount.Call)
				err := serveDirect(sqlcount.WithCall(t.Context(), count), m.s.env.Handler, Call{Method: "GET", Path: "/api/v1/files/" + sha256, Token: m.key})
				said, _, _ := strings.Cut(strings.ReplaceAll(fmt.Sprint(err), sha256, "…"), `"request_id"`)
				return said, count.Statements()
			}
			got, n := ask(m.shared)
			want, wantN := ask(strings.Repeat("cd", 32))
			if !strings.Contains(got, ": 404 ") || got != want || n != wantN {
				t.Errorf("a file of private notes: %s in %d statements, one that isn't there: %s in %d", got, n, want, wantN)
			}
		})
	}
}
