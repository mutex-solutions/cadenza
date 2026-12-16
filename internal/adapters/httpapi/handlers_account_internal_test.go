package httpapi

import (
	"net/http"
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
// the read deadline forward before reading its body.
func TestImportExtendsTheReadDeadline(t *testing.T) {
	w := &deadlineRecorder{}
	before := time.Now()
	if err := extendUploadDeadline(w); err != nil {
		t.Fatal(err)
	}
	if w.deadline.Before(before.Add(uploadReadTimeout-time.Minute)) || w.deadline.After(time.Now().Add(uploadReadTimeout+time.Minute)) {
		t.Fatalf("deadline = %v, want about %v from now", w.deadline, uploadReadTimeout)
	}
}
