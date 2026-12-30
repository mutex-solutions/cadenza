package backup_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/backup"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/blob/diskblob"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/postgres"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/catalog"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

var ctx = context.Background()

// stores is what both engines' stores provide that the drill uses.
type stores interface {
	Access() access.Store
	Account() account.Store
	Library() library.Store
	Permission() permission.Store
	Files() files.Repo
	Catalog() catalogdomain.Repo
	Sharing() sharing.Store
	Legal() legal.Repo
	SearchFill() *sqlstore.SearchFill
	ClaimWriter(ctx context.Context) (func() error, error)
	Close() error
}

// engine is one database engine in the drill: how to open a store and the
// raw database for a target.
type engine struct {
	name  string
	open  func(t *testing.T, target backup.Target) stores
	raw   func(t *testing.T, target backup.Target) *sql.DB
	fresh func(t *testing.T) backup.Target
}

func sqliteEngine() engine {
	return engine{name: "sqlite",
		fresh: func(t *testing.T) backup.Target {
			dir := t.TempDir()
			if err := os.Mkdir(filepath.Join(dir, "db"), 0o700); err != nil {
				t.Fatal(err)
			}
			return backup.Target{Database: "sqlite:" + filepath.Join(dir, "db", "cadenza.db"), BlobDir: filepath.Join(dir, "blobs"), WorkDir: dir}
		},
		open: func(t *testing.T, tg backup.Target) stores {
			s, err := sqlite.Open(ctx, strings.TrimPrefix(tg.Database, "sqlite:"))
			if err != nil {
				t.Fatal(err)
			}
			return s
		},
		raw: func(t *testing.T, tg backup.Target) *sql.DB {
			db, err := sql.Open("sqlite", "file:"+strings.TrimPrefix(tg.Database, "sqlite:")+"?mode=ro")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { db.Close() })
			return db
		},
	}
}

// postgresEngine makes a fresh database per target next to the one
// CADENZA_TEST_POSTGRES names (advisory locks are per database, so other
// suites on that database never collide with the drill).
func postgresEngine(admin string) engine {
	return engine{name: "postgres",
		fresh: func(t *testing.T) backup.Target {
			u := storetest.PostgresDB(t, admin, "")
			dir := t.TempDir()
			return backup.Target{Database: u.String(), BlobDir: filepath.Join(dir, "blobs"), WorkDir: dir}
		},
		open: func(t *testing.T, tg backup.Target) stores {
			s, err := postgres.Open(ctx, tg.Database)
			if err != nil {
				t.Fatal(err)
			}
			return s
		},
		raw: func(t *testing.T, tg backup.Target) *sql.DB {
			db, err := sql.Open("pgx", tg.Database)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { db.Close() })
			return db
		},
	}
}

func engines() []engine {
	out := []engine{sqliteEngine()}
	if u := os.Getenv("CADENZA_TEST_POSTGRES"); u != "" {
		out = append(out, postgresEngine(u))
	}
	return out
}

