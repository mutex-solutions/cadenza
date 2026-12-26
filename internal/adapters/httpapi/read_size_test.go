package httpapi_test

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A library with 500 artifacts. The last has 30 versions, one question,
// 200 comments and twenty distinct pictures (file references, not inline).
func readingAccount(t *testing.T) (http.Handler, string, string) {
	e := testkit.New(t)
	owner, token := e.Owner(t)
	_, agent := e.Session(t, e.Machine(t, "Desk"), "reading")
	var pictures [20]media.FileRef
	for i := range pictures {
		pictures[i] = e.UploadAs(t, agent, "screen.webp", media.TypeWebP, []byte(fmt.Sprintf("picture %d", i)))
	}
	var post library.ShowOutput
	for i := range 529 {
		if i < 500 {
			post = library.ShowOutput{}
		}
		ref := &pictures[i%len(pictures)]
		in := library.ShowInput{ThreadID: post.ThreadID, NewThread: i < 500, Title: fmt.Sprintf("Screen review %d", i), RetryID: fmt.Sprintf("r%d", i), Summary: "Check the spacing around the controls.", Attachments: []library.AttachmentInput{{File: ref}}}
		var err error
		post, err = e.Library.Show(t.Context(), agent, in)
		if err != nil {
			t.Fatalf("post %d: %v", i, err)
		}
	}
	_, err := e.Library.Ask(t.Context(), agent, library.AskInput{PostID: post.PostID, Text: "Ready?", Choices: []string{"Yes", "No"}, RetryID: "q1"})
	if err != nil {
		t.Fatal(err)
	}
	for i := range 200 {
		_, err = e.Library.AddReply(t.Context(), owner, library.ReplyInput{PostID: post.PostID, Kind: spec.ReplyNote, Text: fmt.Sprintf("Move button %d to the left.", i)})
		if err != nil {
			t.Fatal(err)
		}
	}
	return testAPI(e, nil), token, post.ThreadID
}

type readLimit struct {
	name, query string
	wire, plain int
}

// Body budgets for a single pass through the named reads, without HTTP headers.
// Leave room for differences in compression of random ids.
var readingScreens = []struct {
	name  string
	wire  int
	calls []readLimit
}{
	{"sync", 14000, []readLimit{
		{"threads", "?ids=true", 13500, 17000},
		{"events", "?after=0&latest=true", 50, 50},
	}},
	{"start", 900, []readLimit{
		{"version", "", 750, 750},
		{"me", "", 200, 200},
	}},
	{"library", 4500, []readLimit{
		{"library", "?limit=50&sessions=true&originals=true", 4000, 32500},
		{"drafts", "", 100, 100},
		{"shared", "", 200, 200},
	}},
	{"artifact", 9500, []readLimit{
		{"thread-view", "", 9000, 78000},
		{"artifact-access", "", 500, 500},
	}},
	{"latest", 1600, []readLimit{
		{"thread-view", "?view=latest", 1600, 1600},
	}},
	{"heading", 600, []readLimit{
		{"thread-view", "?view=summary", 600, 600},
	}},
	{"people and links", 800, []readLimit{
		{"people", "", 300, 300},
		{"sharing", "", 300, 300},
		{"artifact-copies", "", 300, 300},
		{"share-hosts", "", 300, 300},
		{"mutes", "", 300, 300},
	}},
	{"settings", 2200, []readLimit{
		{"machines", "", 600, 600},
		{"sessions", "", 800, 800},
		{"access", "", 600, 600},
		{"access-requests", "", 200, 200},
		{"publish-requests", "", 200, 200},
		{"retention", "", 200, 200},
		{"pictures", "", 200, 200},
		{"passkeys", "", 200, 200},
		{"devices", "", 200, 200},
		{"trusted-devices", "", 200, 200},
		{"signin-devices", "", 500, 500},
		{"signin-settings", "", 500, 500},
	}},
	{"sign-in", 3000, []readLimit{
		{"trusted-device-requests", "", 200, 200},
		{"signin-methods", "", 1000, 1000},
		{"security-log", "", 2000, 2000},
	}},
	{"publishing", 1000, []readLimit{
		{"agent-links", "", 200, 200},
		{"agent-publishing", "", 500, 500},
	}},
	{"notifications", 300, []readLimit{
		{"notifications", "", 50, 50},
		{"notification-settings", "", 200, 200},
		{"push-config", "", 100, 100},
	}},
}

