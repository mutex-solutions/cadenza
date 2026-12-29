package httpapi

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/connlimit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// How long an import keeps its place grows with its size.
func TestImportTimeScalesWithItsSize(t *testing.T) {
	if importTimeout(0) != importGrace || importTimeout(1<<20) >= importTimeout(64<<20) {
		t.Fatalf("timeouts do not scale: 0=%v 1MB=%v 64MB=%v", importTimeout(0), importTimeout(1<<20), importTimeout(64<<20))
	}
	if importTimeout(maxImport) != importMaxTimeout || importTimeout(-1) != importMaxTimeout {
		t.Fatalf("large/unknown timeouts = %v / %v, want cap %v", importTimeout(maxImport), importTimeout(-1), importMaxTimeout)
	}
	if importMaxTimeout != time.Duration(maxImport/importMinRate)*time.Second+importGrace {
		t.Fatalf("cap %v does not cover the largest import at the minimum rate", importMaxTimeout)
	}
}

// An import larger than the account may import is refused: by its declared
// length before any body is spooled, or once its body passes the limit.
// A second import into the same account waits for the first.
func TestImportUploadLimits(t *testing.T) {
	a := API{d: Deps{Accounts: account.NewService(account.Deps{Config: account.Config{ImportMaxBytes: 1 << 20}})}}
	p := &accessdomain.Principal{Owner: "o_1"}
	declared := httptest.NewRequest("POST", "/api/v1/account/import", nil)
	declared.ContentLength = 1<<20 + 1
	streamed := httptest.NewRequest("POST", "/api/v1/account/import", bytes.NewReader(make([]byte, 2<<20)))
	streamed.ContentLength = -1
	for name, req := range map[string]*http.Request{"declared": declared, "streamed": streamed} {
		w := httptest.NewRecorder()
		if err := a.importAccount(w, req, p); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if w.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("%s oversized import = %d, want 413", name, w.Code)
		}
	}
	release, err := a.d.Accounts.StartImport(p.Owner, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	err = a.importAccount(httptest.NewRecorder(), httptest.NewRequest("POST", "/api/v1/account/import", nil), p)
	if !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("a second import at once: %v", err)
	}
}

// An export that fails breaks the connection: a response that ends normally is
// a complete file to a browser.
func TestFailedExportIsNotADownload(t *testing.T) {
	a := API{d: Deps{Accounts: account.NewService(account.Deps{}), Log: slog.New(slog.DiscardHandler)}}
	p := &accessdomain.Principal{Owner: "o_1"}
	defer func() {
		if r := recover(); r != any(http.ErrAbortHandler) {
			t.Fatalf("the export ended with %v, want the connection aborted", r)
		}
		if st := a.d.Accounts.ExportStatus("o_1", "x"); st.State != account.ExportFailed {
			t.Fatalf("status %+v", st)
		}
	}()
	_ = a.export(httptest.NewRecorder(), httptest.NewRequest("GET", "/api/v1/account/export?id=x", nil), p)
}

// oneAccount stores an account and nothing else.
type oneAccount struct{ account.Store }

func (oneAccount) GetAccount(_ context.Context, id kernel.OwnerID) (*account.Account, error) {
	return &account.Account{ID: id}, nil
}

// duringExport is an account's empty archive that runs a function while it is
// exported.
type duringExport struct {
	account.Archive
	run func()
}

func (d *duringExport) Export(context.Context, kernel.OwnerID, func(string, account.Row) error, func(account.Row) error) error {
	d.run()
	return nil
}

// writeDeadlineRecorder notes the last write deadline.
type writeDeadlineRecorder struct {
	*httptest.ResponseRecorder
	deadline time.Time
}

func (r *writeDeadlineRecorder) SetWriteDeadline(t time.Time) error {
	r.deadline = t
	return nil
}

