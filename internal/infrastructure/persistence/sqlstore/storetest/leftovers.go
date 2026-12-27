package storetest

// The report of stored files nothing uses, on each engine and each kind of
// storage: a file in use is never on it, whatever index misses the use and
// however the use is spelled, and making it changes nothing.

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Leftovers runs the tests of the report. open returns an empty store and
// the engine's way to read its file traces beside it, as the command does.
func Leftovers(t *testing.T, open func(t *testing.T) (Store, files.ReadTraces)) {
	tests := map[string]func(*testing.T, *leftoverWorld){
		"InUseIsNeverListed":  testLeftoversKeepUsed,
		"UnusedIsListed":      testLeftoversListUnused,
		"NewIsNotListed":      testLeftoversWait,
		"UsedWhileListing":    testLeftoversUseMeanwhile,
		"AboutToBeDeleted":    testLeftoversAtRisk,
		"NothingChanges":      testLeftoversChangeNothing,
		"UnreadableIsNoProof": testLeftoversFailClosed,
	}
	for name, fn := range tests {
		t.Run(name, func(t *testing.T) {
			eachStorage(t, func(t *testing.T, empty func() leftoverStorage) {
				s, read := open(t)
				fn(t, &leftoverWorld{fileWorld: newFileWorld(s), read: read, empty: empty})
			})
		})
	}
	t.Run("SpareCopies", func(t *testing.T) {
		s, read := open(t)
		testLeftoversStaged(t, &leftoverWorld{fileWorld: newFileWorld(s), read: read})
	})
}

type leftoverWorld struct {
	*fileWorld
	read  files.ReadTraces
	empty func() leftoverStorage
}

// storage is a new storage with the bytes the world's uploads stored.
func (w *leftoverWorld) storage(t *testing.T) leftoverStorage {
	t.Helper()
	st := w.empty()
	for sha, size := range w.blobs.objs {
		st.put(t, media.ObjectKey(sha), size, w.blobs.written[sha])
	}
	return st
}

func (w *leftoverWorld) report(t *testing.T) files.LeftoverReport {
	t.Helper()
	rep, err := files.Leftovers(ctx, w.storage(t), w.read, w.clock.Now())
	must(t, err)
	return rep
}

// listed are the report's lines as "reason name", for the named files.
func listed(rep files.LeftoverReport, names map[string]media.FileRef) []string {
	var out []string
	for _, l := range rep.Files {
		name := l.SHA256
		for n, ref := range names {
			if ref.SHA256 == l.SHA256 {
				name = n
			}
		}
		out = append(out, l.Reason+" "+name)
	}
	slices.Sort(out)
	return out
}

// inUse fills the server with files in use, most of them in ways no record
// of uses shows, and returns them by what uses them.
func (w *leftoverWorld) inUse(t *testing.T) map[string]media.FileRef {
	t.Helper()
	used := map[string]media.FileRef{}
	for _, k := range looksUnused(t, w.fileWorld) {
		if k.why != "discarded draft" && k.why != "upload never confirmed" && k.why != "file of another database" {
			used[k.why] = k.ref
		}
	}
	add := func(why string) media.FileRef {
		used[why] = w.stored(t, why)
		return used[why]
	}
	w.artifact(t, add("published"))
	_, err := w.lib.SaveDraft(ctx, owner, library.DraftInput{Title: "Open", Body: "x", Files: []media.FileRef{add("draft")}})
	must(t, err)
	w.canvas(t, add("canvas"), add("draft of a canvas"))
	w.dataOnly(t, "sheet", add("only in a template's data"))
	deleted, _ := w.artifact(t, add("deleted, not purged"))
	must(t, w.lib.Delete(ctx, owner, deleted))
	w.received(t, add("copy held"))
	w.remove(t, w.received(t, add("copy removed, not emptied")))
	n := 0
	for how := range spellings(picture("any")) {
		n++
		w.escapedSheet(t, "t_spelled"+strconv.Itoa(n), spellings(add("spelled: " + how))[how])
	}
	// Another account's content names a file this account has on record.
	rows := sheetExport(add("named by another account"))
	delete(rows, "files")
	must(t, w.s.Archive().ImportRows(ctx, "o_2", nil, tablesOf(rows)))
	// A table that isn't about files at all, in capitals and quoted twice.
	must(t, w.s.Settings().SetSetting(ctx, "note", `kept "`+strings.ToUpper(add("in a setting, in capitals").SHA256)+`"`))
	twice := add("quoted twice")
	must(t, w.s.Settings().SetSetting(ctx, "note2", jsonText(jsonText(map[string]string{"x": `\u00` + hexOf(twice.SHA256[0]) + twice.SHA256[1:]}))))
	// Bytes without a record or an upload, as a restore can leave them.
	bare := picture("named, only in storage")
	w.blobs.objs[bare.SHA256], w.blobs.written[bare.SHA256], used["named, only in storage"] = bare.Size, w.clock.Now(), bare
	must(t, w.s.Settings().SetSetting(ctx, "note3", bare.SHA256))
	return used
}

