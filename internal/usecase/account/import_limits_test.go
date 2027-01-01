package account_test

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// withRaw appends an entry whose header declares size bytes whatever it
// holds, as a hand-made ZIP can.
func withRaw(t *testing.T, in []byte, name string, size uint64) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(in), int64(len(in)))
	must(t, err)
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		must(t, zw.Copy(f))
	}
	w, err := zw.CreateRaw(&zip.FileHeader{Name: name, Method: zip.Store, CompressedSize64: 1, UncompressedSize64: size})
	must(t, err)
	_, _ = w.Write([]byte{'x'})
	must(t, zw.Close())
	return out.Bytes()
}

func freshImport(t *testing.T) (*testkit.Env, kernel.OwnerID) {
	t.Helper()
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	return e, owner
}

// Declared sizes are checked from the ZIP directory, before any entry is
// decompressed: a small upload that claims huge tables or a file larger
// than any stored is refused at once.
func TestImportRefusesDeclaredSizesOverTheLimits(t *testing.T) {
	base := exportWithFile(t)
	for name, size := range map[string]uint64{
		"tables/posts2.jsonl":              129 << 20,
		"files/" + strings.Repeat("a", 64): media.MaxVideoBytes + 1,
	} {
		e, owner := freshImport(t)
		wantKind(t, importInto(t, e, owner, withRaw(t, base, name, size)), kernel.KindInvalid, name)
	}
}

