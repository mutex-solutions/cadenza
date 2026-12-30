package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/cli/prepare"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// storageAt is file storage apart from the server, and how often it was called.
func storageAt(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = io.Copy(io.Discard, r.Body)
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, "bytes")
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

// filesAt makes the server say that its files are at places.
func (f *fakeAPI) filesAt(places ...string) {
	f.answer("GET /api/v1/version", spec.Version{Server: "1", LinksAt: &spec.LinkPlaces{Files: places, Pages: []string{}}})
}

// transfers are the ways this program follows a link to a file. Each makes f
// give link for one, runs a command and returns it.
var transfers = map[string]func(f *fakeAPI, link string) *fakeRun{
	"post": func(f *fakeAPI, link string) *fakeRun {
		f.handle("POST /api/v1/uploads", func(w http.ResponseWriter, _ *http.Request) {
			var in spec.UploadRequest
			f.body("POST /api/v1/uploads", &in)
			var out spec.UploadResponse
			for _, file := range in.Files {
				out.Uploads = append(out.Uploads, spec.Upload{SHA256: file.SHA256, URL: link, Method: http.MethodPut})
			}
			_ = json.NewEncoder(w).Encode(out)
		})
		f.answer("POST /api/v1/posts", spec.ShowOutput{PostID: "p_1", ThreadID: "t_1", Version: 1})
		path := filepath.Join(f.t.TempDir(), "page.html")
		must(f.t, os.WriteFile(path, []byte("<p>Hello"), 0o600))
		return f.run("", "post", "--title", "One", path)
	},
	"files": func(f *fakeAPI, link string) *fakeRun {
		f.answer("GET /api/v1/replies/r_1/files", spec.ReplyFiles{ReplyID: "r_1", Files: sentFile(link)})
		return f.run("", "files", "r_1")
	},
	"open": func(f *fakeAPI, link string) *fakeRun {
		sha := shaOf("bytes")
		f.handle("GET "+openPath, func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, `{"artifact":{"id":"`+openID+`","title":"Plan"},"version":1,"posts":[{"id":"p_1","seq":1,"title":"Plan",`+
				`"attachments":[{"file":{"sha256":"`+sha+`","name":"a.txt","type":"text/plain","size":5}}],"created_at":1}]}`)
		})
		f.answer("GET /api/v1/files/"+sha, spec.FileURL{URL: link})
		f.answer("POST /api/v1/responses/ack", map[string]bool{"ok": true})
		return f.run("", "open", openID)
	},
}

func sentFile(link string) []spec.ResponseFile {
	return []spec.ResponseFile{{FileRef: media.FileRef{Name: "a.txt"}, URL: link}}
}

// A file is sent to and read from only the places the server names. Here each
// is on this computer, as at home: a private address it names is one too.
func TestFilesGoOnlyWhereTheServerNamesAPlace(t *testing.T) {
	for name, transfer := range transfers {
		t.Run(name, func(t *testing.T) {
			storage, calls := storageAt(t)
			f := newFakeAPI(t)
			f.filesAt(f.srv.URL, "https://files.example")
			res := transfer(f, storage.URL+"/file")
			said := res.errOut.String()
			if res.code == 0 || calls.Load() != 0 {
				t.Fatalf("a place it doesn't name: exit %d, %d calls there: %s", res.code, calls.Load(), said)
			}
			if !strings.Contains(said, "refused a link to a file at "+storage.URL+":") || !strings.Contains(said, `"fix":"ask the server's admin`) ||
				strings.Count(said, "\n") != 1 {
				t.Errorf("the refusal says %q", said)
			}

			f.filesAt(storage.URL)
			if res := transfer(f, storage.URL+"/file"); res.code != 0 || calls.Load() != 1 {
				t.Errorf("the place it names: exit %d, %d calls there: %s", res.code, calls.Load(), &res.errOut)
			}
		})
	}
}

// The address this program is paired with is always the server's own, and a
// server from before they named places works as it did.
func TestFilesAtThePairedServerAndOfOlderServers(t *testing.T) {
	for name, transfer := range transfers {
		t.Run(name, func(t *testing.T) {
			f := newFakeAPI(t)
			f.filesAt("https://files.example")
			f.handle("PUT /file", func(http.ResponseWriter, *http.Request) {}) // storage says nothing more
			f.handle("GET /file", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "bytes") })
			if res := transfer(f, f.srv.URL+"/file"); res.code != 0 || f.called("PUT /file")+f.called("GET /file") != 1 {
				t.Errorf("the paired server: exit %d: %s", res.code, &res.errOut)
			}
			storage, calls := storageAt(t)
			f.answer("GET /api/v1/version", map[string]any{"server": "0.3.5"})
			if res := transfer(f, storage.URL+"/file"); res.code != 0 || calls.Load() != 1 {
				t.Errorf("an older server: exit %d, %d calls: %s", res.code, calls.Load(), &res.errOut)
			}
		})
	}
}