func testLeftoversKeepUsed(t *testing.T, w *leftoverWorld) {
	used := w.inUse(t)
	if len(used) < 18 {
		t.Fatalf("%d kinds of use, want at least 18", len(used))
	}
	for _, after := range []time.Duration{0, files.LeftoverAge, 400 * 24 * time.Hour} {
		w.clock.Advance(after)
		rep := w.report(t)
		for why, ref := range used {
			for _, l := range rep.Files {
				if l.SHA256 == ref.SHA256 {
					t.Errorf("after %v: a file in use is listed as %q: %s", after, l.Reason, why)
				}
			}
		}
		// Two more are named: the first versions of the artifacts looksUnused and dataOnly add to.
		if rep.KeptNamed != len(used)+2 {
			t.Errorf("after %v: %d files kept as named, want %d", after, rep.KeptNamed, len(used)+2)
		}
	}
}

func testLeftoversListUnused(t *testing.T, w *leftoverWorld) {
	names := map[string]media.FileRef{}
	for _, k := range looksUnused(t, w.fileWorld) {
		names[k.why] = k.ref
	}
	// Bytes nothing knows: no record, no upload.
	lost := picture("lost")
	w.blobs.objs[lost.SHA256], w.blobs.written[lost.SHA256], names["lost"] = lost.Size, w.clock.Now(), lost
	// A record whose bytes are gone.
	hollow := w.stored(t, "hollow")
	delete(w.blobs.objs, hollow.SHA256)
	names["hollow"] = hollow
	// Two accounts with one unused file.
	must(t, w.s.Files().SaveFile(ctx, &files.Record{Owner: "o_2", SHA256: names["discarded draft"].SHA256, Size: 9, Type: media.TypePNG,
		Name: "x.png", CreatedAt: w.clock.Now()}))

	w.clock.Advance(files.LeftoverAge)
	rep := w.report(t)
	want := []string{"bytes lost", "record discarded draft", "record discarded draft", "record hollow",
		"upload file of another database", "upload upload never confirmed"}
	if got := listed(rep, names); !slices.Equal(got, want) {
		t.Fatalf("listed %q, want %q", got, want)
	}
	// Each stored file counts once, the one without bytes not at all.
	if rep.Bytes != 4*9 {
		t.Errorf("bytes %d, want %d", rep.Bytes, 4*9)
	}
	for _, l := range rep.Files {
		if l.SHA256 == hollow.SHA256 && (l.Stored || l.Size != hollow.Size || l.Account != string(owner)) {
			t.Errorf("record without bytes listed as %+v", l)
		}
		if l.Reason == files.LeftoverUpload && l.Account != string(owner) {
			t.Errorf("upload listed without its account: %+v", l)
		}
	}
}

// Nothing is listed while any trace of it is younger than LeftoverAge.
func testLeftoversWait(t *testing.T, w *leftoverWorld) {
	ref := w.stored(t, "dropped")
	d, err := w.lib.SaveDraft(ctx, owner, library.DraftInput{Title: "Plan", Body: "x", Files: []media.FileRef{ref}})
	must(t, err)
	must(t, discarded(w.lib.DiscardDraft(ctx, owner, d.ID, 0)))
	never := w.uploaded(t, "never")
	lost := picture("lost")
	w.blobs.objs[lost.SHA256], w.blobs.written[lost.SHA256] = lost.Size, w.clock.Now()

	w.clock.Advance(files.LeftoverAge - time.Millisecond)
	if rep := w.report(t); len(rep.Files) != 0 || rep.KeptNew != 3 {
		t.Fatalf("a millisecond early: listed %+v, kept as new %d", rep.Files, rep.KeptNew)
	}
	w.clock.Advance(time.Millisecond)
	if rep := w.report(t); len(rep.Files) != 3 {
		t.Fatalf("after the wait: listed %+v, want 3", rep.Files)
	}
	// Each gets a new trace: an upload handed out again, bytes written again.
	_, err = w.files.PrepareUpload(ctx, owner, []media.FileRef{never, lost})
	must(t, err)
	must(t, w.s.Files().RecordUpload(ctx, owner, ref.SHA256, "s_1", w.clock.Now()))
	if rep := w.report(t); len(rep.Files) != 0 {
		t.Fatalf("with new traces: listed %+v", rep.Files)
	}
	// Bytes without a record that an agent posted a moment ago.
	w.clock.Advance(files.LeftoverAge)
	must(t, w.s.Files().RecordUpload(ctx, owner, lost.SHA256, "s_1", w.clock.Now()))
	for _, l := range w.report(t).Files {
		if l.SHA256 == lost.SHA256 {
			t.Errorf("posted a moment ago but listed: %+v", l)
		}
	}
	// Storage that gives no time is no proof of age.
	w.clock.Advance(files.LeftoverAge)
	w.blobs.written[lost.SHA256] = time.Time{}
	rep, err := files.Leftovers(ctx, noTimes{w.storage(t)}, w.read, w.clock.Now())
	must(t, err)
	for _, l := range rep.Files {
		if l.Stored {
			t.Errorf("listed without knowing its age: %+v", l)
		}
	}
}

