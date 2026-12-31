package app

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The server itself has the page of a link to a counter-notice.
func TestTheServerAnswersCounterNoticeLinks(t *testing.T) {
	srv := httptest.NewServer(newServer(t).Handler())
	defer srv.Close()
	res, err := srv.Client().Get(srv.URL + "/notice/nope")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != http.StatusNotFound || !strings.Contains(string(body), "Nothing here") {
		t.Fatalf("%d %s %v", res.StatusCode, body, err)
	}
}
