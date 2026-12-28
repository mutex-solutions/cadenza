package storetest

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// testTemplateTitle: a row says what the template of the newest version was
// called, whatever follows it in a large view, and search finds that too.
func testTemplateTitle(t *testing.T, s Store) {
	r := s.Library()
	mID, sID := seed(t, s)
	th := library.NewThread(library.Actor{Owner: owner, SessionID: sID, MachineID: mID}, "Alpha", t0)
	must(t, r.CreateThread(ctx, th))
	post := func(seq int, title string) {
		t.Helper()
		view, _ := json.Marshal(struct {
			Template string   `json:"template"`
			Version  int      `json:"version"`
			Title    string   `json:"title,omitempty"`
			Slots    []string `json:"slots"`
		}{"bao-cao-tuan", seq, title, []string{strings.Repeat("ế", 5000)}})
		id := "p_title" + strconv.Itoa(seq)
		must(t, r.CreatePost(ctx, &library.Post{ID: id, Owner: owner, ThreadID: th.ID, Seq: seq, SessionID: sID, RetryID: id,
			CreatedAt: t0.Add(time.Duration(seq)), Attachments: []library.Attachment{{Template: "bao-cao-tuan", Version: seq, Data: json.RawMessage(`{}`), View: view}}}))
		facts, err := r.LibraryRowFacts(ctx, owner, []string{th.ID}, t0)
		must(t, err)
		if f := facts[th.ID]; f.Template != "bao-cao-tuan" || f.TemplateTitle != title {
			t.Errorf("version %d: %q called %q, want %q", seq, f.Template, f.TemplateTitle, title)
		}
	}
	post(1, "")
	post(2, "Tổng kết \"<&>\" 週報")
	for _, q := range []string{"tổng kết", "tong ket"} {
		if !slices.Contains(walk(t, s, library.Filter{Words: library.SearchWords(q)}, 10), th.ID) {
			t.Errorf("%q doesn't find it", q)
		}
	}
	post(3, "Khác")
}
