package hostclient

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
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
	if got, err := New(nil, "test").pageLink(context.Background(), srv.URL, srv.URL+"/p/x"); got == "" || err != nil {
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

// flaky is a source whose links_at is at, until quiet is set: then
// /api/v1/version answers with that status and nothing else.
func flaky(t *testing.T, at string, answer any) (srv *httptest.Server, quiet *atomic.Int32) {
	t.Helper()
	quiet = &atomic.Int32{}
	says := source(t, at, answer)
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s := quiet.Load(); s != 0 && r.URL.Path == pathVersion {
			w.WriteHeader(int(s))
			return
		}
		says.Config.Handler.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv, quiet
}

// While a source doesn't say where its places are, a copy's link and its
// files are taken only at the places it named last, and at its own address.
func TestASourceThatDoesNotSayKeepsThePlacesItNamedLast(t *testing.T) {
	ctx := context.Background()
	for _, status := range []int32{http.StatusInternalServerError, http.StatusNotFound, http.StatusNoContent} {
		for link, want := range map[string]struct{ asked, never bool }{
			"https://app.test/p/x":   {true, false},
			"https://other.test/p/x": {false, false},
		} {
			for _, asked := range []bool{true, false} {
				srv, quiet := flaky(t, named, sharing.IncomingCopyOutput{ID: "c_1", Link: link, State: "public"})
				c, conn := New(nil, "test"), sharing.Conn{URL: srv.URL}
				if asked {
					if _, err := c.Create(ctx, conn, sharing.IncomingCopy{}); err != nil {
						t.Fatal(err)
					}
				}
				quiet.Store(status)
				keep := want.never
				if asked {
					keep = want.asked
				}
				got, err := c.Create(ctx, conn, sharing.IncomingCopy{ID: "sc_1"})
				if keep && (err != nil || got.Link != link) {
					t.Errorf("%d, asked %v: %s was not taken: %q %v", status, asked, link, got.Link, err)
				}
				// Not confirmed, so that sending again gets the link.
				if !keep && (got.Link != "" || !kernel.Is(err, kernel.KindUnavailable)) {
					t.Errorf("%d, asked %v: %s was taken: %q %v", status, asked, link, got.Link, err)
				}
				if got, err := c.Update(ctx, conn, "c_1", sharing.IncomingCopy{}); err != nil || (got.Link == link) != keep {
					t.Errorf("%d, asked %v: an update of %s: %q %v", status, asked, link, got.Link, err)
				}
				uploadsWhileQuiet(t, c, srv.URL, status, asked)
			}
		}
	}
}

// uploadsWhileQuiet checks where files go while the source at api doesn't say:
// to the storage it named only when it was asked before.
func uploadsWhileQuiet(t *testing.T, c *Client, api string, status int32, asked bool) {
	t.Helper()
	up := []files.Upload{{SHA256: "ab", URL: "https://files.test/put"}}
	if err := c.checkUploads(context.Background(), api, up); (err == nil) != asked {
		t.Errorf("%d, asked %v: files to its storage: %v", status, asked, err)
	}
	up[0].URL = "https://other.test/put"
	if err := c.checkUploads(context.Background(), api, up); err == nil {
		t.Errorf("%d, asked %v: files went to another place", status, asked)
	}
	up[0].URL = api + "/put"
	if err := c.checkUploads(context.Background(), api, up); err != nil {
		t.Errorf("%d, asked %v: files to its own address: %v", status, asked, err)
	}
}

// A source that moved its places is asked again before a link is refused.
func TestASourceThatMovedIsAskedAgain(t *testing.T) {
	c := New(nil, "test")
	u, _ := url.Parse("https://new.test/p/x")
	srv := source(t, `{"files":[],"pages":["https://new.test"]}`, nil)
	c.places.keep(srv.URL, &linkPlaces{Pages: []string{"https://app.test"}})
	if err := c.isOf(context.Background(), srv.URL, u, pagesOf); err != nil {
		t.Errorf("the place it moved to: %v", err)
	}
}

// Anybody can type an address, so only so many are remembered.
func TestRemembersOnlySoManySources(t *testing.T) {
	var m knownPlaces
	for i := range 3 * maxKnownPlaces {
		m.keep(strconv.Itoa(i), &linkPlaces{})
	}
	if len(m.by) != maxKnownPlaces {
		t.Errorf("remembers %d", len(m.by))
	}
	if _, ok := m.last(strconv.Itoa(3*maxKnownPlaces - 1)); !ok {
		t.Error("the newest is forgotten")
	}
	m.keep("long", &linkPlaces{Files: []string{strings.Repeat("x", maxKnownLength+1)}})
	if _, ok := m.last("long"); ok {
		t.Error("a long answer is remembered")
	}
}

// A server leaves the field out also when it can't tell just now. One that
// never had it is from before, and is taken at its word all along.
func TestASourceThatLeavesItsPlacesOut(t *testing.T) {
	ctx := context.Background()
	u, _ := url.Parse("https://other.test/p/x")
	srv, quiet := flaky(t, "", nil)
	c := New(nil, "test")
	if err := c.isOf(ctx, srv.URL, u, pagesOf); err != nil {
		t.Errorf("an older source: %v", err)
	}
	quiet.Store(http.StatusInternalServerError)
	if err := c.isOf(ctx, srv.URL, u, pagesOf); err != nil {
		t.Errorf("an older source that doesn't answer now: %v", err)
	}
	quiet.Store(0)
	c.places.keep(srv.URL, &linkPlaces{Pages: []string{"https://app.test"}})
	if err := c.isOf(ctx, srv.URL, u, pagesOf); !kernel.Is(err, kernel.KindUnavailable) {
		t.Errorf("a source that named its places before: %v", err)
	}
	app, _ := url.Parse("https://app.test/p/x")
	if err := c.isOf(ctx, srv.URL, app, pagesOf); err != nil {
		t.Errorf("the place it named: %v", err)
	}
}
