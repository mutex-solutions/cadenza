package account_test

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// exportWithFile exports an account that uploaded one 2 MB file.
func exportWithFile(t *testing.T) []byte {
	t.Helper()
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	f := e.Upload("data.bin", media.TypeOctetStream, bytes.Repeat([]byte{9}, 2<<20))
	_, err := e.Library.Upload(ctx, owner, library.UploadArtifactInput{Title: "Data", Files: []media.FileRef{f}})
	must(t, err)
	var buf bytes.Buffer
	must(t, e.Accounts.Export(ctx, owner, &buf))
	return buf.Bytes()
}

// rewrite copies a ZIP, changing each entry's bytes with edit.
func rewrite(t *testing.T, in []byte, edit func(name string, b []byte) []byte) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(in), int64(len(in)))
	must(t, err)
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		rc, err := f.Open()
		must(t, err)
		b, _ := io.ReadAll(rc)
		rc.Close()
		w, err := zw.Create(f.Name)
		must(t, err)
		_, _ = w.Write(edit(f.Name, b))
	}
	must(t, zw.Close())
	return out.Bytes()
}

func importInto(t *testing.T, e *testkit.Env, owner kernel.OwnerID, file []byte) error {
	t.Helper()
	_, err := e.Accounts.Import(ctx, owner, bytes.NewReader(file), int64(len(file)))
	return err
}

func TestImportChargesTheBytesItStoresNotTheRowsClaim(t *testing.T) {
	sizes := regexp.MustCompile(`"size":\d+`)
	lying := rewrite(t, exportWithFile(t), func(name string, b []byte) []byte {
		if name == "tables/files.jsonl" {
			return sizes.ReplaceAll(b, []byte(`"size":0`))
		}
		return b
	})
	e := testkit.New(t)
	owner, _ := e.Public(t)
	bob, _ := e.Member(t, "bob@example.com", "member")
	must(t, e.Accounts.SetQuota(ctx, owner, bob, account.QuotaInput{MaxBytes: 1 << 20}))
	wantKind(t, importInto(t, e, bob, lying), kernel.KindForbidden, "an import over the quota")
	must(t, e.Accounts.SetQuota(ctx, owner, bob, account.QuotaInput{MaxBytes: 10 << 20}))
	must(t, importInto(t, e, bob, lying))
	if u, _ := e.Accounts.Usage(ctx, bob); u.Bytes < 2<<20 {
		t.Fatalf("the imported file counts its real size: %d", u.Bytes)
	}
}

func TestImportRefusesRowsThatDecodeTooLarge(t *testing.T) {
	bomb := rewrite(t, exportWithFile(t), func(name string, b []byte) []byte {
		if strings.HasPrefix(name, "tables/") {
			return []byte(`{"x":[` + strings.Repeat("0,", 3_000_000) + "0]}\n" + `{"y":[` + strings.Repeat("0,", 3_000_000) + "0]}\n")
		}
		return b
	})
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	wantKind(t, importInto(t, e, owner, bomb), kernel.KindInvalid, "a row bomb")
}

