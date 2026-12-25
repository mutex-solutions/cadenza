package editingtest

// Either author may win. Retrying a successful request after another
// author has posted must still identify the original version.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

func wantConflict(t *testing.T, w *httptest.ResponseRecorder, thread string) {
	t.Helper()
	var e spec.Error
	if w.Code != http.StatusConflict || json.Unmarshal(w.Body.Bytes(), &e) != nil || e.Error.Kind != "conflict" || e.Error.ArtifactID != thread {
		t.Fatalf("want conflict on %s, got %d %s", thread, w.Code, w.Body)
	}
}

func twoCopiesOneSession(t *testing.T, d *desk) {
	first := d.share(t)
	id := first.ThreadID
	left := note(id, "left copy", 1)
	right := note(id, "right copy", 1)
	var saved, replay spec.ShowOutput
	d.maker.call(t, "POST", "posts", left, &saved)
	d.maker.call(t, "POST", "posts", left, &replay)
	if replay.PostID != saved.PostID {
		t.Fatalf("same retry returned %s, want %s", replay.PostID, saved.PostID)
	}
	// The session made version 2 itself: its other copy, from version 1, is kept too.
	var other spec.ShowOutput
	d.maker.call(t, "POST", "posts", right, &other)
	if other.Version != 3 {
		t.Fatalf("the other copy became version %d, want 3", other.Version)
	}
	d.editor.checkOpen(t, id, 3, true)
	// Somebody else's version in between refuses a copy from before it.
	d.editor.call(t, "POST", "posts", note(id, "the editor's", 3), nil)
	wantConflict(t, d.maker.send(t, "POST", "posts", note(id, "third copy", 3)), id)
}

func questionIsNotAnEdit(t *testing.T, d *desk) {
	first := d.share(t)
	id := first.ThreadID
	stale := note(id, "based on the first version", 1)
	var second spec.ShowOutput
	d.editor.call(t, "POST", "posts", note(id, "new work", 1), &second)

	// A standalone question has a sequence number but carries no revised text.
	var q spec.AskOutput
	d.maker.call(t, "POST", "questions", spec.AskInput{ThreadID: id, Text: "Send today?", RetryID: "deadline",
		Why: "The deadline moved", IfYes: "Send now", IfNo: "Wait"}, &q)
	d.owner.call(t, "POST", "questions/"+q.QuestionID+"/answer", spec.AnswerInput{Text: "Wait"}, nil)
	wantConflict(t, d.maker.send(t, "POST", "posts", stale), id)
	var view spec.ThreadView
	d.owner.call(t, "GET", "threads/"+id, nil, &view)
	if len(view.Posts) != 3 || view.Posts[1].ID != second.PostID || !view.Posts[2].QuestionOnly {
		t.Errorf("want original work, editor's work, question: %+v", view.Posts)
	}
}

func sameBase(t *testing.T, d *desk) {
	first := d.share(t)
	id := first.ThreadID
	authors := []client{d.maker, d.editor}
	posts := []fields{note(id, "from desk", 1), note(id, "from laptop", 1)}
	results := make([]*httptest.ResponseRecorder, len(posts))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, author := range authors {
		send := author.prepare(t, "POST", "posts", posts[i])
		wg.Go(func() {
			<-start
			results[i] = send()
		})
	}
	close(start)
	wg.Wait()
	winner := 0
	if results[0].Code == http.StatusConflict {
		winner = 1
	}
	loser := 1 - winner
	var won struct {
		Post    string
		Version int
	}
	w := results[winner]
	if w.Code/100 != 2 || json.Unmarshal(w.Body.Bytes(), &won) != nil || won.Version != 2 || won.Post == "" {
		t.Fatalf("want one v2, got %d %s and %d %s", results[0].Code, results[0].Body, results[1].Code, results[1].Body)
	}
	wantConflict(t, results[loser], id)
	var next spec.ShowOutput
	posts[loser]["base_version"] = 2
	authors[loser].call(t, "POST", "posts", posts[loser], &next)
	var replay struct {
		Post    string
		Version int
	}
	authors[winner].call(t, "POST", "posts", posts[winner], &replay)
	if replay != won {
		t.Errorf("retry returned %+v, want %+v", replay, won)
	}
	var view spec.ThreadView
	d.owner.call(t, "GET", "threads/"+id, nil, &view)
	if len(view.Posts) != 3 || view.Posts[0].ID != first.PostID || view.Posts[1].ID != won.Post || view.Posts[2].ID != next.PostID {
		t.Fatalf("want original, winner and rebased edit exactly once: %+v", view.Posts)
	}
}