// seed fills a store the way the server does: an owner, a paired machine,
// an agent's post with a file, a question, the owner's upload attached to
// its answer, and a canvas draft.
func seed(t *testing.T, st stores, blobDir, title string) {
	t.Helper()
	clock, bus := kernel.SystemClock{}, eventlog.NewBus(0)
	blobs, err := diskblob.New(diskblob.Config{Dir: blobDir, BaseURL: "http://x", Secret: []byte(strings.Repeat("k", 32))})
	if err != nil {
		t.Fatal(err)
	}
	acc := access.NewService(st.Access(), clock, bus)
	fs := files.NewService(st.Files(), blobs, clock)
	cat := catalog.NewService(st.Catalog(), testkit.Markdown{}, clock)
	perms := permission.NewService(permission.Deps{Store: st.Permission(), Artifacts: library.Artifacts{Store: st.Library()},
		Clock: clock, Publisher: bus})
	lib := library.NewService(library.Deps{Store: st.Library(), Files: fs, Templates: cat, Renderer: testkit.Markdown{},
		Clock: clock, Publisher: bus, BaseURL: "http://x", Permissions: perms, Sessions: acc})
	if err := acc.Setup(ctx, "correct horse battery"); err != nil && !kernel.Is(err, kernel.KindConflict) {
		t.Fatal(err)
	}
	g, _, err := access.NewSignin(access.SigninDeps{Store: st.Access(), Clock: clock, Pub: bus}).
		PasswordLogin(ctx, access.Client{}, "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	owner, err := acc.Authenticate(ctx, g.Token)
	if err != nil {
		t.Fatal(err)
	}
	start, err := acc.PairStart(ctx, "vm-1", access.PairOrigin{Private: true, Addr: "192.168.1.20"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := acc.PairApprove(ctx, owner.Owner, start.Code, "vm-1"); err != nil {
		t.Fatal(err)
	}
	poll, err := acc.PairPoll(ctx, start.PairID, start.Secret)
	if err != nil {
		t.Fatal(err)
	}
	m, _ := acc.Authenticate(ctx, poll.MachineKey)
	key, err := acc.MintSessionKey(ctx, m, access.SessionKeyInput{Agent: "claude-code", AgentSessionID: "s-" + title})
	if err != nil {
		t.Fatal(err)
	}
	p, _ := acc.Authenticate(ctx, key.SessionKey)
	a := library.Actor{Owner: p.Owner, SessionID: p.SessionID, MachineID: p.MachineID, MachineName: p.MachineName, Agent: p.Agent}
	page := []byte("<p>" + title + "</p>")
	sum := sha256.Sum256(page)
	ref := media.FileRef{SHA256: hex.EncodeToString(sum[:]), Size: int64(len(page)), Type: media.TypeHTML, Name: "page.html"}
	out, err := lib.AgentPrepareUpload(ctx, a, []media.FileRef{ref})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Uploads) != 1 {
		t.Fatalf("upload for %s: %+v", ref.SHA256[:8], out)
	}
	putBlob(t, blobs, out.Uploads[0], page)
	show, err := lib.Show(ctx, a, library.ShowInput{Title: title, RetryID: "r-" + title, Attachments: []library.AttachmentInput{{File: &ref}}})
	if err != nil {
		t.Fatal(err)
	}
	q, err := lib.Ask(ctx, a, library.AskInput{PostID: show.PostID, Text: "Ship it?", Choices: []string{"yes", "no"}, RetryID: "q-" + title})
	if err != nil {
		t.Fatal(err)
	}
	seedOwnerWork(t, lib, owner.Owner, q.QuestionID, ref, title)
	if err := lib.Star(ctx, owner.Owner, show.ThreadID); err != nil {
		t.Fatal(err)
	}
	seedAccess(t, st, acc, m, a, show.ThreadID)
	seedReceived(t, st, owner.Owner, title)
}

// seedReceived adds a copy somebody sent the owner, who accepted it.
func seedReceived(t *testing.T, st stores, owner kernel.OwnerID, title string) {
	t.Helper()
	now := kernel.SystemClock{}.Now()
	c := &sharing.Copy{ID: "c_" + title, Owner: "o_sender", Slug: "slug-" + title, Audience: sharingdomain.AudiencePerson,
		Content: sharing.CopyContent{Title: "Sent " + title, Version: 1}, CreatedAt: now, UpdatedAt: now}
	if err := errors.Join(st.Sharing().CreateCopy(ctx, c),
		st.Sharing().CreateRecipient(ctx, sharingdomain.NewRecipient(c.ID, owner, sharingdomain.Accept, false, now))); err != nil {
		t.Fatal(err)
	}
}

// seedOwnerWork adds the owner's own work: an upload attached to the
// answer to question (a grant from a reply), a canvas draft, and a deleted
// upload.
func seedOwnerWork(t *testing.T, lib *library.Service, owner kernel.OwnerID, question string, ref media.FileRef, title string) {
	t.Helper()
	up, err := lib.Upload(ctx, owner, library.UploadArtifactInput{Title: "Brand " + title, Files: []media.FileRef{ref}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.SaveDraft(ctx, owner, library.DraftInput{Title: "Notes " + title, Body: "draft", Files: []media.FileRef{ref}}); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Answer(ctx, owner, question, library.AnswerInput{Choice: "yes", Text: "go", Artifacts: []string{up.ArtifactID}}); err != nil {
		t.Fatal(err)
	}
	gone, err := lib.Upload(ctx, owner, library.UploadArtifactInput{Title: "Old " + title, Files: []media.FileRef{ref}})
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.Delete(ctx, owner, gone.ArtifactID); err != nil {
		t.Fatal(err)
	}
}

// seedAccess fills every permission table: the level, an artifact's rule, a
// grant, a request answered with a mute, and the request lock.
func seedAccess(t *testing.T, st stores, acc *access.Service, m *accessdomain.Principal, a library.Actor, thread string) {
	t.Helper()
	clock, bus := kernel.SystemClock{}, eventlog.NewBus(0)
	perms := permission.NewService(permission.Deps{Store: st.Permission(), Artifacts: library.Artifacts{Store: st.Library()},
		Clock: clock, Publisher: bus})
	if _, err := perms.SetLevel(ctx, a.Owner, permissiondomain.LevelOwnWork); err != nil {
		t.Fatal(err)
	}
	if err := perms.SetArtifactAccess(ctx, a.Owner, thread, permission.ArtifactAccessInput{Rule: permissiondomain.RuleMachine, MachineID: a.MachineID}); err != nil {
		t.Fatal(err)
	}
	if _, err := perms.AddGrant(ctx, a.Owner, permission.GrantInput{ArtifactID: thread, Scope: permissiondomain.ScopeSession, SubjectID: a.SessionID}); err != nil {
		t.Fatal(err)
	}
	other, err := acc.MintSessionKey(ctx, m, access.SessionKeyInput{Agent: "codex", AgentSessionID: "other-" + thread})
	if err != nil {
		t.Fatal(err)
	}
	v := permissiondomain.Viewer{Owner: a.Owner, MachineID: a.MachineID, SessionID: other.SessionID}
	// This machine can read the seeded thread already, but not edit it.
	target, err := st.Library().GetThread(ctx, a.Owner, thread)
	if err != nil {
		t.Fatal(err)
	}
	out, err := perms.Request(ctx, v, target.Artifact(), "to check", true)
	if err != nil {
		t.Fatal(err)
	}
	if err := perms.DecideRequest(ctx, a.Owner, out.RequestID, permissiondomain.DecisionDenyMuteSession); err != nil {
		t.Fatal(err)
	}
}

// findable checks the library's search index and stars in a store: each
// title is found, starred, by its first letters.
func findable(t *testing.T, st stores, titles ...string) {
	t.Helper()
	o, err := st.Access().GetOwner(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, title := range titles {
		f := library.Filter{Words: library.SearchWords(title[:4]), Starred: true}
		rows, err := st.Library().LibraryPage(ctx, o.ID, library.PageQuery{Filter: f, Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != 1 || rows[0].Title != title || !rows[0].Starred {
			t.Fatalf("searching %q finds %+v", title[:4], rows)
		}
		sent := library.Filter{Words: library.SearchWords("sent " + title)}
		rows, err = st.Library().LibraryPage(ctx, o.ID, library.PageQuery{Filter: sent, Limit: 10})
		if err != nil || len(rows) != 1 || rows[0].Title != "Sent "+title {
			t.Fatalf("searching the copy sent to the owner finds %+v: %v", rows, err)
		}
	}
}

// putBlob sends b to a signed upload link through the disk handler, the
// way the CLI does, so the stored blob carries its upload proof.
func putBlob(t *testing.T, blobs *diskblob.Store, up files.Upload, b []byte) {
	t.Helper()
	req := httptest.NewRequest(up.Method, up.URL, bytes.NewReader(b))
	for k, v := range up.Headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	blobs.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("upload PUT = %d %s", rec.Code, rec.Body.String())
	}
}

// dump is every row of every table, as text, sorted.
func dump(t *testing.T, db *sql.DB, eng string) map[string][]string {
	t.Helper()
	// A contentless full-text table can't be read back; its shadow tables,
	// which hold the whole index, are compared instead.
	q := `SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' AND sql NOT LIKE 'CREATE VIRTUAL TABLE%'`
	if eng == "postgres" {
		q = `SELECT tablename FROM pg_tables WHERE schemaname = current_schema()`
	}
	var tables []string
	rows, err := db.Query(q)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, n)
	}
	rows.Close()
	out := map[string][]string{}
	for _, tb := range tables {
		out[tb] = tableRows(t, db, tb)
	}
	return out
}

func tableRows(t *testing.T, db *sql.DB, table string) []string {
	rows, err := db.Query(`SELECT * FROM ` + table) //nolint:gosec // table names come from the catalog
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	cols, _ := rows.Columns()
	var out []string
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			t.Fatal(err)
		}
		out = append(out, fmt.Sprint(vals...))
	}
	slices.Sort(out)
	return out
}

func listFiles(t *testing.T, dir string) []string {
	var out []string
	root := os.DirFS(dir)
	err := fs.WalkDir(root, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(root, p)
		out = append(out, p+"="+string(b))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestRestoreDrill: data in, backup of the running store, restore into a
// fresh store, everything the same, and the restored store keeps working.
func TestRestoreDrill(t *testing.T) {
	for _, eng := range engines() {
		t.Run(eng.name, func(t *testing.T) {
			src, dst := eng.fresh(t), eng.fresh(t)
			st := eng.open(t, src)
			release, err := st.ClaimWriter(ctx) // a live server holds the claim
			if err != nil {
				t.Fatal(err)
			}
			seed(t, st, src.BlobDir, "first")
			out := filepath.Join(t.TempDir(), "cadenza.backup.tar.gz")
			m, err := backup.Create(ctx, src, out, "0.9.0")
			if err != nil {
				t.Fatal(err)
			}
			if m.Engine != eng.name || m.SchemaVersion == 0 || m.Files != 1 || m.Storage != backup.StorageDisk {
				t.Fatalf("manifest %+v", m)
			}
			if _, err := backup.Restore(ctx, src, out, true); !strings.Contains(fmt.Sprint(err), "only one may run") {
				t.Fatalf("restore over a running server must refuse: %v", err)
			}
			if _, err := backup.Restore(ctx, dst, out, false); err != nil {
				t.Fatal(err)
			}
			if err := errors.Join(release(), st.Close()); err != nil {
				t.Fatal(err)
			}
			same(t, eng, src, dst)
			// New rows get new numbers after a restore.
			restored := eng.open(t, dst)
			seed(t, restored, dst.BlobDir, "second")
			findable(t, restored, "first", "second")
			if err := restored.Close(); err != nil {
				t.Fatal(err)
			}
			keptAside(t, eng, dst, out)
		})
	}
}

// A backup taken while older artifacts are still read for search: the restored
// server goes on with those that are left.
func TestRestoreGoesOnReadingForSearch(t *testing.T) {
	for _, eng := range engines() {
		t.Run(eng.name, func(t *testing.T) {
			src, dst := eng.fresh(t), eng.fresh(t)
			st := eng.open(t, src)
			seed(t, st, src.BlobDir, "first")
			db, err := sql.Open(map[string]string{"sqlite": "sqlite", "postgres": "pgx"}[eng.name], strings.Replace(src.Database, "sqlite:", "file:", 1))
			if err != nil {
				t.Fatal(err)
			}
			readOnlyOne(t, db, map[string]sqlstore.Dialect{"sqlite": sqlstore.SQLite, "postgres": sqlstore.Postgres}[eng.name])
			out := filepath.Join(t.TempDir(), "cadenza.backup.tar.gz")
			if err := errors.Join(db.Close(), st.Close()); err != nil {
				t.Fatal(err)
			}
			if _, err := backup.Create(ctx, src, out, "0.9.0"); err != nil {
				t.Fatal(err)
			}
			if _, err := backup.Restore(ctx, dst, out, false); err != nil {
				t.Fatal(err)
			}
			restored := eng.open(t, dst)
			defer restored.Close()
			asks := func() int { // the question's text, "Ship it?"
				t.Helper()
				o, err := restored.Access().GetOwner(ctx)
				if err != nil {
					t.Fatal(err)
				}
				rows, err := restored.Library().LibraryPage(ctx, o.ID, library.PageQuery{Filter: library.Filter{Words: library.SearchWords("ship")}, Limit: 10})
				if err != nil {
					t.Fatal(err)
				}
				return len(rows)
			}
			if n := asks(); n != 0 {
				t.Fatalf("before it is read the search finds %d", n)
			}
			if err := restored.SearchFill().CatchUp(ctx, slog.New(slog.DiscardHandler)); err != nil {
				t.Fatal(err)
			}
			if n := asks(); n != 1 {
				t.Fatalf("after it is read the search finds %d", n)
			}
		})
	}
}

// readOnlyOne leaves the database as a stop in the middle of the fill does:
// only the artifact changed last is read, the owner's upload.
func readOnlyOne(t *testing.T, db *sql.DB, d sqlstore.Dialect) {
	t.Helper()
	stmts := []string{`DELETE FROM search_parts`, `DELETE FROM search_read`,
		`UPDATE threads SET updated_at = updated_at + 1000 WHERE title = 'Brand first'`}
	if d == sqlstore.SQLite {
		stmts = append(stmts, `INSERT INTO threads_search (threads_search) VALUES ('delete-all')`,
			`INSERT INTO threads_search (rowid, words) SELECT doc, words FROM search_docs`)
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	stopped, n := errors.New("the server stopped"), 0
	fill := sqlstore.NewSearchFill(d, 0, db, func(ctx context.Context, fn func(sqlstore.Execer) error) error {
		if n++; n > 1 {
			return stopped
		}
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if err := fn(tx); err != nil {
			return errors.Join(err, tx.Rollback())
		}
		return tx.Commit()
	})
	if err := fill.CatchUp(ctx, slog.New(slog.DiscardHandler)); !errors.Is(err, stopped) {
		t.Fatalf("the fill ended with %v, want it stopped", err)
	}
}

// keptAside restores again with --force and checks that the replaced
// database was kept aside, not dropped.
func keptAside(t *testing.T, eng engine, dst backup.Target, out string) {
	t.Helper()
	if _, err := backup.Restore(ctx, dst, out, true); err != nil {
		t.Fatal(err)
	}
	q := `SELECT COUNT(*) FROM pg_tables WHERE schemaname = '` + postgres.BeforeRestoreSchema + `'`
	if eng.name == "sqlite" {
		q = `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table'`
		db, err := sql.Open("sqlite", "file:"+strings.TrimPrefix(dst.Database, "sqlite:")+sqlite.BeforeRestoreSuffix+"?mode=ro")
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		var n int
		if err := db.QueryRow(q).Scan(&n); err != nil || n == 0 {
			t.Fatalf("the replaced database was not kept: %d %v", n, err)
		}
		return
	}
	var n int
	if err := eng.raw(t, dst).QueryRow(q).Scan(&n); err != nil || n == 0 {
		t.Fatalf("the replaced tables were not kept: %d %v", n, err)
	}
}

// same fails unless src and dst hold the same rows and the same files.
func same(t *testing.T, eng engine, src, dst backup.Target) {
	t.Helper()
	want, got := dump(t, eng.raw(t, src), eng.name), dump(t, eng.raw(t, dst), eng.name)
	for table, rows := range want {
		if !slices.Equal(rows, got[table]) {
			t.Errorf("table %s differs:\n src %v\n dst %v", table, rows, got[table])
		}
	}
	if len(got) != len(want) || len(want["events"]) == 0 || len(want["drafts"]) == 0 || len(want["deleted_artifacts"]) == 0 {
		t.Fatalf("tables: %d vs %d", len(got), len(want))
	}
	if a, b := listFiles(t, filepath.Join(src.BlobDir, "sha256")), listFiles(t, filepath.Join(dst.BlobDir, "sha256")); !slices.Equal(a, b) || len(a) != 1 {
		t.Fatalf("files: %v vs %v", a, b)
	}
}

func TestRestoreRefusals(t *testing.T) {
	eng := sqliteEngine()
	src := eng.fresh(t)
	st := eng.open(t, src)
	seed(t, st, src.BlobDir, "only")
	st.Close()
	out := filepath.Join(t.TempDir(), "b.tar.gz")
	if _, err := backup.Create(ctx, src, out, "0.9.0"); err != nil {
		t.Fatal(err)
	}
	if _, err := backup.Create(ctx, src, out, "0.9.0"); err == nil {
		t.Fatal("an existing backup file must not be overwritten")
	}
	t.Run("not empty", func(t *testing.T) {
		if _, err := backup.Restore(ctx, src, out, false); !kernel.Is(err, kernel.KindConflict) {
			t.Fatalf("%v", err)
		}
		if _, err := backup.Restore(ctx, src, out, true); err != nil {
			t.Fatalf("--force: %v", err)
		}
	})
	t.Run("damaged", func(t *testing.T) {
		b, _ := os.ReadFile(out)
		bad := filepath.Join(t.TempDir(), "bad.tar.gz")
		if err := os.WriteFile(bad, b[:len(b)/2], 0o600); err != nil { //nolint:gosec // a test file in a temp folder
			t.Fatal(err)
		}
		if _, err := backup.Restore(ctx, eng.fresh(t), bad, false); err == nil {
			t.Fatal("a cut-off backup must fail")
		}
	})
	t.Run("files into s3", func(t *testing.T) {
		tg := eng.fresh(t)
		tg.BlobDir = ""
		if _, err := backup.Restore(ctx, tg, out, false); !kernel.Is(err, kernel.KindInvalid) {
			t.Fatalf("%v", err)
		}
	})
	t.Run("other engine", func(t *testing.T) {
		tg := eng.fresh(t)
		tg.Database = "postgres://nowhere/x"
		if _, err := backup.Restore(ctx, tg, out, false); !kernel.Is(err, kernel.KindInvalid) {
			t.Fatalf("%v", err)
		}
	})
}

// Rows come with their thread counts; the count triggers must not add the
// posts again, whatever order the tables load in.
func TestPostgresRestoreKeepsTheCounts(t *testing.T) {
	admin := os.Getenv("CADENZA_TEST_POSTGRES")
	if admin == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	eng := postgresEngine(admin)
	src, dst := eng.fresh(t), eng.fresh(t)
	st := eng.open(t, src)
	seed(t, st, src.BlobDir, "counted")
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	// Restoring the migration's initial clock instead of the saved one
	// would put later name changes before already queued mentions.
	if _, err := eng.raw(t, src).Exec(`UPDATE mention_clock SET seq = 42 WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	v, tables, _, err := postgres.Snapshot(ctx, src.Database, dir)
	if err != nil {
		t.Fatal(err)
	}
	// Threads first, so every post and question insert finds its thread.
	slices.SortStableFunc(tables, func(a, b string) int {
		return boolInt(b == "threads") - boolInt(a == "threads")
	})
	if _, err := postgres.Restore(ctx, dst.Database, postgres.RestoreInput{Dir: dir, Tables: tables, SchemaVersion: v}); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"threads", "mention_clock"} {
		want, got := tableRows(t, eng.raw(t, src), table), tableRows(t, eng.raw(t, dst), table)
		if !slices.Equal(want, got) {
			t.Fatalf("%s differ after restore:\n src %v\n dst %v", table, want, got)
		}
	}
	var posts int
	if err := eng.raw(t, dst).QueryRow(`SELECT post_count FROM threads`).Scan(&posts); err != nil || posts != 1 {
		t.Fatalf("post_count %d %v", posts, err)
	}
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
