package harness

// Measure one agent exchange against the real handlers. Only the transport
// is in memory: even the local tools run through the CLI's stdio server.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/tiktoken-go/tokenizer"

	"github.com/mutex-solutions/cadenza/internal/app"
	"github.com/mutex-solutions/cadenza/internal/bench/sqlcount"
	"github.com/mutex-solutions/cadenza/internal/cli"
	"github.com/mutex-solutions/cadenza/internal/guide"
	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

const exchangeURL = "https://bench.example.com"

type exchange struct {
	readProbe
	dir, via     string
	calls, bytes atomic.Int64
	agent        mcpAgent
	enc          tokenizer.Codec
	seen         map[string]bool
}

func (x *exchange) RoundTrip(r *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	r = r.Clone(r.Context())
	r.RemoteAddr = "127.0.0.1:40000"
	x.h.ServeHTTP(w, r)
	x.calls.Add(1)
	x.bytes.Add(int64(w.Body.Len()))
	return w.Result(), nil
}

func (x *exchange) app(out io.Writer) *cli.App {
	return &cli.App{Version: "bench", ConfigDir: x.dir, Home: x.dir, Cwd: x.dir, JSON: true, HTTP: &http.Client{Transport: x}, Stdout: out, Stdin: strings.NewReader(""), Stderr: io.Discard, Getenv: func(k string) string {
		return map[string]string{"CADENZA_AGENT": "codex", "CADENZA_SESSION": "reader"}[k]
	}}
}

func (x *exchange) start(key, machine string) {
	t := x.t
	if x.via != "remote" {
		for name, value := range map[string]string{"config.json": `{"server":"` + exchangeURL + `","machine_id":"bench","machine_name":"desk"}`, "machine.key": machine} {
			if err := os.WriteFile(filepath.Join(x.dir, name), []byte(value), 0600); err != nil {
				t.Fatal(err)
			}
		}
		if code := x.app(io.Discard).Run([]string{"mcp", "--remote"}); code != 0 {
			t.Fatalf("warm session: %d", code)
		}
	}
	if x.via == "cli" {
		x.measure("guide", func() string { return guide.Body() })
		return
	}
	var transport mcp.Transport
	if x.via == "remote" {
		transport = &mcp.StreamableClientTransport{Endpoint: exchangeURL + "/api/mcp", DisableStandaloneSSE: true, HTTPClient: &http.Client{Transport: mcpAuth{key, x}}}
	} else {
		input, send := io.Pipe()
		recv, output := io.Pipe()
		a := x.app(output)
		a.Stdin = input
		done := make(chan int, 1)
		go func() { done <- a.Run([]string{"mcp"}); output.Close() }()
		t.Cleanup(func() {
			send.Close()
			recv.Close()
			if code := <-done; code != 0 {
				t.Errorf("stdio exit %d", code)
			}
		})
		transport = &mcp.IOTransport{Reader: recv, Writer: send}
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "codex-mcp-client", Version: "1"}, nil)
	cs, err := client.Connect(t.Context(), transport, &mcp.ClientSessionOptions{ProtocolVersion: "2025-06-18"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	x.agent.cs = cs
	x.measure("tools/list", func() string {
		list, err := cs.ListTools(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(list.Tools)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	})
}

func (x *exchange) measure(tool string, run func() string) string {
	x.t.Helper()
	x.calls.Store(0)
	x.bytes.Store(0)
	sql := x.counter.Statements()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	start := time.Now()
	text := run()
	took := time.Since(start)
	runtime.ReadMemStats(&after)
	sql = x.counter.Statements() - sql
	allocs := after.Mallocs - before.Mallocs
	tokens, err := x.enc.Count(text)
	if err != nil {
		x.t.Fatal(err)
	}
	x.t.Logf("%s %s: HTTP %d SQL %d bytes %d ms %.2f tokens %d allocs %d", x.via, tool, x.calls.Load(), sql, x.bytes.Load(), millis(took), tokens, allocs)
	if tool == "tools/list" && tokens > 3000 {
		x.t.Errorf("catalog: %d tokens, want <= 3000", tokens)
	}
	if x.via == "remote" {
		if x.calls.Load() != 1 || x.bytes.Load() == 0 || sql == 0 {
			x.t.Errorf("%s did not make one authenticated HTTP request", tool)
		}
		x.check(tool, sql, allocs)
	}
	return text
}

type args = map[string]any

func (x *exchange) run(tool string, in args, argv ...string) string {
	x.t.Helper()
	return x.measure(tool, func() string {
		if x.via == "cli" {
			var buf bytes.Buffer
			if code := x.app(&buf).Run(append([]string{tool}, argv...)); code != 0 && (tool != "wait" || code != spec.ExitStillOpen) {
				x.t.Fatalf("%s: exit %d: %.200s", tool, code, buf.String())
			}
			return buf.String()
		}
		text, err := x.agent.call(x.t.Context(), tool, in)
		if err != nil {
			x.t.Fatal(err)
		}
		return text
	})
}

func TestMCPExchange(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		for _, via := range []string{"remote", "stdio", "cli"} {
			t.Run(engine+"/"+via, func(t *testing.T) {
				dir := t.TempDir()
				path := "sqlite:" + filepath.Join(dir, "exchange.db")
				if engine == "postgres" {
					path = sharingPostgres(t)
				}
				people, key, machine := readAccounts(t, path, 1)
				counter := sqlcount.New(time.Second)
				cfg, err := app.LoadConfig(func(k string) string {
					return map[string]string{"CADENZA_DATA_DIR": dir, "CADENZA_PUBLIC_URL": exchangeURL, "CADENZA_MODE": "public", "CADENZA_DATABASE": path}[k]
				})
				if err != nil {
					t.Fatal(err)
				}
				srv, err := app.New(t.Context(), cfg, "bench", slog.New(slog.DiscardHandler), app.WithDriverWrapper(counter.Wrap))
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { srv.Close() })
				enc, err := tokenizer.Get(tokenizer.O200kBase)
				if err != nil {
					t.Fatal(err)
				}
				x := exchange{seen: map[string]bool{}, readProbe: readProbe{t, srv.Handler(), counter}, dir: t.TempDir(), via: via, enc: enc}
				note := x.sharedNote(people[0].token, people[1].token)
				x.start(key, machine)
				x.conversation(people[0].token, note)
				if via == "remote" {
					x.draw(key)
					for tool := range toolLimits {
						if !x.seen[tool] {
							t.Errorf("unmeasured tool: %s", tool)
						}
					}
				}
			})
		}
	}
}