// An answer whose file is somewhere else is still given, and picked up, so it
// doesn't hold up the inbox.
func TestInboxGivesAnAnswerWhoseFileIsRefused(t *testing.T) {
	storage, calls := storageAt(t)
	f := newFakeAPI(t)
	f.filesAt(f.srv.URL)
	f.answer("GET /api/v1/responses", spec.ResponsesOutput{Items: []spec.Response{{ID: "r_1", Text: "Yes, go on", Files: sentFile(storage.URL + "/file")}}})
	f.answer("POST /api/v1/responses/ack", map[string]bool{"ok": true})
	res := f.run("", "inbox")
	if res.code != 0 || calls.Load() != 0 || f.called("POST /api/v1/responses/ack") != 1 || !strings.Contains(res.out.String(), "Yes, go on") {
		t.Fatalf("exit %d, %d calls there: %s %s", res.code, calls.Load(), &res.out, &res.errOut)
	}
	if said := res.errOut.String(); !strings.Contains(said, "refused a link to a file at "+storage.URL) || strings.Count(said, "\n") != 1 {
		t.Errorf("the warning is %q", said)
	}
}

// Every upload is looked at before the first file is sent.
func TestNoFileIsSentWhenOneWouldGoElsewhere(t *testing.T) {
	storage, calls := storageAt(t)
	f := newFakeAPI(t)
	f.filesAt(storage.URL)
	path := filepath.Join(t.TempDir(), "a.txt")
	must(t, os.WriteFile(path, []byte("bytes"), 0o600))
	file := func(sha string) prepared {
		return prepared{Prepared: &prepare.Prepared{Path: path, File: media.FileRef{SHA256: sha, Size: 5}}}
	}
	f.answer("POST /api/v1/uploads", spec.UploadResponse{Uploads: []spec.Upload{
		{SHA256: "a", URL: storage.URL + "/a"}, {SHA256: "b", URL: "http://127.0.0.1:1/b"}}})
	c := &client{a: &App{HTTP: http.DefaultClient}, server: f.srv.URL, sessionKey: "k"}
	if _, err := c.upload(t.Context(), []prepared{file("a"), file("b")}); !kernel.Is(err, kernel.KindInvalid) || calls.Load() != 0 {
		t.Errorf("%d files were sent: %v", calls.Load(), err)
	}
}

// A place counts by its scheme, host and port, as an address may be written.
func TestAPlaceIsItsSchemeHostAndPort(t *testing.T) {
	c := &client{server: "https://api.test"}
	at := &spec.LinkPlaces{Files: []string{"https://Files.test:443", "http://192.168.1.5:9000", "", "::"}}
	c.a = &App{HTTP: &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
		b, err := json.Marshal(spec.Version{LinksAt: at})
		return agentResponse(string(b)), err
	})}}
	for link, ok := range map[string]bool{
		"https://files.test/x?sig=1":   true,
		"HTTPS://FILES.test:443/x":     true,
		"http://192.168.1.5:9000/x":    true,
		"https://api.test:443/x":       true,
		"http://files.test/x":          false,
		"http://files.test:443/x":      false,
		"https://192.168.1.5:9000/x":   false,
		"https://files.test:8443/x":    false,
		"https://files.test.other.x/x": false,
		"https://files.test@other.x/x": false,
		"http://192.168.1.5/x":         false,
		"http://169.254.169.254/x":     false,
		"http://api.test/x":            false,
		"/x":                           false,
		"":                             false,
		"http://[::1/x":                false,
	} {
		if err := c.checkFileLink(t.Context(), link); (err == nil) != ok {
			t.Errorf("%q: %v", link, err)
		}
	}
}

// A command may wait for days: the server is asked again before a link is
// refused. While it can't answer nothing is refused for good, nor followed.
func TestAServerMayMoveItsFilesWhileACommandWaits(t *testing.T) {
	f := newFakeAPI(t)
	f.filesAt("https://old.example")
	c := &client{a: &App{HTTP: http.DefaultClient}, server: f.srv.URL}
	must(t, c.checkFileLink(t.Context(), "https://old.example/x"))
	f.filesAt("https://new.example")
	must(t, c.checkFileLink(t.Context(), "https://new.example/x"))
	for status, kind := range map[int]string{http.StatusServiceUnavailable: "unavailable", http.StatusTooManyRequests: "rate_limited",
		http.StatusForbidden: "forbidden", http.StatusInternalServerError: "internal"} {
		f.refuse("GET /api/v1/version", status, kind, "restarting", "")
		must(t, c.checkFileLink(t.Context(), "https://new.example/x"))
		must(t, c.checkFileLink(t.Context(), f.srv.URL+"/x"))
		unasked := &client{a: &App{HTTP: http.DefaultClient}, server: c.server}
		for who, c := range map[string]*client{"asked before": c, "never asked": unasked} {
			if err := c.checkFileLink(t.Context(), "https://old.example/x"); !kernel.Is(err, kernel.KindUnavailable) {
				t.Errorf("%d, %s: %v", status, who, err)
			}
		}
	}
	f.filesAt("https://new.example")
	if err := c.checkFileLink(t.Context(), "https://old.example/x"); !kernel.Is(err, kernel.KindInvalid) {
		t.Errorf("a place it named no more: %v", err)
	}
	f.refuse("GET /api/v1/version", http.StatusNotFound, "not_found", "no such page", "")
	older := &client{a: &App{HTTP: http.DefaultClient}, server: c.server}
	must(t, older.checkFileLink(t.Context(), "https://old.example/x"))
}

