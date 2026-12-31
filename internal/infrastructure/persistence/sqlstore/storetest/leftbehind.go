package storetest

// What a change on its way stored for an account after its deletion goes, with
// its files on disk and in S3, and nothing else does.

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/blob/diskblob"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/blob/s3"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func leftBehindTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"LeftBehindOnDisk":   func(t *testing.T, s Store) { testLeftBehind(t, s, newDiskBytes(t)) },
		"LeftBehindInS3":     func(t *testing.T, s Store) { testLeftBehind(t, s, newS3Bytes(t)) },
		"LeftBehindNothing":  testNothingLeftBehind,
		"LeftBehindIsNeeded": testLeftBehindIsNeeded,
		"LeftBehindGoesOn":   testLeftBehindGoesOn,
		"LeftBehindSettings": testLeftBehindSettings,
		"LeftBehindTurns":    testLeftBehindTurns,
		"LeftBehindCursors":  testLeftBehindCursors,
	}
}

// keptBytes is real file storage a test looks into.
type keptBytes struct {
	files.BlobStore
	put func(sha string)
	has func(sha string) bool
}

func newDiskBytes(t *testing.T) keptBytes {
	t.Helper()
	dir := t.TempDir()
	st, err := diskblob.New(diskblob.Config{Dir: dir, BaseURL: "http://example.test", Secret: make([]byte, 32)})
	must(t, err)
	return keptBytes{st, func(sha string) { diskFolder(dir).put(t, media.ObjectKey(sha), 9, t0) }, func(sha string) bool {
		_, err := os.Stat(filepath.Join(dir, "sha256", sha[:2], sha[2:]))
		return err == nil
	}}
}

func newS3Bytes(t *testing.T) keptBytes {
	t.Helper()
	f := &lateS3{objects: map[string][]byte{}, proofs: map[string]string{}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	st, err := s3.New(s3.Config{Endpoint: srv.URL, Region: "us-east-1", Bucket: "b", AccessKey: "a", SecretKey: "s"})
	must(t, err)
	key := func(sha string) string { return "/b/" + media.ObjectKey(sha) }
	return keptBytes{st, func(sha string) { f.objects[key(sha)] = make([]byte, 9) }, func(sha string) bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		_, ok := f.objects[key(sha)]
		return ok
	}}
}

// leaveBehind fills an account, deletes it and stores its rows once more, as
// changes on their way did. more adds to it before.
func leaveBehind(t *testing.T, s Store, more func()) {
	t.Helper()
	fillAccount(t, s)
	more()
	rows := tablesOf(export(t, s, owner))
	del := deletion
	del.Log = account.Action{ID: "al_1", At: t0, Actor: owner, Action: "delete-self", Target: string(owner)}
	_, err := s.Archive().DeleteAccount(ctx, del)
	must(t, err)
	if n := ownRows(t, s); n != 0 {
		t.Fatalf("the deletion left %d rows", n)
	}
	must(t, s.Archive().ImportRows(ctx, owner, nil, rows))
	must(t, s.Settings().SetSetting(ctx, "file_origin:"+string(owner)+":t_1", fileOrigin))
}

const neighbour = kernel.OwnerID("o_2")

func record(who kernel.OwnerID, ref media.FileRef) *files.Record {
	return &files.Record{Owner: who, SHA256: ref.SHA256, Size: ref.Size, Type: media.TypePNG, Name: "x.png", CreatedAt: t0}
}

// fillNeighbour gives another account a note, a setting and the files.
func fillNeighbour(t *testing.T, s Store, has, names media.FileRef) {
	t.Helper()
	haveAccount(s, neighbour)
	must(t, s.Files().SaveFile(ctx, record(neighbour, has)))
	must(t, s.Library().CreateDraft(ctx, &library.Draft{ID: "d_2", Owner: neighbour, Title: "Mine", Body: "![x](cadenza-file:" + names.SHA256 + ")",
		CreatedAt: t0, UpdatedAt: t0}))
	must(t, s.Settings().SetSetting(ctx, "file_origin:"+string(neighbour)+":t_2", fileOrigin))
}

