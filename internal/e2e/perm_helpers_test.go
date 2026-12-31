package e2e

// Permission rules of what agents and accounts may do, checked through the
// real server over plain JSON, so the tests don't depend on how a rule is
// built. A test names the server features it needs and is skipped on a
// server without them. Each runs on SQLite, and on PostgreSQL when
// CADENZA_TEST_POSTGRES is set.

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/mutex-solutions/cadenza/internal/app"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit/migrated"
)

// obj is a JSON object as sent or received.
type obj = map[string]any

// Features a rule may need, as the server names them.
const (
	fEditing    = "editing"
	fQuestions  = "questions"
	fArchive    = "agent-archive"
	fPages      = "pages"
	postgresEnv = "CADENZA_TEST_POSTGRES"
)

// onEachDB runs rule against a fresh server per database, skipping it when
// the server lacks one of the features.
func onEachDB(t *testing.T, needs []string, rule func(t *testing.T, s *system)) {
	t.Helper()
	dbs := map[string]string{"sqlite": ""}
	if url := os.Getenv(postgresEnv); url != "" {
		dbs["postgres"] = url
	}
	for name, url := range dbs {
		t.Run(name, func(t *testing.T) {
			s := startOn(t, url)
			for _, f := range needs {
				if !s.has(f) {
					t.Skipf("this server has no %s yet", f)
				}
			}
			rule(t, s)
		})
	}
}

// startOn is start with the database at url; "" is SQLite in the data folder.
func startOn(t *testing.T, url string) *system {
	t.Helper()
	return startWith(t, url, nil)
}

// ownAddr is where a server listens itself. Set, startWith also runs its jobs,
// such as notifications, which these tests otherwise do without.
const ownAddr = "CADENZA_ADDR"

// startWith is startOn with more settings.
func startWith(t *testing.T, url string, more map[string]string) *system {
	t.Helper()
	return startLogged(t, url, more, io.Discard)
}

