package httpapi

import (
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// What an app shows is looked for word by word: a list far longer than any
// app sends is not taken apart first.
func TestWhatAnAppShowsIsReadWordByWord(t *testing.T) {
	r := httptest.NewRequest("GET", "/api/v1/artifacts/a_1", nil)
	r.Header.Set(spec.HeaderAppShows, strings.Repeat("a,", 1<<19)+" "+spec.ShowsAuthors+" ")
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	authors, other := showsAuthors(r), shows(r, "nothing")
	runtime.ReadMemStats(&after)
	if !authors || other {
		t.Errorf("authors %v, a word that is not there %v", authors, other)
	}
	if n := after.TotalAlloc - before.TotalAlloc; n > 100_000 {
		t.Errorf("%d bytes of memory to find a word", n)
	}
}
