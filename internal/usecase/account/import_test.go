package account_test

import (
	"archive/zip"
	"bytes"
	"io"
	"regexp"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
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