// Files that would unpack to more than the server lets an import be are refused
// before any is unpacked, also without a storage limit.
func TestImportRefusesFilesOverItsLimitTogether(t *testing.T) {
	base := exportWithFile(t)
	declaring := func(n int, size uint64) []byte {
		file := base
		for i := range n {
			file = withRaw(t, file, fmt.Sprintf("files/%064x", i), size)
		}
		return file
	}
	const limit = 100 << 20
	for name, c := range map[string]struct {
		cap     int64
		file    []byte
		tooMuch bool
	}{
		"the built-in limit": {0, declaring(9, 500<<20), true},
		"the server's own":   {limit, declaring(2, 60<<20), true},
		"within it":          {limit, declaring(1, 60<<20), false},
	} {
		e, owner := freshImport(t)
		svc := account.NewService(account.Deps{Store: e.Store.Account(), Clock: e.Clock, Archive: e.Store.Archive(), Blobs: e.Blobs,
			Sweeper: files.NewDropper(e.Store.Files(), e.Blobs), Config: account.Config{ImportMaxBytes: c.cap}})
		_, err := svc.Import(ctx, owner, "", bytes.NewReader(c.file), int64(len(c.file)))
		if got := err != nil && strings.Contains(err.Error(), "too large to import"); got != c.tooMuch {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// An export packed again with its files compressed is small to upload and
// whole in every count. It is held to the limit by what its files take
// unpacked: over it none is stored, within it the import goes through.
func TestImportHoldsACompressedExportToItsLimit(t *testing.T) {
	file := rewrite(t, exportWithFile(t), func(_ string, b []byte) []byte { return b })
	if len(file) > 100<<10 {
		t.Fatalf("packed again the export is %d bytes", len(file))
	}
	sum := sha256.Sum256(bytes.Repeat([]byte{9}, 2<<20))
	for name, c := range map[string]struct {
		cap    int64
		stored bool
	}{
		"a limit under its files": {1 << 20, false},
		"a limit over them":       {4 << 20, true},
	} {
		e, owner := freshImport(t)
		svc := account.NewService(account.Deps{Store: e.Store.Account(), Clock: e.Clock, Archive: e.Store.Archive(), Blobs: e.Blobs,
			Sweeper: files.NewDropper(e.Store.Files(), e.Blobs), Config: account.Config{ImportMaxBytes: c.cap}})
		_, err := svc.Import(ctx, owner, "", bytes.NewReader(file), int64(len(file)))
		refused := err != nil && strings.Contains(err.Error(), "too large to import")
		if _, stored := e.Blobs.Get(hex.EncodeToString(sum[:])); stored != c.stored || refused == c.stored || (c.stored && err != nil) {
			t.Errorf("%s: its file stored %v, %v", name, stored, err)
		}
	}
}

// The files an export declares are charged against the account's storage
// before its rows are decoded.
func TestImportChecksStorageBeforeDecodingRows(t *testing.T) {
	file := rewrite(t, exportWithFile(t), func(name string, b []byte) []byte {
		if name == "tables/posts.jsonl" {
			return []byte("not json\n")
		}
		return b
	})
	file = withRaw(t, file, "files/"+strings.Repeat("b", 64), 100<<20)
	e := testkit.New(t)
	owner, _ := e.Public(t)
	bob, _ := e.Member(t, "bob@example.com", account.RoleMember)
	must(t, e.Accounts.SetQuota(ctx, owner, bob, account.QuotaInput{MaxBytes: 50 << 20}))
	wantKind(t, importInto(t, e, bob, file), kernel.KindForbidden, "declared files over the quota")
}

// An export with more entries than any account has files is refused
// before its tables are read.
func TestImportRefusesTooManyEntries(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for i := range 200_001 {
		_, err := zw.CreateHeader(&zip.FileHeader{Name: fmt.Sprintf("x/%d", i), Method: zip.Store})
		must(t, err)
	}
	must(t, zw.Close())
	e, owner := freshImport(t)
	wantKind(t, importInto(t, e, owner, buf.Bytes()), kernel.KindInvalid, "200,001 entries")
}

// The ZIP directory read into memory is bounded in bytes, whatever entry
// count the archive declares: archive/zip reads headers until one is bad.
func TestImportRefusesAnOversizedDirectory(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	long := strings.Repeat("n", 60_000)
	for i := range 600 { // 600 names of 60 KB: a 36 MB directory
		_, err := zw.CreateHeader(&zip.FileHeader{Name: fmt.Sprintf("%s%d", long, i), Method: zip.Store})
		must(t, err)
	}
	must(t, zw.Close())
	e, owner := freshImport(t)
	err := importInto(t, e, owner, buf.Bytes())
	wantKind(t, err, kernel.KindInvalid, "a 36 MB directory")
	if !strings.Contains(err.Error(), "too large") {
		t.Fatalf("refused for another reason: %v", err)
	}
}

// One rendered field is held to the posting limits: a long summary is the
// costly input for the Markdown renderer.
func TestImportRefusesTextLongerThanAnyPostingLimit(t *testing.T) {
	src := testkit.New(t)
	owner, _ := src.Owner(t)
	_, actor := src.Session(t, src.Machine(t, "vm0"), "s1")
	_, err := src.Library.Show(ctx, actor, library.ShowInput{Title: "Report", Summary: "x", RetryID: "r1",
		Attachments: []library.AttachmentInput{{Template: "bug-fix", Data: json.RawMessage(`{"symptom":"a","cause":"b"}`)}}})
	must(t, err)
	var buf bytes.Buffer
	must(t, src.Accounts.Export(ctx, owner, &buf))
	long := editJSONL(t, buf.Bytes(), "posts", func(r map[string]any) { r["summary"] = strings.Repeat("> ", 10_001) })
	e, dest := freshImport(t)
	err = importInto(t, e, dest, long)
	wantKind(t, err, kernel.KindInvalid, "a 20,002-character summary")
	if !strings.Contains(err.Error(), "characters") {
		t.Fatalf("refused for another reason: %v", err)
	}
}

// Checking and rendering an export stops at its time limit.
func TestImportChecksStopAtTheirTimeLimit(t *testing.T) {
	file := exportWithFile(t)
	e, owner := freshImport(t)
	account.SetImportCheckTime(e.Accounts, -time.Second)
	err := importInto(t, e, owner, file)
	wantKind(t, err, kernel.KindInvalid, "an import out of time")
	if !strings.Contains(err.Error(), "too long") {
		t.Fatalf("refused for another reason: %v", err)
	}
	account.SetImportCheckTime(e.Accounts, 0)
	must(t, importInto(t, e, owner, file))
}

type expandingRenderer struct{}

func (expandingRenderer) Render(string) string { return strings.Repeat("x", 1<<20) }

// The HTML an import renders is bounded in total, whatever each field
// expands to.
func TestImportBoundsTheHTMLItRenders(t *testing.T) {
	s := account.NewService(account.Deps{Renderer: expandingRenderer{}})
	rows := make([]account.Row, 129)
	for i := range rows {
		rows[i] = account.Row{"summary": "> a"}
	}
	err := account.RenderImported(ctx, s, []account.Table{{Name: "posts", Rows: rows}})
	wantKind(t, err, kernel.KindInvalid, "129 MB of HTML")
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := account.RenderImported(cancelled, s, []account.Table{{Name: "posts", Rows: rows[:1]}}); err == nil {
		t.Fatal("rendering went on after the request ended")
	}
}

// One import at a time per account, and a few on the whole server; a
// finished import frees its place.
func TestImportsAreLimitedAtOnce(t *testing.T) {
	s := account.NewService(account.Deps{})
	release, err := s.StartImport("a", nil)
	must(t, err)
	_, err = s.StartImport("a", nil)
	wantKind(t, err, kernel.KindConflict, "a second import into one account")
	releaseB, err := s.StartImport("b", nil)
	must(t, err)
	_, err = s.StartImport("c", nil)
	wantKind(t, err, kernel.KindUnavailable, "a third import on the server")
	release()
	releaseC, err := s.StartImport("c", nil)
	must(t, err)
	releaseB()
	releaseC()
	again, err := s.StartImport("a", nil)
	must(t, err)
	again()
}

// An upload may be no larger than the account's free storage plus room for
// the tables, within the server's cap.
func TestImportLimit(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	bob, _ := e.Member(t, "bob@example.com", account.RoleMember)
	if got, err := e.Accounts.ImportLimit(ctx, bob); err != nil || got != account.MaxImportBytes {
		t.Fatalf("no quota: %d %v", got, err)
	}
	must(t, e.Accounts.SetQuota(ctx, owner, bob, account.QuotaInput{MaxBytes: 100 << 20}))
	got, err := e.Accounts.ImportLimit(ctx, bob)
	must(t, err)
	if got < 100<<20 || got > 300<<20 {
		t.Fatalf("100 MB quota: limit %d", got)
	}
	capped := account.NewService(account.Deps{Config: account.Config{ImportMaxBytes: 10 << 20}})
	if got, err := capped.ImportLimit(ctx, bob); err != nil || got != 10<<20 {
		t.Fatalf("CADENZA_IMPORT_MAX_MB: %d %v", got, err)
	}
}

// Templates and blocks count for the account, but take nothing from the room
// the files of an import have.
func TestImportLimitLeavesTemplatesOut(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	bob, _ := e.Member(t, "bob@example.com", account.RoleMember)
	must(t, e.Accounts.SetQuota(ctx, owner, bob, account.QuotaInput{MaxBytes: 1 << 20}))
	before, err := e.Accounts.ImportLimit(ctx, bob)
	must(t, err)
	_, err = e.Catalog.Make(ctx, bob, "owner", json.RawMessage(`{"name":"card","fields":[{"name":"day","type":"text"}],"html":"<b>{{day}}</b>","sample":{"day":"Monday"}}`))
	must(t, err)
	u, err := e.Store.Account().Usage(ctx, bob)
	must(t, err)
	if u.Bytes < 100 {
		t.Fatalf("a block counts as %d bytes", u.Bytes)
	}
	if after, err := e.Accounts.ImportLimit(ctx, bob); err != nil || after != before {
		t.Errorf("limit %d with a block, %d without: %v", after, before, err)
	}
}

// gives is an upload that gives way, or doesn't.
type gives bool

func (g gives) GiveWay() bool { return bool(g) }

// A slow upload that lost its place frees nobody's when it ends, not even the
// one its own account has taken since.
func TestAnImportThatGaveWayFreesNoPlace(t *testing.T) {
	s := account.NewService(account.Deps{})
	old, err := s.StartImport("a", gives(true))
	must(t, err)
	releaseB, err := s.StartImport("b", gives(false))
	must(t, err)
	_, err = s.StartImport("c", nil)
	must(t, err)
	releaseB()
	_, err = s.StartImport("a", nil)
	must(t, err)
	old()
	if _, err := s.StartImport("a", nil); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("a second import into the account at once: %v", err)
	}
}
