package hostclient

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// source is a server that answers POST with answer and says at links_at where
// its links point; at "" it is from before servers said so.
func source(t *testing.T, at string, answer any) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == pathVersion {
			if at == "" {
				at = "null"
			}
			_, _ = w.Write([]byte(`{"server":"1","mode":"public","links_at":` + at + `}`))
			return
		}
		_ = json.NewEncoder(w).Encode(answer)
	}))
	t.Cleanup(srv.Close)
	return srv
}

const named = `{"files":["https://files.test"],"pages":["https://api.test","https://App.test:443"]}`

// A source that says where its pages are gives links only there.
func TestKeepsACopysLinkOnlyWhereItsSourceHasPages(t *testing.T) {
	for link, want := range map[string]struct{ old, now bool }{
		"https://api.test/p/x":         {true, true},
		"https://app.test/s/x":         {true, true},
		"https://other.test/p/x":       {true, false},
		"http://api.test/p/x":          {true, false},
		"https://api.test:8443/p/x":    {true, false},
		"https://files.test/p/x":       {true, false},
		"https://api.test.other.x/p/x": {true, false},
		"https://api.test/login":       {false, false},
	} {
		for at, keep := range map[string]bool{"": want.old, named: want.now} {
			srv := source(t, at, sharing.IncomingCopyOutput{ID: "c_1", Link: link, State: "public"})
			got, err := New(nil, "test").Create(context.Background(), sharing.Conn{URL: srv.URL + "/"}, sharing.IncomingCopy{})
			if err != nil || (got.Link == link) != keep || (got.Link == "") == keep {
				t.Errorf("%s from a source that says %q: kept %q (%v)", link, at, got.Link, err)
			}
		}
	}
	srv := source(t, named, nil)
	if got := New(nil, "test").pageLink(context.Background(), srv.URL, srv.URL+"/p/x"); got == "" {
		t.Error("a page at the source's own address is its page, whatever it names")
	}
}

// The address to confirm a connection at is the source's /connect page.
func TestConfirmsAConnectionOnlyAtTheSource(t *testing.T) {
	for link, want := range map[string]struct{ old, now bool }{
		"https://app.test/connect?code=A":        {true, true},
		"https://other.test/connect?code=A":      {true, false},
		"https://app.test/login":                 {false, false},
		"https://app.test/disconnect":            {false, false},
		"https://a:b@app.test/connect":           {false, false},
		"cadenza://add-source?url=/connect":      {false, false},
		"javascript:x()//connect":                {false, false},
		"/connect?code=A":                        {false, false},
		"":                                       {false, false},
		"https://app.test@other.test/connect":    {false, false},
		"https://other.test/x?https://app.test/": {false, false},
	} {
		for at, take := range map[string]bool{"": want.old, named: want.now} {
			srv := source(t, at, connRequestAnswer{ID: "cr_1", Code: "A", ConfirmURL: link})
			got, err := New(nil, "test").RequestConnection(context.Background(), srv.URL, "Home")
			if take && (err != nil || got.ConfirmURL != link) || !take && !kernel.Is(err, kernel.KindUnavailable) {
				t.Errorf("%q from a source that says %q: %q (%v)", link, at, got.ConfirmURL, err)
			}
		}
	}
}

// A copy's files go only to the source or the file storage it names, and are
// not sent on from there.
func TestUploadsOnlyToTheSourcesStorage(t *testing.T) {
	storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	defer storage.Close()
	own := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("bytes")) }))
	defer own.Close()
	send := func(at string) error {
		srv := source(t, at, files.UploadResponse{Uploads: []files.Upload{{SHA256: "ab", URL: storage.URL + "/put", Method: http.MethodPut}}})
		_, err := New(nil, "test").Upload(context.Background(), sharing.Conn{URL: srv.URL},
			[]sharing.FileSource{{Ref: media.FileRef{SHA256: "ab"}, URL: own.URL}})
		return err
	}
	if err := send(""); err != nil {
		t.Errorf("an older source: %v", err)
	}
	if err := send(`{"files":["` + storage.URL + `"],"pages":[]}`); err != nil {
		t.Errorf("the storage it names: %v", err)
	}
	if err := send(named); err == nil || !strings.Contains(err.Error(), "somewhere else") {
		t.Errorf("another place: %v", err)
	}
}
