package harness

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/bench/sqlcount"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestWriteStatements(t *testing.T) {
	t.Run("SQLite", func(t *testing.T) { writeStatements(t, "sqlite:"+t.TempDir()+"/writes.db") })
	t.Run("Postgres", func(t *testing.T) { writeStatements(t, sharingPostgres(t)) })
}

func writeStatements(t *testing.T, path string) {
	p, people, agent, _ := statementProbe(t, path)
	member, owner := people[0].token, people[1].token
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set(spec.HeaderAppShows, spec.ShowsAuthors)
		p.h.ServeHTTP(w, r)
	})
	type budget struct{ sqlite, postgres int64 }
	run := func(name, token, route string, body, out any, maxSQL budget) {
		t.Helper()
		call := traceCall()
		req := Call{Method: "POST", Token: token, Path: "/api/v1/" + route, Body: body, Then: func(b []byte) {
			if err := json.Unmarshal(b, out); err != nil {
				t.Fatal(err)
			}
		}}
		if err := serveDirect(sqlcount.WithCall(t.Context(), &call.Call), h, req); err != nil {
			t.Fatal(err)
		}
		logSQL(t, name, call)
		limit := maxSQL.sqlite
		if !strings.HasPrefix(path, "sqlite:") {
			limit = maxSQL.postgres
		}
		if n := call.Statements(); n > limit {
			t.Errorf("%s: %d statements, want at most %d", name, n, limit)
		}
	}

	// Upload four distinct files per version; repeating a scene is a no-op.
	var made spec.PublishOutput
	run("drawing-new", member, "artifacts/drawings",
		spec.DrawingNewInput{Title: "Plan", Rule: "follow", DrawingInput: uploadDrawing(t, p, member, "Plan")}, &made, budget{31, 33})
	// An app that names no audience: how new notes start is read, and the private rule kept.
	var private spec.PublishOutput
	run("drawing-new-private", member, "artifacts/drawings",
		spec.DrawingNewInput{Title: "Mine", DrawingInput: uploadDrawing(t, p, member, "Mine")}, &private, budget{33, 35})
	var saved spec.NoteSaved
	run("drawing-save", member, "artifacts/"+made.ArtifactID+"/drawing",
		spec.DrawingSaveInput{BaseVersion: 1, DrawingInput: uploadDrawing(t, p, member, "Done")}, &saved, budget{38, 39})
	if saved.Version != 2 {
		t.Fatal(saved)
	}

	note := p.sharedNote(member, owner)
	run("note-save", member, "artifacts/"+note+"/note",
		spec.NoteSaveInput{BaseVersion: 1, Body: "Second"}, &saved, budget{27, 30})
	body := "Third"
	run("shared-note-save", agent, "shared-artifacts/"+note+"/note",
		spec.SharedNoteInput{BaseVersion: 2, Body: &body}, &saved, budget{31, 35}) // PostgreSQL also locks the computer of the agent
	if saved.Version != 3 {
		t.Fatal(saved)
	}

	var post spec.ShowOutput
	in := spec.ShowInput{NewThread: true, Title: "Plan", RetryID: "cli-0123456789abcdef01234567",
		Attachments: []spec.Attachment{{Template: "note", Data: json.RawMessage(`{"body":"Plan"}`)}},
		Questions:   []spec.PostQuestion{{Text: "When?"}, {Text: "Who?"}}}
	p.post(agent, "posts", in, &post)
	if len(post.QuestionIDs) != 2 {
		t.Fatalf("got %d questions, want two", len(post.QuestionIDs))
	}
	var sent spec.SendAnswersOutput
	run("send-answers", member, "threads/"+post.ThreadID+"/answers", spec.SendAnswersInput{SendID: "together", Answers: []spec.QueuedAnswer{
		{QuestionID: post.QuestionIDs[0], Text: "Tomorrow"},
		{QuestionID: post.QuestionIDs[1], Text: "The editor"},
	}}, &sent, budget{35, 36})
	if len(sent.Replies) != 2 || sent.Open != 0 {
		t.Fatal(sent)
	}

	checkPostReplay(t, p, agent, in, post.PostID)
}

func checkPostReplay(t *testing.T, p readProbe, agent string, in spec.ShowInput, postID string) {
	// An older CLI used a different session name. Its ID comes last,
	// after the current and legacy remote IDs, but costs one lookup in all.
	original := p.h
	p.h = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set(spec.HeaderMCPRetry, "auto-0123456789abcdef01234567")
		original.ServeHTTP(w, r)
	})
	var replay spec.ShowOutput
	p.counter.StartTrace()
	p.post(agent, "posts", in, &replay)
	var reads int
	for _, st := range p.counter.EndTrace() {
		if strings.HasPrefix(statementName(st.SQL), "GetPostByRetry") {
			reads += st.Count
		}
	}
	if replay.PostID != postID || reads != 1 {
		t.Errorf("replayed original post: %t, retry lookups: %d, want one", replay.PostID == postID, reads)
	}
}
