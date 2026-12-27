package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
)

func TestWriteJSONKeepsPlainAndStoredText(t *testing.T) {
	w := httptest.NewRecorder()
	in := struct {
		Text   string
		Stored json.RawMessage
	}{`<a>&\u003c`, json.RawMessage(`{"old":"\u003C\u003e\u0026"}`)}
	if err := writeJSON(w, http.StatusCreated, in); err != nil {
		t.Fatal(err)
	}
	want := `{"Text":"<a>&\\u003c","Stored":{"old":"<>&"}}` + "\n"
	if w.Code != http.StatusCreated || w.Body.String() != want {
		t.Fatalf("got %d %q, want 201 %q", w.Code, w.Body, want)
	}
}

func TestWriteJSONDoesNotExpandHTML(t *testing.T) {
	text := strings.Repeat("<>&", 1<<16)
	w := httptest.NewRecorder()
	write := func() {
		w.Body.Reset()
		if err := writeJSON(w, http.StatusOK, text); err != nil || w.Body.Len() != len(text)+3 {
			t.Fatalf("writing HTML: %d bytes, %v", w.Body.Len(), err)
		}
	}
	write()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	const runs = 8
	for range runs {
		write()
	}
	runtime.ReadMemStats(&after)
	// Leave room for the encoder to discard pooled buffers, but not for
	// even one full copy of the six-byte escapes per response.
	bytes := (after.TotalAlloc - before.TotalAlloc) / runs
	t.Logf("%d allocated bytes per %d bytes of HTML", bytes, len(text))
	if bytes > 5*uint64(len(text)) {
		t.Errorf("allocated %d bytes per %d bytes of HTML", bytes, len(text))
	}
}