// startLogged is startWith with all the server logs written to log.
func startLogged(t *testing.T, url string, more map[string]string, log io.Writer) *system {
	t.Helper()
	dir := t.TempDir()
	ts := httptest.NewUnstartedServer(nil)
	base := "http://" + ts.Listener.Addr().String()
	env := map[string]string{"CADENZA_DATA_DIR": filepath.Join(dir, "data"), "CADENZA_PUBLIC_URL": base}
	maps.Copy(env, more)
	if url != "" {
		emptyPostgres(t, url)
		env["CADENZA_DATABASE"] = url
	} else {
		migrated.File(t, filepath.Join(env["CADENZA_DATA_DIR"], "cadenza.db"))
	}
	cfg, err := app.LoadConfig(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	srv, err := app.New(context.Background(), cfg, "e2e", slog.New(slog.NewTextHandler(log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	if err != nil {
		t.Fatal(err)
	}
	ts.Config.Handler = srv.Handler()
	ts.Start()
	t.Cleanup(func() { ts.Close(); srv.Close() })
	if more[ownAddr] != "" {
		ctx, stop := context.WithCancel(context.Background())
		ran := make(chan error, 1)
		go func() { ran <- srv.Run(ctx) }()
		t.Cleanup(func() {
			stop()
			if err := <-ran; err != nil {
				t.Errorf("the server's jobs ended with %v", err)
			}
		})
	}
	s := &system{t: t, url: base, dir: dir, stderr: &lockedBuffer{}, env: map[string]string{}}
	var login spec.LoginOutput
	s.api("POST", "/api/v1/auth/setup", spec.SetupInput{Password: "correct horse battery"}, &login)
	s.owner = login.Token
	return s
}

func emptyPostgres(t *testing.T, url string) {
	t.Helper()
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`DROP SCHEMA public CASCADE; CREATE SCHEMA public`); err != nil {
		t.Fatal(err)
	}
}

// do sends JSON as token and returns the status and the answer's object.
func (s *system) do(token, method, path string, in any) (int, obj) {
	s.t.Helper()
	var body io.Reader
	if in != nil {
		b, _ := json.Marshal(in)
		body = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, s.url+path, body)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if s.shows != "" {
		req.Header.Set(spec.HeaderAppShows, s.shows)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	out := obj{}
	_ = json.Unmarshal(raw, &out)
	return res.StatusCode, out
}

// must is do for a call that has to work.
func (s *system) must(token, method, path string, in any) obj {
	s.t.Helper()
	code, out := s.do(token, method, path, in)
	if code >= 300 {
		s.t.Fatalf("%s %s: %d %v", method, path, code, out)
	}
	return out
}

// refused checks that a call was refused with one of the statuses, and
// returns its answer.
func (s *system) refused(what string, code int, out obj, want ...int) obj {
	s.t.Helper()
	if !slices.Contains(want, code) {
		s.t.Fatalf("%s: got %d %v, want %v", what, code, out, want)
	}
	return out
}

// has reports whether the server names a feature.
func (s *system) has(feature string) bool {
	s.t.Helper()
	list, _ := s.must("", "GET", "/api/v1/version", nil)["features"].([]any)
	return slices.Contains(list, any(feature))
}

// agent is one agent session.
type agent struct {
	key, id string
}

// agentOn starts a session on a machine key.
func (s *system) agentOn(machineKey, name string) agent {
	s.t.Helper()
	key, id := s.sessionWithID(machineKey, name)
	return agent{key: key, id: id}
}

// work is an artifact an agent made, and its first version.
type work struct {
	thread, post string
}

var postN int

// make posts a new artifact with one file as agent a.
func (s *system) make(a agent, title string) work {
	s.t.Helper()
	code, out := s.version(a, "", title, 0)
	if code != http.StatusCreated {
		s.t.Fatalf("post %q: %d %v", title, code, out)
	}
	return work{thread: str(out, "thread"), post: str(out, "post")}
}

// version posts one file as a: a new artifact, or a version of thread made
// from version base (0 = not said).
func (s *system) version(a agent, thread, title string, base int) (int, obj) {
	s.t.Helper()
	postN++
	ref := s.uploadAs(a.key, "page.html", fmt.Appendf(nil, "<p>%s %d", title, postN))
	in := obj{"title": title, "retry_id": fmt.Sprintf("r%d", postN), "attachments": []obj{{"file": ref}}}
	if thread == "" {
		in["new_thread"] = true
	} else {
		in["thread_id"] = thread
	}
	if base > 0 {
		in["base_version"] = base
	}
	return s.do(a.key, "POST", "/api/v1/posts", in)
}

// ask asks a question about a version, with more fields from extra.
func (s *system) ask(a agent, w work, text string, extra obj) (int, obj) {
	s.t.Helper()
	postN++
	in := obj{"thread_id": w.thread, "post_id": w.post, "text": text, "retry_id": fmt.Sprintf("q%d", postN)}
	for k, v := range extra {
		in[k] = v
	}
	return s.do(a.key, "POST", "/api/v1/questions", in)
}

// mustAsk is ask for a question that has to be taken; it returns its id.
func (s *system) mustAsk(a agent, w work, text string) string {
	s.t.Helper()
	code, out := s.ask(a, w, text, nil)
	if code >= 300 {
		s.t.Fatalf("ask %q: %d %v", text, code, out)
	}
	return str(out, "question")
}

// allowEdit lets one session edit an artifact, as the owner, and returns the grant.
func (s *system) allowEdit(a agent, thread string) string {
	s.t.Helper()
	out := s.must(s.owner, "POST", "/api/v1/grants", obj{"artifact_id": thread, "scope": spec.ScopeSession, "subject_id": a.id, "can_edit": true})
	return str(out, "grant")
}

// newNotesFollowLevel is the owner's choice that agents see new notes, also
// those of an app that doesn't say how a note starts.
func (s *system) newNotesFollowLevel() {
	s.t.Helper()
	s.must(s.owner, "POST", "/api/v1/settings-sync/notes", obj{"settings": obj{"notes_start": obj{"v": "level", "t": 5}}})
}

// inbox is what waits for the agent: the text of each reply.
func (s *system) inbox(a agent) []string {
	s.t.Helper()
	items, _ := s.must(a.key, "GET", "/api/v1/responses", nil)["items"].([]any)
	var texts []string
	for _, it := range items {
		texts = append(texts, str(it.(obj), "text"))
	}
	return texts
}

// thread is the artifact as the owner's app reads it.
func (s *system) thread(id string) obj {
	s.t.Helper()
	return s.must(s.owner, "GET", "/api/v1/threads/"+id, nil)
}

// questionStatus is the status of one question, as the owner's app reads it.
func (s *system) questionStatus(thread, question string) string {
	s.t.Helper()
	for _, q := range list(s.thread(thread), "questions") {
		if str(q, "id") == question {
			return str(q, "status")
		}
	}
	s.t.Fatalf("no question %s in %s", question, thread)
	return ""
}

// versions is how many versions the artifact has.
func (s *system) versions(id string) int {
	s.t.Helper()
	return len(list(s.thread(id), "posts"))
}

func str(o obj, key string) string {
	v, _ := o[key].(string)
	return v
}

func list(o obj, key string) []obj {
	raw, _ := o[key].([]any)
	out := make([]obj, 0, len(raw))
	for _, x := range raw {
		if m, ok := x.(obj); ok {
			out = append(out, m)
		}
	}
	return out
}

// holds reports whether any of the texts contains part.
func holds(texts []string, part string) bool {
	return slices.ContainsFunc(texts, func(t string) bool { return strings.Contains(t, part) })
}

// jsonText is an answer as text, to look for words in it.
func jsonText(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