// noTimes is storage that doesn't say when anything was written.
type noTimes struct{ files.Lister }

func (n noTimes) ListStored(c context.Context, fn func(files.StoredObject) error) error {
	return n.Lister.ListStored(c, func(o files.StoredObject) error {
		o.Modified = time.Time{}
		return fn(o)
	})
}

// thenLister runs then once storage has been listed.
type thenLister struct {
	files.Lister
	then func()
}

func (l thenLister) ListStored(c context.Context, fn func(files.StoredObject) error) error {
	err := l.Lister.ListStored(c, fn)
	l.then()
	return err
}

// A use saved while the report lists storage is seen: the database is read
// after it.
func testLeftoversUseMeanwhile(t *testing.T, w *leftoverWorld) {
	a, b := w.stored(t, "a"), w.stored(t, "b")
	w.clock.Advance(files.LeftoverAge)
	use := func() {
		_, err := w.lib.SaveDraft(ctx, owner, library.DraftInput{Title: "Late", Body: "x", Files: []media.FileRef{a}})
		must(t, err)
	}
	rep, err := files.Leftovers(ctx, thenLister{w.storage(t), use}, w.read, w.clock.Now())
	must(t, err)
	if got := listed(rep, map[string]media.FileRef{"a": a, "b": b}); !slices.Equal(got, []string{"record b"}) {
		t.Fatalf("listed %q, want only b", got)
	}
}

// A file the server is about to delete although content names it is called
// out, and not listed as unused.
func testLeftoversAtRisk(t *testing.T, w *leftoverWorld) {
	var preview media.FileRef
	for _, k := range looksUnused(t, w.fileWorld) {
		if k.why == "preview of an old reply" {
			preview = k.ref
		}
	}
	gone := w.uploaded(t, "gone")
	must(t, w.s.Files().MarkDeletion(ctx, preview.SHA256))
	must(t, w.s.Files().MarkDeletion(ctx, gone.SHA256))
	w.clock.Advance(files.LeftoverAge)
	rep := w.report(t)
	if !slices.Equal(rep.AtRisk, []string{preview.SHA256}) {
		t.Fatalf("at risk %v, want the old reply's preview", rep.AtRisk)
	}
	for _, l := range rep.Files {
		if l.SHA256 == preview.SHA256 || l.SHA256 == gone.SHA256 && !l.Pending {
			t.Errorf("listed %+v", l)
		}
	}
}

func testLeftoversChangeNothing(t *testing.T, w *leftoverWorld) {
	kept := looksUnused(t, w.fileWorld)
	w.clock.Advance(files.LeftoverAge)
	st := w.storage(t)
	list := func() (out []files.StoredObject) {
		must(t, st.ListStored(ctx, func(o files.StoredObject) error {
			out = append(out, o)
			return nil
		}))
		return out
	}
	before, err := w.read(ctx, nil)
	must(t, err)
	objects := list()
	rep, err := files.Leftovers(ctx, st, w.read, w.clock.Now())
	must(t, err)
	if len(rep.Files) == 0 {
		t.Fatal("nothing listed, so nothing shown")
	}
	after, err := w.read(ctx, nil)
	must(t, err)
	if jsonText(before) != jsonText(after) || !slices.Equal(objects, list()) || len(w.blobs.deleted) != 0 {
		t.Fatalf("the report changed something: traces %v → %v, deletes %v", before, after, w.blobs.deleted)
	}
	// Every record, grant and byte is where it was, for the server too.
	w.sweepsKeep(t, kept, library.SweepResult{})
}

type brokenLister struct{ files.Lister }

func (b brokenLister) ListStored(c context.Context, fn func(files.StoredObject) error) error {
	_ = b.Lister.ListStored(c, fn)
	return kernel.Unavailable("storage went away")
}