// One export of an account runs at a time, for a client that keeps reading.
// A second one is refused, and its page can tell why; the next one after it
// works.
func TestOneExportAtATimeForAClientThatReads(t *testing.T) {
	archive := &duringExport{}
	a := API{d: Deps{Accounts: account.NewService(account.Deps{Store: oneAccount{}, Archive: archive,
		Blobs: struct{ account.Blobs }{}, Clock: kernel.SystemClock{}}), Log: slog.New(slog.DiscardHandler)}}
	export := func(owner kernel.OwnerID, id string) (*writeDeadlineRecorder, error) {
		w := &writeDeadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
		err := a.export(w, httptest.NewRequest("GET", "/api/v1/account/export?id="+id, nil), &accessdomain.Principal{Owner: owner})
		return w, err
	}
	archive.run = func() {
		archive.run = func() {}
		if _, err := export("o_1", "two"); !kernel.Is(err, kernel.KindConflict) {
			t.Errorf("a second export at once: %v", err)
		}
		if st := a.d.Accounts.ExportStatus("o_1", "two"); st.State != account.ExportBusy {
			t.Errorf("the refused export is %q", st.State)
		}
		if st := a.d.Accounts.ExportStatus("o_1", "one"); st.State != account.ExportRunning {
			t.Errorf("the first export is %q", st.State)
		}
		if _, err := export("o_2", "one"); err != nil {
			t.Errorf("another account's export: %v", err)
		}
	}
	w, err := export("o_1", "one")
	if err != nil {
		t.Fatal(err)
	}
	if left := time.Until(w.deadline); left <= 0 || left > pacedStall {
		t.Fatalf("the client has %v to read, want at most %v", left, pacedStall)
	}
	if _, err := export("o_1", "three"); err != nil {
		t.Fatalf("after the first ended: %v", err)
	}
}

// A page asks every two seconds how its download went. When it was refused, it
// still hears so after the export that was in its way has ended, and an export
// nobody asked for is never called refused.
func TestARefusedExportSaysSoAfterTheOtherEnded(t *testing.T) {
	archive := &duringExport{}
	a := API{d: Deps{Accounts: account.NewService(account.Deps{Store: oneAccount{}, Archive: archive,
		Blobs: struct{ account.Blobs }{}, Clock: kernel.SystemClock{}}), Log: slog.New(slog.DiscardHandler)}}
	export := func(id string) error {
		return a.export(httptest.NewRecorder(), httptest.NewRequest("GET", "/api/v1/account/export?id="+id, nil), &accessdomain.Principal{Owner: "o_1"})
	}
	want := func(id, state string) {
		t.Helper()
		if st := a.d.Accounts.ExportStatus("o_1", id); st.State != state {
			t.Errorf("export %q is %q, want %q", id, st.State, state)
		}
	}
	archive.run = func() {
		want("never", account.ExportUnknown)
		// More refusals than are remembered don't push out the running one.
		for _, id := range []string{"r1", "r2", "r3", "r4", "r5", "r6", "r7", "r8", "r9", "one"} {
			if err := export(id); !kernel.Is(err, kernel.KindConflict) {
				t.Errorf("a second export at once: %v", err)
			}
		}
		want("one", account.ExportRunning)
	}
	if err := export("one"); err != nil {
		t.Fatal(err)
	}
	want("one", account.ExportDone)
	want("r8", account.ExportBusy)
	want("r9", account.ExportBusy)
	want("r1", account.ExportUnknown)
	archive.run = func() { want("one", account.ExportDone) }
	if err := export("r9"); err != nil {
		t.Fatal(err)
	}
	want("r9", account.ExportDone)
}

// reads is a request body that reads as a test says.
type reads func([]byte) (int, error)

func (f reads) Read(b []byte) (int, error) { return f(b) }

// An import whose upload stopped arriving says that the connection was the
// reason, and one that lost its place to another account says that.
func TestAnImportThatWasCutSaysWhy(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := API{d: Deps{Accounts: account.NewService(account.Deps{Config: account.Config{ImportMaxBytes: 1 << 20}})}}
		p := &accessdomain.Principal{Owner: "o_1"}
		lost := reads(func([]byte) (int, error) { return 0, connlimit.ErrSlow })
		err := a.importAccount(httptest.NewRecorder(), httptest.NewRequest("POST", "/api/v1/account/import", lost), p)
		if !kernel.Is(err, kernel.KindInvalid) || !strings.Contains(err.Error(), "too slow or was lost") {
			t.Fatalf("an upload that stopped: %v", err)
		}
		slow := reads(func(b []byte) (int, error) {
			time.Sleep(3 * time.Minute)
			for _, other := range []kernel.OwnerID{"o_2", "o_3"} {
				if _, err := a.d.Accounts.StartImport(other, nil); err != nil {
					t.Errorf("%s: %v", other, err)
				}
			}
			return copy(b, "PK"), nil
		})
		err = a.importAccount(httptest.NewRecorder(), httptest.NewRequest("POST", "/api/v1/account/import", slow), p)
		if !kernel.Is(err, kernel.KindUnavailable) || !strings.Contains(err.Error(), "needed its place") {
			t.Fatalf("an upload that gave its place: %v", err)
		}
	})
}
