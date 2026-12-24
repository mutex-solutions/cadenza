package httpapi

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

type deadlineRecorder struct {
	http.ResponseWriter
	deadline time.Time
}

func (r *deadlineRecorder) SetReadDeadline(t time.Time) error {
	r.deadline = t
	return nil
}

// An import can take longer than the server's ReadTimeout; the handler moves
// the read deadline forward before reading its body, scaled to its size.
func TestImportExtendsTheReadDeadline(t *testing.T) {
	w := &deadlineRecorder{}
	before := time.Now()
	if err := extendUploadDeadline(w, 1<<20); err != nil {
		t.Fatal(err)
	}
	want := importTimeout(1 << 20)
	if w.deadline.Before(before.Add(want-time.Second)) || w.deadline.After(time.Now().Add(want+time.Second)) {
		t.Fatalf("deadline = %v, want about %v from now", w.deadline, want)
	}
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
	release, err := a.d.Accounts.StartImport(p.Owner)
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