func (x *exchange) sharedNote(member, owner string) string {
	var draft spec.DraftOutput
	x.post(owner, "drafts", spec.DraftInput{Title: "Plan", Body: "An idea"}, &draft)
	var pub spec.PublishOutput
	x.post(owner, "drafts/"+draft.ID+"/publish", nil, &pub)
	id := pub.ArtifactID
	x.post(owner, "artifacts/"+id+"/people", args{"to": "@reader0", "role": "edit"}, nil)
	x.post(member, "shared/"+id+"/decide", args{"decision": "once"}, nil)
	x.post(member, "access/level", spec.AccessLevelInput{Level: spec.LevelEverything}, nil)
	return id
}

func (x *exchange) conversation(owner, note string) {
	t := x.t
	qs := `[{"text":"Keep it?","choices":["yes","no"]}]`
	post := x.run("post", args{"title": "Plan", "template": "note", "data": args{"body": "Try it."}, "questions": json.RawMessage(qs)}, "--title", "Plan", "--template", "note", "--data", `{"body":"Try it."}`, "--ask", qs)
	var made spec.ShowOutput
	if json.Unmarshal([]byte(post), &made) != nil || len(made.QuestionIDs) != 1 {
		t.Fatalf("post: %.200s", post)
	}
	q := made.QuestionIDs[0]
	wait := func() string { return x.run("wait", args{"question_id": q, "seconds": 1}, q, "--timeout", "1s") }
	if os.Getenv("CADENZA_PERF") == "1" && !strings.Contains(wait(), `"open"`) {
		t.Fatal("question not open")
	}
	x.post(owner, "questions/"+q+"/answer", spec.AnswerInput{Choice: "yes"}, nil)
	if !strings.Contains(wait(), `"yes"`) {
		t.Fatal("missing answer")
	}
	var reply spec.ReplyOutput
	x.post(owner, "replies", spec.ReplyInput{PostID: made.PostID, Kind: spec.ReplyNote, Text: "Check the date."}, &reply)
	if !strings.Contains(x.run("inbox", args{}), "Check the date.") {
		t.Fatal("missing note")
	}
	if !strings.Contains(x.run("open", args{"artifact": made.ThreadID}, made.ThreadID), "Try it.") {
		t.Fatal("missing post")
	}
	x.run("note-save", args{"artifact": note, "base_version": 1, "body": "Updated."}, note, "1", "Updated.")
	x.run("list", args{})
	if x.via == "remote" {
		x.more(made, reply.ReplyID, note)
	}
}