func TestReadingBytes(t *testing.T) {
	api, token, id := readingAccount(t)
	for _, screen := range readingScreens {
		total := 0
		var sizes []string
		for _, c := range screen.calls {
			endpoint, ok := spec.Lookup(c.name)
			if !ok {
				t.Fatal(c.name)
			}
			path := strings.ReplaceAll(endpoint.Path, "{id}", id) + c.query
			wire, body := readBody(t, api, path, token, "br, gzip")
			total += wire
			sizes = append(sizes, fmt.Sprintf("%s%s=%d", c.name, c.query, wire))
			if c.name == "threads" || c.name == "events" {
				checkSyncRows(t, api, token, c.name, body)
			}
			logReadingFields(t, screen.name, c, wire, body)
			if wire > c.wire || len(body) > c.plain {
				t.Errorf("%s %s%s: got %d/%d bytes, limit %d/%d", screen.name, c.name, c.query, wire, len(body), c.wire, c.plain)
			}
			if c.name == "thread-view" || c.name == "library" {
				plain, original := readBody(t, api, path, token, "gzip;q=0")
				if plain != len(original) || !bytes.Equal(original, body) {
					t.Errorf("%s: encoding changed content", path)
				}
				checkReadingRows(t, c, body)
			}
		}
		if total > screen.wire {
			t.Errorf("%s: %d bytes exceeds %d; calls: %v", screen.name, total, screen.wire, sizes)
		}
	}
}

func checkReadingRows(t *testing.T, c readLimit, body []byte) {
	if c.name == "library" {
		var p spec.LibraryPage
		if json.Unmarshal(body, &p) != nil || p.Counts == nil || p.Counts.Total != 500 || len(p.Items) != 50 {
			t.Fatal("expected 50 of 500 rows")
		}
		return
	}
	checkThreadHistory(t, c, body)
}

func checkThreadHistory(t *testing.T, c readLimit, body []byte) {
	var v spec.ThreadView
	if json.Unmarshal(body, &v) != nil || v.Thread.Title == "" || v.Thread.Status == "" {
		t.Fatal("missing heading")
	}
	if c.query == "?view=latest" {
		if len(v.Posts) != 1 || v.Posts[0].Seq != 30 || len(v.Replies)+len(v.Questions) != 0 {
			t.Error("expected only version 30")
		}
		return
	}
	if c.query != "" {
		if len(v.Posts)+len(v.Replies)+len(v.Questions) != 0 {
			t.Error("heading includes history")
		}
		return
	}
	if len(v.Posts) != 30 || len(v.Replies) != 200 || len(v.Questions) != 1 {
		t.Fatal("full history missing")
	}
}

func readBody(t *testing.T, api http.Handler, path, token, accept string) (int, []byte) {
	req := httptest.NewRequest("GET", path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept-Encoding", accept)
	rec := httptest.NewRecorder()
	api.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
	}
	wire := rec.Body.Len()
	if rec.Header().Get("Content-Encoding") == "" {
		return wire, rec.Body.Bytes()
	}
	if !strings.Contains(strings.Join(rec.Header().Values("Vary"), ","), "Accept-Encoding") {
		t.Error("missing Vary")
	}
	z, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	data, err := io.ReadAll(z)
	if err != nil {
		t.Fatal(err)
	}
	return wire, data
}

// Old clients still get the complete summaries and every event in order.
func checkSyncRows(t *testing.T, api http.Handler, token, name string, body []byte) {
	if name == "threads" {
		_, raw := readBody(t, api, "/api/v1/threads", token, "")
		var all spec.ThreadList
		var small spec.ThreadList
		if json.Unmarshal(raw, &all) != nil || len(all.Threads) != 500 || all.Threads[0].Title == "" {
			t.Fatal("missing summaries")
		}
		if json.Unmarshal(body, &small) != nil || len(small.IDs) != 500 {
			t.Error("missing inbox ids")
			return
		}
		for i, row := range all.Threads {
			if row.ID != small.IDs[i] {
				t.Fatal("inbox order changed")
			}
		}
		return
	}
	checkEventCursor(t, api, token, body)
}

func checkEventCursor(t *testing.T, api http.Handler, token string, body []byte) {
	last, total := int64(0), 0
	for {
		_, raw := readBody(t, api, fmt.Sprintf("/api/v1/events?after=%d", last), token, "")
		var page spec.EventList
		if json.Unmarshal(raw, &page) != nil {
			t.Fatal("invalid event page")
		}
		total += len(raw)
		if page.Last == last {
			break
		}
		last = page.Last
		if len(page.Events) < 500 {
			break
		}
	}
	t.Logf("full change log: %d bytes, last %d", total, last)
	var latest spec.EventList
	if json.Unmarshal(body, &latest) != nil || last == 0 || latest.Last != last || len(latest.Events) != 0 {
		t.Error("expected only the latest cursor")
	}
}

func logReadingFields(t *testing.T, screen string, c readLimit, wire int, body []byte) {
	var fields map[string]any
	if err := json.Unmarshal(body, &fields); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for k, v := range fields {
		if a, ok := v.([]any); ok {
			k += fmt.Sprintf("[%d]", len(a))
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	t.Logf("%s %s%s %d/%d %v", screen, c.name, c.query, wire, len(body), keys)
}