// An answer whose file can't be looked at for the moment stays in the inbox,
// and comes with its file once the server says where its files are.
func TestInboxKeepsAnAnswerWhileTheServerCantNameItsPlaces(t *testing.T) {
	storage, calls := storageAt(t)
	f := newFakeAPI(t)
	f.refuse("GET /api/v1/version", http.StatusServiceUnavailable, "unavailable", "restarting", "")
	f.answer("GET /api/v1/responses", spec.ResponsesOutput{Items: []spec.Response{{ID: "r_1", Text: "Yes, go on", Files: sentFile(storage.URL + "/file")}}})
	f.answer("POST /api/v1/responses/ack", map[string]bool{"ok": true})
	if res := f.run("", "inbox"); res.code == 0 || calls.Load() != 0 || f.called("POST /api/v1/responses/ack") != 0 {
		t.Fatalf("exit %d, %d calls there, picked up %d times: %s", res.code, calls.Load(), f.called("POST /api/v1/responses/ack"), &res.errOut)
	}
	f.filesAt(storage.URL)
	if res := f.run("", "inbox"); res.code != 0 || calls.Load() != 1 || f.called("POST /api/v1/responses/ack") != 1 || !strings.Contains(res.out.String(), "Yes, go on") {
		t.Fatalf("afterwards: exit %d, %d calls there: %s %s", res.code, calls.Load(), &res.out, &res.errOut)
	}
}

// A server that names its places no more is not from before it did: the last
// ones hold, for the next call of a running program too.
func TestTheLastPlacesHoldWhenAServerNamesNone(t *testing.T) {
	f := newFakeAPI(t)
	f.filesAt("https://files.example")
	a := &App{HTTP: http.DefaultClient}
	c := &client{a: a, server: f.srv.URL}
	must(t, c.checkFileLink(t.Context(), "https://files.example/x"))
	f.answer("GET /api/v1/version", map[string]any{"server": "1"})
	for who, c := range map[string]*client{"this call": c, "the next call": {a: a, server: f.srv.URL}} {
		for range 2 { // the answer that names none is remembered, and changes nothing
			if err := c.checkFileLink(t.Context(), "https://other.example/x"); !kernel.Is(err, kernel.KindUnavailable) {
				t.Errorf("%s, another place: %v", who, err)
			}
			for _, link := range []string{"https://files.example/x", f.srv.URL + "/x"} {
				if err := c.checkFileLink(t.Context(), link); err != nil {
					t.Errorf("%s, %s: %v", who, link, err)
				}
			}
		}
	}
	other := &client{a: a, server: "http://127.0.0.1:1", capabilities: &spec.Version{Server: "0.3.5"}}
	if err := other.checkFileLink(t.Context(), "https://other.example/x"); err != nil {
		t.Errorf("a server from before places were named: %v", err)
	}
	f.filesAt("https://other.example")
	must(t, c.checkFileLink(t.Context(), "https://other.example/x"))
}

// Files stay where the server named them last while a command runs: an upload
// to anywhere else isn't sent.
func TestNoFileIsSentAfterAServerNamesNoPlaces(t *testing.T) {
	storage, calls := storageAt(t)
	f := newFakeAPI(t)
	f.filesAt("https://files.example")
	path := filepath.Join(t.TempDir(), "a.txt")
	must(t, os.WriteFile(path, []byte("bytes"), 0o600))
	c := &client{a: &App{HTTP: http.DefaultClient}, server: f.srv.URL, sessionKey: "k"}
	must(t, c.checkFileLink(t.Context(), "https://files.example/x"))
	f.answer("GET /api/v1/version", map[string]any{"server": "1"})
	f.answer("POST /api/v1/uploads", spec.UploadResponse{Uploads: []spec.Upload{{SHA256: "a", URL: storage.URL + "/a"}}})
	file := prepared{Prepared: &prepare.Prepared{Path: path, File: media.FileRef{SHA256: "a", Size: 5}}}
	if _, err := c.upload(t.Context(), []prepared{file}); !kernel.Is(err, kernel.KindUnavailable) || calls.Load() != 0 {
		t.Errorf("%d files were sent: %v", calls.Load(), err)
	}
}
