// What the person hears about an export that lacks files or stopped.
package account_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("the client went away") }

func TestExportStatus(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	kept, lost := e.Upload("kept.html", media.TypeHTML, []byte("<p>kept</p>")), e.Upload("lost.html", media.TypeHTML, []byte("<p>lost</p>"))
	_, err := e.Library.Upload(ctx, owner, library.UploadArtifactInput{Title: "Plan", Files: []media.FileRef{kept, lost}})
	must(t, err)
	want := func(id string, st account.ExportStatus) {
		t.Helper()
		if got := e.Accounts.ExportStatus(owner, id); got != st {
			t.Fatalf("export %q is %+v, want %+v", id, got, st)
		}
	}
	unknown := account.ExportStatus{State: account.ExportUnknown}
	want("one", unknown)

	must(t, e.Accounts.ExportAs(ctx, owner, "one", &bytes.Buffer{}))
	want("one", account.ExportStatus{State: account.ExportDone, Files: 2})

	must(t, e.Blobs.Delete(ctx, lost.SHA256))
	var out bytes.Buffer
	must(t, e.Accounts.ExportAs(ctx, owner, "two", &out))
	want("two", account.ExportStatus{State: account.ExportDone, Files: 1, Missing: 1})
	want("one", account.ExportStatus{State: account.ExportDone, Files: 2})
	if page := string(zipEntry(t, out.Bytes(), "index.html")); !strings.Contains(page, "<li>lost.html</li>") || strings.Contains(page, "<li>kept.html</li>") {
		t.Fatalf("the page inside does not name the missing file: %s", page)
	}

	if err := e.Accounts.ExportAs(ctx, owner, "three", failingWriter{}); err == nil {
		t.Fatal("an export nobody received succeeded")
	}
	want("three", account.ExportStatus{State: account.ExportFailed})
	must(t, e.Accounts.ExportAs(ctx, owner, "", &bytes.Buffer{}))
	want("", unknown)
}

// The log says why an export stopped: a client that no longer reads is no
// damaged file.
func TestExportSaysWhoseFaultItWas(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	big := e.Upload("big.bin", media.TypeHTML, bytes.Repeat([]byte("<p>big</p>"), 20_000))
	_, err := e.Library.Upload(ctx, owner, library.UploadArtifactInput{Title: "Plan", Files: []media.FileRef{big}})
	must(t, err)
	gone := errors.New("the client went away")
	err = e.Accounts.ExportAs(ctx, owner, "one", &fullWriter{room: 100_000, err: gone})
	if !errors.Is(err, gone) || strings.Contains(err.Error(), "reading file") {
		t.Fatalf("a client that stopped reading: %v", err)
	}
}

// fullWriter takes room bytes, then fails.
type fullWriter struct {
	room int
	err  error
}

func (w *fullWriter) Write(b []byte) (int, error) {
	if w.room -= len(b); w.room < 0 {
		return 0, w.err
	}
	return len(b), nil
}
