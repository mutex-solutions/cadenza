package harness

import (
	"crypto/sha256"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/app"
	"github.com/mutex-solutions/cadenza/internal/bench/sqlcount"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestCopyStatements(t *testing.T) {
	t.Run("SQLite", func(t *testing.T) { copyStatements(t, "sqlite:"+t.TempDir()+"/copies.db") })
	t.Run("Postgres", func(t *testing.T) { copyStatements(t, sharingPostgres(t)) })
}

func copyStatements(t *testing.T, path string) {
	p, people, _, _ := statementProbe(t, path)
	ctx := t.Context()
	member := people[0].token
	var host spec.ShareHost
	p.post(member, "share-hosts/here", nil, &host)
	id := copyDrawing(t, p, member)
	run := func(route string, body any) map[string]int {
		t.Helper()
		call := traceCall()
		if err := serveDirect(sqlcount.WithCall(ctx, &call.Call), p.h, Call{Method: "POST", Token: member, Path: "/api/v1/artifacts/" + id + "/" + route, Body: body}); err != nil {
			t.Fatal(err)
		}
		logSQL(t, route, call)
		counts := map[string]int{}
		for _, e := range call.executions() {
			counts[statementName(e.SQL)]++
		}
		return counts
	}
	send := run("send", spec.SendInput{HostID: host.ID, To: "@reader1", SendID: "send-once"})
	link := run("copy-links", spec.CopyLinkInput{HostID: host.ID, SendID: "link-once"})
	page := run("copies", spec.PublishInput{HostID: host.ID, SendID: "page-once"})
	for route, counts := range map[string]map[string]int{"send": send, "link": link, "page": page} {
		if n := counts["CopyRecords"]; n != 2 {
			t.Errorf("%s: %d file batches, want one outbound and one inbound", route, n)
		}
		if n := counts["GetFile"] + counts["FilePending"]; n != 0 {
			t.Errorf("%s: %d single file reads, want none", route, n)
		}
	}
	if n := send["IsContact"] + send["IsBlocked"] + send["Standing"]; n != 1 {
		t.Errorf("contact and block took %d statements, want one", n)
	}
	hour := send["CountSendsSince"] + send["CountPersonCopiesSince"] + send["CountToldSince"] + send["CountPageInvitesSince"] + send["CountGivenByHandleSince"] + send["CountMailedLinksSince"]
	if hour != 1 {
		t.Errorf("hourly limit took %d statements, want one", hour)
	}
	if !strings.HasPrefix(path, "sqlite:") {
		if n := send["SELECT pg_advisory_xact_lock($1::bigint)"]; n != 2 {
			t.Errorf("got %d account locks, want one per sending and receiving transaction", n)
		}
	}
	if n := send["ListReceived"]; n != 1 {
		t.Errorf("ListReceived ran %d times, want once", n)
	}
	if n := send["ListPagesFrom"]; n != 0 {
		t.Errorf("send read public pages %d times, want none", n)
	}
}

func copyDrawing(t *testing.T, p readProbe, token string) string {
	d := uploadDrawing(t, p, token, "Plan")
	var made spec.PublishOutput
	p.post(token, "artifacts/drawings", spec.DrawingNewInput{Title: "Plan", DrawingInput: d}, &made)
	return made.ArtifactID
}

func uploadDrawing(t *testing.T, p readProbe, token, text string) spec.DrawingInput {
	put := func(n, typ, b string) media.FileRef {
		f := media.FileRef{Name: n, Type: typ, Size: int64(len(b)), SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(b)))}
		var up spec.UploadResponse
		p.post(token, "uploads", spec.UploadRequest{Files: []media.FileRef{f}}, &up)
		for _, u := range up.Uploads {
			r := httptest.NewRequest(u.Method, u.URL, strings.NewReader(b))
			for k, v := range u.Headers {
				r.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()
			p.h.ServeHTTP(rec, r)
			if rec.Code >= 300 {
				t.Fatal(rec.Code)
			}
		}
		return f
	}
	views := spec.DrawingViews{
		PNG:     put("map.png", media.TypePNG, "picture"+text),
		SVG:     put("map.svg", media.TypeOctetStream, "<svg>"+text+"</svg>"),
		SVGDark: put("dark.svg", media.TypeOctetStream, "<svg><g/>"+text+"</svg>"),
		Box:     []float64{0, 0, 20, 20},
	}
	scene := `{"type":"excalidraw","elements":[{"id":"a","type":"text","text":"` + text + `"}]}`
	ref := put("plan.excalidraw", media.TypeOctetStream, scene)
	return spec.DrawingInput{DrawingViews: views, File: ref}
}

func statementProbe(t *testing.T, path string) (readProbe, []sharingAccount, string, string) {
	ctx := t.Context()
	people, agent, machine := readAccounts(t, path, 1)
	counter := sqlcount.New(time.Second)
	dir := t.TempDir()
	cfg, err := app.LoadConfig(func(k string) string {
		return map[string]string{"CADENZA_DATA_DIR": dir, "CADENZA_PUBLIC_URL": exchangeURL, "CADENZA_MODE": "public", "CADENZA_DATABASE": path}[k]
	})
	if err != nil {
		t.Fatal(err)
	}
	s, err := app.New(ctx, cfg, "bench", slog.New(slog.DiscardHandler), app.WithDriverWrapper(countPrepared(counter)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	p := readProbe{t, s.Handler(), counter}
	return p, people, agent, machine
}
