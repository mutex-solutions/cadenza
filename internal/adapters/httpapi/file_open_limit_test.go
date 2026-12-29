package httpapi_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Opening files is limited for each account, also when one is refused; another
// account goes on.
func TestOpeningFilesIsLimitedForAnAccount(t *testing.T) {
	w := newTogetherAt(t)
	in := spec.OpenFileInput{File: media.FileRef{SHA256: strings.Repeat("a", 64), Size: 1, Type: media.TypeOctetStream, Name: "a.cadenza"}}
	open := func(token string) int {
		code, _ := w.call(t, "POST", "/api/v1/artifact-files/open", token, in, nil)
		return code
	}
	for i := range 60 {
		if code := open(w.anaToken); code != http.StatusBadRequest {
			t.Fatalf("file %d: %d", i+1, code)
		}
	}
	if code := open(w.anaToken); code != http.StatusTooManyRequests {
		t.Errorf("one too many: %d", code)
	}
	if code := open(w.maiToken); code != http.StatusBadRequest {
		t.Errorf("another account: %d", code)
	}
}
