package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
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

// An oversized declared import is refused before any body is spooled.
func TestImportRefusesOversizedContentLength(t *testing.T) {
	req := httptest.NewRequest("POST", "/api/v1/account/import", nil)
	req.ContentLength = maxImport + 1
	w := httptest.NewRecorder()
	var a API
	if err := a.importAccount(w, req, nil); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized import = %d, want 413", w.Code)
	}
}