func testLeftBehind(t *testing.T, s Store, bytes keptBytes) {
	own, shared, named := picture("own"), picture("shared"), picture("named elsewhere")
	for _, ref := range []media.FileRef{own, shared, named} {
		bytes.put(ref.SHA256)
	}
	leaveBehind(t, s, func() {
		for _, ref := range []media.FileRef{own, shared, named} {
			must(t, s.Files().SaveFile(ctx, record(owner, ref)))
		}
	})
	fillNeighbour(t, s, shared, named)
	left, others := ownRows(t, s), export(t, s, neighbour)

	res, err := s.LeftBehind().Run(ctx)
	must(t, err)
	// Machines go when the server starts; an import only makes revoked sessions.
	for table, rows := range export(t, s, owner) {
		if left -= len(rows); table != "machines" && table != "agent_sessions" {
			t.Errorf("%s still has %d rows", table, len(rows))
		}
	}
	if res.Accounts != 1 || res.Kept != 0 || res.Files != 4 || res.Rows < left {
		t.Errorf("deleted %+v, want one account's %d rows, a setting among them, and 4 files", res, left)
	}
	_, err = s.Settings().GetSetting(ctx, "file_origin:"+string(owner)+":t_1")
	wantNotFound(t, err)
	clock := kernel.NewFakeClock(t0)
	f := files.NewService(s.Files(), bytes, clock)
	f.UseDropper(files.NewDropper(s.Files(), bytes))
	lib := (&fileWorld{s: s, clock: clock}).library(f)
	_, err = lib.Sweep(ctx)
	must(t, err)
	for name, want := range map[string]struct {
		ref  media.FileRef
		kept bool
	}{"its own": {own, false}, "another account's too": {shared, true}, "named by another account": {named, true}} {
		if bytes.has(want.ref.SHA256) != want.kept {
			t.Errorf("the bytes of the file that is %s: kept %v, want %v", name, !want.kept, want.kept)
		}
	}
	if got := export(t, s, neighbour); !reflect.DeepEqual(got, others) {
		t.Errorf("the other account changed:\n%v\nwas\n%v", got, others)
	}
	if v, err := s.Settings().GetSetting(ctx, "file_origin:"+string(neighbour)+":t_2"); err != nil || v != fileOrigin {
		t.Errorf("the other account's setting is %q, %v", v, err)
	}
	wantNothingLeft(t, s)
}

func wantNothingLeft(t *testing.T, s Store) {
	t.Helper()
	for range 2 {
		if res, err := s.LeftBehind().Run(ctx); err != nil || res != (sqlstore.LeftBehindResult{}) {
			t.Errorf("a run with nothing to delete: %+v, %v", res, err)
		}
	}
}

// Accounts that are there keep everything, also suspended, also the owner of a
// server set up before accounts, and also when the log names them.
func testNothingLeftBehind(t *testing.T, s Store) {
	fillAccount(t, s)
	fillNeighbour(t, s, picture("a"), picture("b"))
	const early, unlogged = kernel.OwnerID("o_early"), kernel.OwnerID("o_unlogged")
	must(t, s.Access().CreateOwner(ctx, ownerRecord(string(early))))
	for _, who := range []kernel.OwnerID{early, unlogged} {
		must(t, s.Library().CreateDraft(ctx, &library.Draft{ID: "d_" + string(who), Owner: who, Title: "Plan", Body: "x", CreatedAt: t0, UpdatedAt: t0}))
	}
	must(t, s.Account().InTx(ctx, func(r account.Repo) error {
		if _, err := r.SetSuspended(ctx, neighbour, &t0); err != nil {
			return err
		}
		for i, who := range []kernel.OwnerID{owner, neighbour, early} {
			a := &account.Action{ID: "al_" + string(rune('a'+i)), At: t0, Actor: owner, Action: "delete", Target: string(who)}
			if err := r.AddAction(ctx, a); err != nil {
				return err
			}
		}
		return r.AddAction(ctx, &account.Action{ID: "al_x", At: t0, Actor: owner, Action: "suspend", Target: string(unlogged)})
	}))
	all := []kernel.OwnerID{owner, neighbour, early, unlogged}
	before := map[kernel.OwnerID]any{}
	for _, who := range all {
		before[who] = export(t, s, who)
	}
	wantNothingLeft(t, s)
	for _, who := range all {
		if got := export(t, s, who); !reflect.DeepEqual(any(got), before[who]) {
			t.Errorf("%s changed:\n%v\nwas\n%v", who, got, before[who])
		}
	}
	pending, err := s.Library().PendingFiles(ctx, "", 10)
	if must(t, err); len(pending) != 0 {
		t.Errorf("files marked for deletion: %v", pending)
	}
}

// What another account shares, or an open link or page shows, stays whole.
func testLeftBehindIsNeeded(t *testing.T, s Store) {
	leaveBehind(t, s, func() {})
	var id string
	for _, row := range export(t, s, owner)["threads"] {
		id, _ = row["id"].(string)
	}
	haveAccount(s, neighbour)
	before := ownRows(t, s)
	run := func(what string, kept int) {
		t.Helper()
		res, err := s.LeftBehind().Run(ctx)
		if must(t, err); res.Accounts != 1 || res.Kept != kept || kept == 1 && (res.Rows != 0 || ownRows(t, s) != before) {
			t.Errorf("%s: %+v, %d of %d rows are left", what, res, ownRows(t, s), before)
		}
	}
	r := s.Sharing()
	person := sharing.SharePerson{Owner: owner, ArtifactID: id, Person: neighbour, Role: librarydomain.RoleView, State: sharingdomain.ShareAccepted, CreatedAt: t0}
	must(t, r.PutSharePerson(ctx, person))
	run("shared with somebody", 1)
	gone := account.Deletion{Owner: neighbour, Role: account.RoleMember, Actor: neighbour,
		Log: account.Action{ID: "al_2", At: t0, Actor: neighbour, Action: "suspend", Target: string(neighbour)}}
	_, err := s.Archive().DeleteAccount(ctx, gone)
	must(t, err)

	link := &sharingdomain.ShareLink{ID: "sl_1", Owner: owner, ArtifactID: id, Role: librarydomain.RoleView, TokenHash: "h", Sealed: "s", CreatedAt: t0}
	must(t, r.CreateShareLink(ctx, link))
	run("open by a link", 1)
	link.DeletedAt = t0
	must(t, r.UpdateShareLink(ctx, link))

	c := &sharing.Copy{ID: "c_1", Owner: owner, Slug: "plan", Audience: sharingdomain.AudiencePublic, CreatedAt: t0, UpdatedAt: t0}
	must(t, r.CreateCopy(ctx, c))
	run("a public page", 1)
	must(t, r.RemoveCopy(ctx, c.ID, t0))
	run("nothing of it is open", 0)
	if n := len(export(t, s, owner)["threads"]); n != 0 {
		t.Errorf("%d artifacts are left", n)
	}
}