// An export whose storage was missing a file lists it under missing_files;
// importing it brings what is left instead of refusing the whole export.
func TestMissingFileExportImportsTheRest(t *testing.T) {
	src := testkit.New(t)
	owner, _ := src.Owner(t)
	data := []byte("<p>missing later</p>")
	ref := src.Upload("plan.html", media.TypeHTML, data)
	if _, err := src.Library.Upload(ctx, owner, library.UploadArtifactInput{Title: "Plan", Files: []media.FileRef{ref}}); err != nil {
		t.Fatal(err)
	}
	must(t, src.Blobs.Delete(ctx, ref.SHA256))
	var buf bytes.Buffer
	must(t, src.Accounts.Export(ctx, owner, &buf))
	dst := testkit.New(t)
	dest, _ := dst.Owner(t)
	out, err := dst.Accounts.Import(ctx, dest, bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	must(t, err)
	if out.Artifacts != 1 || out.Files != 0 {
		t.Fatalf("imported %+v", out)
	}
	if _, ok := dst.Blobs.Get(ref.SHA256); ok {
		t.Fatal("the missing file's bytes appeared from nowhere")
	}
	usage, err := dst.Accounts.Usage(ctx, dest)
	if err != nil || usage.Artifacts != 1 {
		t.Fatalf("the artifact was not imported: %+v %v", usage, err)
	}
}

// When the rows cannot be added, the file bytes the import wrote are removed.
func TestFailedImportLeavesNoBlobs(t *testing.T) {
	src := testkit.New(t)
	srcOwner, _ := src.Owner(t)
	data := bytes.Repeat([]byte{9}, 2<<20)
	ref := src.Upload("data.bin", media.TypeOctetStream, data)
	up, err := src.Library.Upload(ctx, srcOwner, library.UploadArtifactInput{Title: "Data", Files: []media.FileRef{ref}})
	must(t, err)
	var buf bytes.Buffer
	must(t, src.Accounts.Export(ctx, srcOwner, &buf))

	dst := testkit.New(t)
	owner, _ := dst.Owner(t)
	taken, err := library.NewOwnerArtifact(owner, librarydomain.KindUpload, "Taken", dst.Clock.Now())
	must(t, err)
	taken.ID = up.ArtifactID
	must(t, dst.Store.Library().CreateThread(ctx, taken))
	_, err = dst.Accounts.Import(ctx, owner, bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	wantKind(t, err, kernel.KindConflict, "rows that do not fit")
	if _, ok := dst.Blobs.Get(ref.SHA256); ok {
		t.Fatal("a failed import left its file bytes behind")
	}
}

// archiveHook runs onFail inside ImportRows before delegating to the real
// archive, as a concurrent account recording the same blob would.
type archiveHook struct {
	account.Archive
	onFail func() error
}

func (a archiveHook) ImportRows(ctx context.Context, owner kernel.OwnerID, tables []account.Table) error {
	if err := a.onFail(); err != nil {
		return err
	}
	return a.Archive.ImportRows(ctx, owner, tables)
}

// A failed import must not delete a blob another account already holds, even
// when this import was the one that wrote the bytes first.
func TestFailedImportKeepsABlobAnotherAccountHolds(t *testing.T) {
	data := bytes.Repeat([]byte{9}, 2<<20)
	sum := sha256.Sum256(data)
	sha := hex.EncodeToString(sum[:])
	src := testkit.New(t)
	srcOwner, _ := src.Owner(t)
	ref := src.Upload("data.bin", media.TypeOctetStream, data)
	if _, err := src.Library.Upload(ctx, srcOwner, library.UploadArtifactInput{Title: "Data", Files: []media.FileRef{ref}}); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	must(t, src.Accounts.Export(ctx, srcOwner, &buf))

	dst := testkit.New(t)
	owner, _ := dst.Public(t)
	bob, _ := dst.Member(t, "bob@example.com", account.RoleMember)
	dropper := files.NewDropper(dst.Store.Files(), dst.Blobs)
	held := false
	archive := archiveHook{Archive: dst.Store.Archive(), onFail: func() error {
		if err := dst.Store.Files().SaveFile(ctx, &files.Record{Owner: bob, SHA256: sha, Size: int64(len(data)),
			Type: media.TypeOctetStream, Name: "bob.bin", CreatedAt: dst.Clock.Now()}); err != nil {
			return err
		}
		held = true
		return kernel.Conflict("rows do not fit")
	}}
	svc := account.NewService(account.Deps{Store: dst.Store.Account(), Settings: dst.Store.Settings(), Archive: archive,
		Blobs: dst.Blobs, Sweeper: dropper, Clock: dst.Clock})
	must(t, svc.Load(ctx))
	_, err := svc.Import(ctx, owner, bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	wantKind(t, err, kernel.KindConflict, "rows that do not fit")
	if !held {
		t.Fatal("the other account never held the blob")
	}
	if _, ok := dst.Blobs.Get(sha); !ok {
		t.Fatal("a failed import deleted a blob another account holds")
	}
}

// exportWithFiles exports an account that uploaded count distinct small
// files, split across artifacts of at most MaxAttachments.
func exportWithFiles(t *testing.T, count int) []byte {
	t.Helper()
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	for start := 0; start < count; start += library.MaxAttachments {
		n := min(library.MaxAttachments, count-start)
		refs := make([]media.FileRef, n)
		for j := range refs {
			i := start + j
			refs[j] = e.Upload(fmt.Sprintf("file-%03d.txt", i), media.TypeOctetStream, []byte(fmt.Sprintf("file %d", i)))
		}
		_, err := e.Library.Upload(ctx, owner, library.UploadArtifactInput{Title: fmt.Sprintf("Batch %d", start), Files: refs})
		must(t, err)
	}
	var buf bytes.Buffer
	must(t, e.Accounts.Export(ctx, owner, &buf))
	return buf.Bytes()
}

// Concurrent imports of more files than the dropper has lock stripes must
// not deadlock, and one still fails its rows while the winner's blobs stay.
func TestConcurrentImportsOfManyFiles(t *testing.T) {
	file := exportWithFiles(t, 70) // more than 64 stripes: some must share one
	dst := testkit.New(t)
	owner, _ := dst.Public(t)
	bob, _ := dst.Member(t, "bob@example.com", account.RoleMember)
	start := make(chan struct{})
	done := make(chan error, 2)
	for _, who := range []kernel.OwnerID{owner, bob} {
		go func(who kernel.OwnerID) {
			<-start
			done <- importInto(t, dst, who, file)
		}(who)
	}
	close(start)
	ok, conflict := 0, 0
	for range 2 {
		select {
		case err := <-done:
			switch {
			case err == nil:
				ok++
			case kernel.Is(err, kernel.KindConflict):
				conflict++
			default:
				t.Fatalf("concurrent multi-file import: %v", err)
			}
		case <-time.After(30 * time.Second):
			t.Fatal("concurrent multi-file imports deadlocked")
		}
	}
	if ok != 1 || conflict != 1 {
		t.Fatalf("%d succeeded, %d conflicted; want one each", ok, conflict)
	}
	stored := int64(0)
	for _, who := range []kernel.OwnerID{owner, bob} {
		u, err := dst.Accounts.Usage(ctx, who)
		must(t, err)
		stored += u.Bytes
	}
	if stored == 0 {
		t.Fatal("the winning import stored no files")
	}
}

// Two accounts importing the same file at once: one import fails its rows,
// but the blob the winner holds stays.
func TestConcurrentImportsOfSameFileKeepTheBlob(t *testing.T) {
	file := exportWithFile(t)
	data := bytes.Repeat([]byte{9}, 2<<20)
	sum := sha256.Sum256(data)
	sha := hex.EncodeToString(sum[:])
	dst := testkit.New(t)
	owner, _ := dst.Public(t)
	bob, _ := dst.Member(t, "bob@example.com", account.RoleMember)
	var wg sync.WaitGroup
	start := make(chan struct{})
	errs := make([]error, 2)
	for i, who := range []kernel.OwnerID{owner, bob} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs[i] = importInto(t, dst, who, file)
		}()
	}
	close(start)
	wg.Wait()
	ok, conflict := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case kernel.Is(err, kernel.KindConflict):
			conflict++
		default:
			t.Fatalf("concurrent import: %v", err)
		}
	}
	if ok != 1 || conflict != 1 {
		t.Fatalf("%d succeeded, %d conflicted; want one each", ok, conflict)
	}
	if _, exists := dst.Blobs.Get(sha); !exists {
		t.Fatal("the failed import deleted the winner's blob")
	}
}
