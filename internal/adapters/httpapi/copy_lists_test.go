package httpapi_test

import (
	"net/http"
	"runtime"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// The lists of a copy another server sends are counted before they are made,
// wherever they stand in it.
func TestACopysListsAreCountedBeforeTheyAreMade(t *testing.T) {
	w := newTogether(t)
	var key spec.HostKeyOutput
	w.mustCall(t, "POST", "/api/v1/host-keys", w.maiToken, spec.HostKeyInput{Label: "Other server"}, &key)
	objects := "[" + strings.Repeat("{},", 200_000) + "{}]"
	copyOf := func(attachments string) string {
		return `{"audience":"public","content":{"title":"Plan","version":1,"post":{"attachments":` + attachments + `}}}`
	}
	for name, body := range map[string]string{
		"attachments":     copyOf(objects),
		"a part's value":  copyOf(`[{"template":"t","data":{"template":"t","slots":[{"name":"l","block":"list","value":` + objects + `}]}}]`),
		"a drawing's box": copyOf(`[{"file":{"drawing":{"box":[` + strings.Repeat("0,", 400_000) + `0]}}}]`),
	} {
		for _, path := range []string{"/api/v1/incoming/copies", "/api/v1/incoming/copies/c_1"} {
			refusedEarly(t, w, name, path, key.Key, body)
		}
	}
	refusedEarly(t, w, "the files of a copy", "/api/v1/incoming/uploads", key.Key,
		`{"files":[{"drawing":{"box":[`+strings.Repeat("0,", 400_000)+`0]}}]}`)
}

// refusedEarly sends body and wants it refused for its lists, before they take memory.
func refusedEarly(t *testing.T, w *together, name, path, key, body string) {
	t.Helper()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	got := w.answerTo(t, http.MethodPost, path, key, body)
	runtime.ReadMemStats(&after)
	if used := (after.TotalAlloc - before.TotalAlloc) >> 20; !strings.HasPrefix(got, "400") || !strings.Contains(got, "too many lists") || used > 12 {
		t.Errorf("%s to %s: %d MB, %.200s", name, path, used, got)
	}
}
