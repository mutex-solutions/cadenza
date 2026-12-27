package mcphttp_test

import (
	"context"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Every MCP tool is an agent endpoint of the spec, so the guard its HTTP
// twin declares (and httpapi's guard test checks) is the one it goes
// through: both call the same service methods.
func TestEveryToolIsAGuardedEndpoint(t *testing.T) {
	reachable := map[string]spec.Guard{}
	for _, e := range spec.AgentReachable() {
		reachable[e.Name] = e.Guard
	}
	for _, name := range mcptools.ToolNames(true) {
		endpoints, ok := mcptools.Calls[name]
		if !ok {
			endpoints = []string{name}
		}
		for _, e := range endpoints {
			if g, ok := reachable[e]; !ok || g == "" {
				t.Errorf("tool %s calls %s, which is not a guarded agent endpoint", name, e)
			}
		}
	}
}

// Over MCP, an agent on another machine reaches nothing of vm0's thread.
func TestToolsAreGuarded(t *testing.T) {
	e, srv, intruderKey := setup(t)
	ctx := context.Background()
	owner, _ := e.Owner(t)
	vm0 := e.Machine(t, "vm0")
	_, author := e.Session(t, vm0, "author")
	ref := e.UploadAs(t, author, "shot.webp", media.TypeWebP, []byte("pixels"))
	show, err := e.Library.Show(ctx, author, library.ShowInput{Title: "Checkout", RetryID: "r1", Attachments: []library.AttachmentInput{{File: &ref}}})
	if err != nil {
		t.Fatal(err)
	}
	ask, _ := e.Library.Ask(ctx, author, library.AskInput{Text: "Keep it?", RetryID: "q1"})
	note, _ := e.Library.AddReply(ctx, owner, library.ReplyInput{PostID: show.PostID, Kind: spec.ReplyNote, Text: "nice"})
	asking, err := e.Library.Show(ctx, author, library.ShowInput{Title: "Round 2", ThreadID: show.ThreadID, RetryID: "r2",
		Attachments: []library.AttachmentInput{{File: &ref}}, Questions: []library.PostQuestion{{Text: "And this?"}}})
	if err != nil {
		t.Fatal(err)
	}
	cs := connect(t, srv.URL, intruderKey)
	for _, args := range []map[string]any{{"question_id": asking.PostID, "seconds": 0}} {
		if out, isErr := call(t, cs, "wait", args); !isErr {
			t.Errorf("wait reached the answers of vm0's post: %s", out)
		}
	}
	for name, args := range map[string]any{
		"draw":     map[string]any{"artifact": show.ThreadID, "base_version": 2},
		"withdraw": map[string]any{"ids": []string{ask.QuestionID, asking.PostID}},
		"post":     map[string]any{"title": "x", "thread_id": show.ThreadID, "file_refs": []media.FileRef{ref}},
		"ask":      map[string]any{"text": "x", "thread_id": show.ThreadID},
		"wait":     map[string]any{"question_id": ask.QuestionID, "seconds": 0},
		"reply":    map[string]any{"reply_id": note.ReplyID, "text": "mine"},
		"done":     map[string]any{"thread_id": show.ThreadID},
		"people":   map[string]any{"artifact": show.ThreadID},
		"trace":    map[string]any{"artifact": show.ThreadID},
		"archive":  map[string]any{"artifact": show.ThreadID},
	} {
		if out, isErr := call(t, cs, name, args); !isErr {
			t.Errorf("%s reached vm0's thread: %s", name, out)
		}
	}
	if out, _ := call(t, cs, "artifacts", map[string]any{}); strings.Contains(out, show.ThreadID) {
		t.Errorf("threads listed vm0's thread: %s", out)
	}
	if out, _ := call(t, cs, "inbox", map[string]any{}); strings.Contains(out, note.ReplyID) {
		t.Errorf("inbox delivered vm0's reply: %s", out)
	}
	// Another live session on vm0 can read the thread but waiting on its
	// question is a clean "not yours", at once, and says what to do.
	neighbourKey, _ := e.Session(t, vm0, "neighbour")
	out, isErr := call(t, connect(t, srv.URL, neighbourKey), "wait", map[string]any{"question_id": ask.QuestionID, "seconds": 5})
	if !isErr || !strings.Contains(out, "only that session gets its answer") || !strings.Contains(out, "ask your own question") {
		t.Errorf("waiting on another session's question: %s", out)
	}
}

func TestAgentReplyMentionNextStep(t *testing.T) {
	e, srv, _ := setup(t)
	owner, _ := e.Owner(t)
	key, author := e.Session(t, e.Machine(t, "vm"), "author")
	ref := e.UploadAs(t, author, "shot.webp", media.TypeWebP, []byte("pixels"))
	show, err := e.Library.Show(t.Context(), author, library.ShowInput{Title: "Plan", RetryID: "r1", Attachments: []library.AttachmentInput{{File: &ref}}})
	if err != nil {
		t.Fatal(err)
	}
	note, err := e.Library.AddReply(t.Context(), owner, library.ReplyInput{PostID: show.PostID, Kind: spec.ReplyNote, Text: "nice"})
	if err != nil {
		t.Fatal(err)
	}
	out, failed := call(t, connect(t, srv.URL, key), "reply", map[string]any{"reply_id": note.ReplyID, "text": "Ask @mai"})
	if failed || !strings.Contains(out, "Invite") {
		t.Errorf("missing Invite step: %s", out)
	}
}
