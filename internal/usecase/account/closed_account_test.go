package account_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"maps"
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/fileshare"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// closing is a member and the two ways their account closes.
type closing struct {
	*testkit.Env
	mai kernel.OwnerID
}

var closings = map[string]func(t *testing.T, c closing){
	"deleted": func(t *testing.T, c closing) { must(t, c.Accounts.DeleteSelf(ctx, c.mai, "mai@acme.dev")) },
	"suspended": func(t *testing.T, c closing) {
		owner, _ := c.Owner(t)
		must(t, c.Accounts.Suspend(ctx, owner, c.mai, account.SuspendInput{Suspended: true}))
	},
}

func newClosing(t *testing.T) closing {
	e := testkit.New(t)
	e.Public(t)
	mai, _ := e.Member(t, "mai@acme.dev", account.RoleMember)
	return closing{e, mai}
}

// rows is what the account has, each table's rows counted.
func (c closing) rows(t *testing.T) map[string]int {
	t.Helper()
	out := map[string]int{}
	must(t, c.Store.Archive().Export(ctx, c.mai, func(table string, _ account.Row) error { out[table]++; return nil },
		func(account.Row) error { return nil }))
	return out
}

func testSHA(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func refusedAsClosed(t *testing.T, how string, err error) {
	t.Helper()
	want := kernel.KindForbidden
	if how == "deleted" {
		want = kernel.KindUnauthorized
	}
	if !kernel.Is(err, want) {
		t.Errorf("%s: got %v, want %v", how, err, want)
	}
}

// closingReader closes the account at the first read past the ZIP's directory:
// while an import reads its files.
type closingReader struct {
	io.ReaderAt
	size  int64
	close func()
	once  sync.Once
}

func (r *closingReader) ReadAt(p []byte, off int64) (int, error) {
	if off < r.size/2 {
		r.once.Do(r.close)
	}
	return r.ReaderAt.ReadAt(p, off)
}

// An import that began before its account closed stores nothing, and the files
// it wrote go again.
func TestAnImportEndsWithItsAccount(t *testing.T) {
	file := exportWithFile(t)
	for how, end := range closings {
		t.Run(how, func(t *testing.T) {
			c := newClosing(t)
			var before map[string]int
			r := &closingReader{ReaderAt: bytes.NewReader(file), size: int64(len(file)), close: func() {
				end(t, c)
				before = c.rows(t)
			}}
			_, err := c.Accounts.Import(ctx, c.mai, "", r, r.size)
			if before == nil {
				t.Fatal("the account never closed during the import")
			}
			refusedAsClosed(t, how, err)
			if after := c.rows(t); !maps.Equal(before, after) {
				t.Errorf("the account has %v, had %v", after, before)
			}
			data := bytes.Repeat([]byte{9}, 2<<20)
			if _, ok := c.Blobs.Get(testSHA(data)); ok {
				t.Error("the import's file is still stored")
			}
		})
	}
}

// closingBlobs closes the account when a file is written.
type closingBlobs struct {
	*testkit.Blobs
	close   func()
	once    sync.Once
	written []string
}

func (b *closingBlobs) WriteBlob(bg context.Context, sha string, size int64, r io.Reader) error {
	b.once.Do(b.close)
	b.written = append(b.written, sha)
	return b.Blobs.WriteBlob(bg, sha, size, r)
}

// So does opening a .cadenza file.
func TestACadenzaFileEndsWithItsAccount(t *testing.T) {
	src := testkit.New(t)
	owner, _ := src.Owner(t)
	page := []byte("<p>launch</p>")
	up, err := src.Library.Upload(ctx, owner, library.UploadArtifactInput{Title: "Launch", Files: []media.FileRef{src.Upload("a.html", media.TypeHTML, page)}})
	must(t, err)
	out, err := src.FileShare.Export(ctx, owner, up.ArtifactID, fileshare.ExportFileInput{SenderName: "Alex"})
	must(t, err)
	sent, _ := src.Blobs.Get(out.File.SHA256)

	for how, end := range closings {
		t.Run(how, func(t *testing.T) {
			c := newClosing(t)
			var before map[string]int
			blobs := &closingBlobs{Blobs: c.Blobs, close: func() {
				end(t, c)
				before = c.rows(t)
			}}
			s := fileshare.NewService(fileshare.Deps{Library: c.Library, Files: c.Files, Blobs: blobs, Settings: c.Store.Settings(),
				Clock: c.Clock, Key: ed25519.NewKeyFromSeed(make([]byte, 32)), TempDir: t.TempDir()})
			in := c.uploaded(t, "in.cadenza", sent)
			must(t, c.Files.Confirm(ctx, c.mai, []media.FileRef{in}))
			_, err := s.Open(ctx, c.mai, fileshare.OpenFileInput{File: in, Accept: true, Source: "https://a.test"})
			if before == nil {
				t.Fatal("the account never closed")
			}
			refusedAsClosed(t, how, err)
			if after := c.rows(t); !maps.Equal(before, after) {
				t.Errorf("the account has %v, had %v", after, before)
			}
			for _, sha := range blobs.written {
				if _, ok := c.Blobs.Get(sha); ok {
					t.Error("a file it wrote is still stored")
				}
			}
		})
	}
}

// uploaded is a file the member was handed an upload of and put.
func (c closing) uploaded(t *testing.T, name string, b []byte) media.FileRef {
	t.Helper()
	ref := media.FileRef{SHA256: testSHA(b), Size: int64(len(b)), Type: media.TypeOctetStream, Name: name}
	_, err := c.Files.PrepareUpload(ctx, c.mai, []media.FileRef{ref})
	must(t, err)
	c.Blobs.Put(ref.SHA256, b)
	return ref
}

// An owner with a password has no account yet on a new server; they aren't
// taken for somebody whose account closed.
func TestAnOwnerWithoutAnAccountStores(t *testing.T) {
	e := testkit.New(t)
	must(t, e.Store.Access().CreateOwner(ctx, &accessdomain.Owner{ID: "o_new", PasswordHash: "x", CreatedAt: e.Clock.Now()}))
	left, err := e.Store.Account().OwnersWithoutAccount(ctx)
	must(t, err)
	if len(left) != 1 {
		t.Fatalf("%d owners without an account, want 1", len(left))
	}
	err = e.Store.Archive().ImportRows(ctx, left[0].ID, func(r account.Repo) error { return r.CheckAccount(ctx, left[0].ID) }, nil)
	must(t, err)
}