// logDeleted notes in the admin log that these accounts were deleted, in order.
func logDeleted(t *testing.T, s Store, ids ...kernel.OwnerID) {
	t.Helper()
	must(t, s.Account().InTx(ctx, func(r account.Repo) error {
		for _, id := range ids {
			if err := r.AddAction(ctx, &account.Action{ID: "al_" + string(id), At: t0, Actor: "o_admin", Action: "delete", Target: string(id)}); err != nil {
				return err
			}
		}
		return nil
	}))
}

func openLink(t *testing.T, s Store, who kernel.OwnerID) {
	t.Helper()
	id := string(who)
	must(t, s.Sharing().CreateShareLink(ctx, &sharingdomain.ShareLink{ID: "sl_" + id, Owner: who, ArtifactID: "t_" + id, Role: librarydomain.RoleView,
		TokenHash: "h_" + id, Sealed: "s", CreatedAt: t0}))
}

// Accounts that stay use up a run's steps; the next run goes on behind them,
// and an account counts in the run that worked through it.
func testLeftBehindGoesOn(t *testing.T, s Store) {
	logDeleted(t, s, "o_a", "o_b", "o_c")
	openLink(t, s, "o_a")
	openLink(t, s, "o_b")
	must(t, s.Files().SaveFile(ctx, record("o_c", picture("left"))))
	l := s.LeftBehind()
	l.Limits = sqlstore.LeftBehindLimits{Lines: 500, Rows: 2, Steps: 2}
	for i, want := range []sqlstore.LeftBehindResult{
		{Accounts: 2, Kept: 2},
		{Accounts: 1, Rows: 1, Files: 1},
		{Accounts: 2, Kept: 2}, // from the start again
	} {
		if res, err := l.Run(ctx); err != nil || res != want {
			t.Errorf("run %d: %+v, %v; want %+v", i+1, res, err, want)
		}
	}
}

// Settings go within a run's limits and are counted, also behind those of an
// account that stays; an id that only starts the same is another account.
func testLeftBehindSettings(t *testing.T, s Store) {
	logDeleted(t, s, "o_a", "o_b", "o_c")
	openLink(t, s, "o_a")
	haveAccount(s, "o_bb")
	st := s.Settings()
	keep := []string{"handle_secret_like", "file_origin:o_bb:t_1", "file_origin:o_unlogged:t_1"}
	for i := range 5 {
		keep = append(keep, "file_origin:o_a:t_"+strconv.Itoa(i))
	}
	for _, key := range keep {
		must(t, st.SetSetting(ctx, key, "x"))
	}
	for i := range 7 {
		must(t, st.SetSetting(ctx, "file_origin:o_b:t_"+strconv.Itoa(i), "x"))
	}
	must(t, st.SetSetting(ctx, "file_sender_name:o_c", "x"))
	l := s.LeftBehind()
	l.Limits = sqlstore.LeftBehindLimits{Lines: 500, Rows: 2, Steps: 2}
	deleted := 0
	for range 12 {
		res, err := l.Run(ctx)
		if must(t, err); res.Rows > 4 {
			t.Errorf("a run deleted %+v, want 4 rows at the most", res)
		}
		deleted += res.Rows
	}
	if deleted != 8 {
		t.Errorf("the runs say they deleted %d settings, want 8", deleted)
	}
	for _, key := range keep {
		if _, err := st.GetSetting(ctx, key); err != nil {
			t.Errorf("%s is gone: %v", key, err)
		}
	}
	for _, key := range []string{"file_origin:o_b:t_0", "file_origin:o_b:t_6", "file_sender_name:o_c"} {
		_, err := st.GetSetting(ctx, key)
		wantNotFound(t, err)
	}
}

// Accounts that stay can take every step of a run: settings get one in the next.
func testLeftBehindTurns(t *testing.T, s Store) {
	logDeleted(t, s, "o_a", "o_b")
	openLink(t, s, "o_a")
	must(t, s.Settings().SetSetting(ctx, "file_sender_name:o_b", "x"))
	l := s.LeftBehind()
	l.Limits = sqlstore.LeftBehindLimits{Lines: 500, Rows: 500, Steps: 1}
	for range 2 {
		_, err := l.Run(ctx)
		must(t, err)
	}
	_, err := s.Settings().GetSetting(ctx, "file_sender_name:o_b")
	wantNotFound(t, err)
}