func (x *exchange) more(made spec.ShowOutput, reply, note string) {
	x.run("people", args{"artifact": made.ThreadID})
	x.run("trace", args{"artifact": made.ThreadID})
	x.run("comment", args{"artifact": note, "text": "Done."})
	x.run("artifacts", args{})
	x.run("files", args{"reply_id": reply})
	x.run("reply", args{"reply_id": reply, "text": "Checked."})
	var asked spec.AskOutput
	text := x.run("ask", args{"thread_id": made.ThreadID, "post_id": made.PostID, "text": "Which day?"})
	if err := json.Unmarshal([]byte(text), &asked); err != nil {
		x.t.Fatal(err)
	}
	x.run("withdraw", args{"ids": []string{asked.QuestionID}})
	x.run("templates", args{"name": "note"})
	x.run("add-template", args{"definition": args{"name": "report-day", "use_for": "Day report", "guide": "Fill intro.", "slots": []args{{"name": "intro", "block": "text", "required": true}}, "example": args{"intro": "Today."}}})
	x.run("upload", args{"files": []args{{"sha256": strings.Repeat("a", 64), "size": 4, "type": "application/octet-stream", "name": "test.txt"}}})
	x.run("hosts", args{})
	x.run("share", args{"artifact": made.ThreadID, "to_person": "@reader1", "reason": "Review"})
	x.run("done", args{"thread_id": made.ThreadID})
	var other spec.ShowOutput
	text = x.run("post", args{"new_thread": true, "title": "Extra", "template": "note", "data": args{"body": "Complete."}})
	if err := json.Unmarshal([]byte(text), &other); err != nil {
		x.t.Fatal(err)
	}
	x.run("archive", args{"artifact": other.ThreadID})
}

func (x *exchange) draw(key string) {
	const scene = `{"type":"excalidraw","elements":[{"id":"a","type":"text","text":"Plan"}]}`
	ref := media.FileRef{Name: "plan.excalidraw", Type: media.TypeOctetStream, Size: int64(len(scene)), SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(scene)))}
	var up spec.UploadResponse
	x.post(key, "uploads", spec.UploadRequest{Files: []media.FileRef{ref}}, &up)
	for _, u := range up.Uploads {
		r := httptest.NewRequest(u.Method, u.URL, strings.NewReader(scene))
		for k, v := range u.Headers {
			r.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		x.h.ServeHTTP(rec, r)
		if rec.Code >= 300 {
			x.t.Fatalf("scene upload: %d", rec.Code)
		}
	}
	var post spec.ShowOutput
	text := x.run("post", args{"title": "Plan", "new_thread": true, "file_refs": []media.FileRef{ref}})
	if err := json.Unmarshal([]byte(text), &post); err != nil {
		x.t.Fatal(err)
	}
	x.run("draw", args{"artifact": post.ThreadID, "base_version": 1, "set": []args{{"id": "a", "text": "Final"}}})
}