// A storage or a database that can't be read to the end gives no report.
func testLeftoversFailClosed(t *testing.T, w *leftoverWorld) {
	w.stored(t, "a")
	w.clock.Advance(files.LeftoverAge)
	rep, err := files.Leftovers(ctx, brokenLister{w.storage(t)}, w.read, w.clock.Now())
	if !kernel.Is(err, kernel.KindUnavailable) || len(rep.Files) != 0 {
		t.Fatalf("half a listing gave %+v, %v", rep.Files, err)
	}
	broken := errors.New("database went away")
	rep, err = files.Leftovers(ctx, w.storage(t), func(c context.Context, also []string) (files.Traces, error) {
		got, _ := w.read(c, also)
		return got, broken
	}, w.clock.Now())
	if !errors.Is(err, broken) || len(rep.Files) != 0 {
		t.Fatalf("half a database gave %+v, %v", rep.Files, err)
	}
	if b, ok := w.empty().(*listBucket); ok {
		b.put(t, media.ObjectKey(picture("a").SHA256), 9, t0)
		b.status = 503
		if _, err := files.Leftovers(ctx, b, w.read, w.clock.Now()); !kernel.Is(err, kernel.KindUnavailable) {
			t.Fatalf("a bucket that answers 503 gave %v", err)
		}
	}
}

// Spare copies of uploads, which only S3 has: one goes on the list when no
// upload of any age can still be finished from it. Listing takes pages, and
// keys of another shape are passed over.
func testLeftoversStaged(t *testing.T, w *leftoverWorld) {
	b := newListBucket(t)
	ref := w.uploaded(t, "waiting")
	held := w.blobs.signed[ref.SHA256]
	old := w.clock.Now()
	w.clock.Advance(files.LeftoverAge)
	b.put(t, "staged/"+held, 9, old)
	b.put(t, "staged/u_abcdefghijklmnopqrstuvwxyz", 7, old)
	b.put(t, "staged/u_zyxwvutsrqponmlkjihgfedcba", 5, w.clock.Now())
	b.put(t, "sha256/not-a-hash", 3, old)
	b.put(t, "staged/other/project.txt", 3, old)
	b.put(t, "staged/readme", 3, old)
	b.put(t, "other/"+ref.SHA256, 3, old)
	for i := range 5 {
		b.put(t, media.ObjectKey(picture("lost"+strconv.Itoa(i)).SHA256), 1, old)
	}
	rep, err := files.Leftovers(ctx, b, w.read, w.clock.Now())
	must(t, err)
	var got []string
	for _, l := range rep.Files {
		got = append(got, l.Reason+" "+l.UploadID)
	}
	want := []string{"bytes ", "bytes ", "bytes ", "bytes ", "bytes ", "staged u_abcdefghijklmnopqrstuvwxyz"}
	if !slices.Equal(got, want) || rep.Bytes != 5+7 {
		t.Fatalf("listed %q (%d bytes), want %q (12 bytes)", got, rep.Bytes, want)
	}
	if b.lists < 5 {
		t.Fatalf("%d list requests, want pages", b.lists)
	}
}

// atTable is a database connection that runs then right before a table is read.
type atTable struct {
	sqlstore.Querier
	table string
	then  func()
}

func (q atTable) QueryContext(c context.Context, query string, args ...any) (*sql.Rows, error) {
	if strings.Contains(query, `"`+q.table+`"`) {
		q.then()
	}
	return q.Querier.QueryContext(c, query, args...)
}

// LeftoversSnapshot checks that a use which moves to a table already searched
// while the others are still being searched is seen: all of the database is
// read as it was at one moment. write is the server's connection, snapshot
// how the engine's reader reads.
func LeftoversSnapshot(t *testing.T, write *sql.DB, d sqlstore.Dialect, snapshot func(read func(sqlstore.Querier) error) error) {
	t.Helper()
	sha := picture("moving").SHA256
	exec := func(sql string) {
		t.Helper()
		_, err := write.ExecContext(ctx, sql)
		must(t, err)
	}
	exec(`CREATE TABLE a_first (body TEXT); CREATE TABLE z_last (body TEXT); INSERT INTO z_last VALUES ('` + sha + `')`)
	moved := false
	move := func() {
		moved = true
		tx, err := write.BeginTx(ctx, nil)
		must(t, err)
		for _, sql := range []string{`INSERT INTO a_first SELECT body FROM z_last`, `DELETE FROM z_last`} {
			_, err := tx.ExecContext(ctx, sql)
			must(t, err)
		}
		must(t, tx.Commit())
	}
	var got files.Traces
	must(t, snapshot(func(q sqlstore.Querier) (err error) {
		got, err = sqlstore.FileTraces(ctx, atTable{q, "z_last", move}, d, []string{sha})
		return err
	}))
	if !moved || !got.Named[sha] {
		t.Fatalf("moved while reading: %v; named %v, want the file seen where it was", moved, got.Named)
	}
}