// The SQL allowance includes the more expensive engine. Allocations include
// the SDK client and server, with headroom for the race detector and GC.
var toolLimits = map[string]struct {
	sql    int64
	allocs uint64
}{
	"tools/list":   {3, 13000},
	"post":         {26, 7500},
	"wait":         {12, 4500},
	"inbox":        {14, 4600},
	"open":         {12, 5500},
	"note-save":    {39, 7000},
	"draw":         {25, 5000},
	"list":         {8, 4200},
	"people":       {8, 4200},
	"trace":        {9, 4200},
	"comment":      {32, 6200},
	"artifacts":    {6, 4200},
	"files":        {6, 4200},
	"reply":        {16, 4500},
	"ask":          {22, 5900},
	"withdraw":     {13, 5000},
	"templates":    {4, 4500},
	"add-template": {6, 5000},
	"upload":       {7, 4800},
	"hosts":        {5, 4100},
	"share":        {20, 6500},
	"done":         {10, 4500},
	"archive":      {20, 5200},
}

func (x *exchange) check(tool string, sql int64, allocs uint64) {
	x.seen[tool] = true
	limit, ok := toolLimits[tool]
	if !ok || sql > limit.sql || allocs > limit.allocs {
		x.t.Errorf("%s: %d SQL, %d allocations; limits %d, %d", tool, sql, allocs, limit.sql, limit.allocs)
	}
}

func TestMCPBudget(t *testing.T) {
	for _, name := range mcptools.ToolNames(true) {
		if _, ok := toolLimits[name]; !ok {
			t.Errorf("no budget for %s", name)
		}
	}
	if !passesMCP(100, 100, time.Second, 500, 0, 0) {
		t.Fatal("rejected at the budget")
	}
	for _, bad := range []struct {
		sent        int
		p99         float64
		errs, drops int
	}{
		{100, 501, 0, 0}, {100, 1, 1, 0}, {100, 1, 0, 1}, {0, 0, 0, 0}, {94, 1, 0, 0},
	} {
		if passesMCP(bad.sent, 100, time.Second, bad.p99, bad.errs, bad.drops) {
			t.Errorf("accepted %+v", bad)
		}
	}
}

// A successful HTTP response can still contain a failed tool call.
func TestMCPToolFailuresCountAgainstTheRate(t *testing.T) {
	failed := errors.New("tool refused")
	action := Action{Name: "inbox", Rate: 1, Measure: func(context.Context, *World, int) (time.Duration, error) { return 0, failed }}
	loop := newOpenLoop(nil, []Action{action})
	sem := make(chan struct{}, 1)
	sem <- struct{}{}
	var wg sync.WaitGroup
	wg.Add(1)
	loop.send(t.Context(), &wg, sem, 0, time.Now())
	wg.Wait()
	if done, errs, drops := loop.counts(); done != 1 || errs != 1 || drops != 0 || !errors.Is(loop.firstErr, failed) {
		t.Fatalf("done=%d errors=%d dropped=%d first=%v", done, errs, drops, loop.firstErr)
	}
}

func TestMCPSchedulesEveryCallInShortSteps(t *testing.T) {
	for _, tc := range []struct {
		rate int
		step time.Duration
		want int
	}{
		{1, time.Second, 1},
		{10, time.Second, 10},
		{1, 1500 * time.Millisecond, 2},
		{1250, time.Second, 1250}, // the last call falls between ticks
	} {
		synctest.Test(t, func(t *testing.T) {
			a := Action{Name: "inbox", Rate: 1, Measure: func(context.Context, *World, int) (time.Duration, error) { return 0, nil }}
			loop := newOpenLoop(nil, []Action{a})
			sent, _ := loop.run(t.Context(), float64(tc.rate), tc.step)
			_, all := loop.summary()
			done, errs, drops := loop.counts()
			if done != tc.want || !passesMCP(sent, tc.rate, tc.step, all.P99, errs, drops) {
				t.Errorf("%d/s for %s: scheduled %d, completed %d, errors %d, drops %d; want %d passing calls", tc.rate, tc.step, sent, done, errs, drops, tc.want)
			}
		})
	}
}
