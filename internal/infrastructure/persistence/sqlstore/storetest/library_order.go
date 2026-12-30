package storetest

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Rows tied on updated_at page in byte order of their ids, matching the
// service's tie-break on both engines, even when mixed case differs from
// the database's locale collation.
func testLibraryTieOrder(t *testing.T, s Store) {
	r := s.Library()
	mID, sID := seed(t, s)
	a := library.Actor{Owner: owner, SessionID: sID, MachineID: mID}
	for _, id := range []string{"t_0", "t_B", "t_a"} {
		th := library.NewThread(a, "tie "+id, t0)
		th.ID = id
		must(t, r.CreateThread(ctx, th))
	}
	_, err := r.AddStar(ctx, owner, "t_B", t0)
	must(t, err)
	_, err = r.AddStar(ctx, "o_other", "t_a", t0)
	must(t, err)
	want := []string{"t_a", "t_B", "t_0"}
	var got []string
	var after *library.Cursor
	for range len(want) {
		rows, err := r.LibraryPage(ctx, owner, library.PageQuery{After: after, Limit: 1})
		must(t, err)
		if len(rows) != 1 {
			t.Fatalf("page after %+v gave %+v", after, rows)
		}
		if rows[0].Starred != (rows[0].ID == "t_B") {
			t.Fatalf("wrong star on %s: %t", rows[0].ID, rows[0].Starred)
		}
		got = append(got, rows[0].ID)
		last := rows[0]
		after = &library.Cursor{UpdatedAt: kernel.Millis(last.UpdatedAt), ID: last.ID}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("tie order: got %v, want %v", got, want)
	}
}

// An agent's lists have rows tied on updated_at in the library's order, also
// where the limit cuts between them.
func testAgentListTieOrder(t *testing.T, s Store) {
	r := s.Library()
	mID, sID := seed(t, s)
	a := library.Actor{Owner: owner, SessionID: sID, MachineID: mID}
	for _, id := range []string{"t_0", "t_B", "t_a"} {
		th := library.NewThread(a, "tie "+id, t0)
		th.ID = id
		must(t, r.CreateThread(ctx, th))
	}
	v := permissiondomain.Viewer{Owner: owner, SessionID: sID, MachineID: mID}
	for name, list := range map[string]func(limit int) ([]library.ThreadRow, error){
		"list":     func(limit int) ([]library.ThreadRow, error) { return r.AgentList(ctx, v, limit) },
		"continue": func(limit int) ([]library.ThreadRow, error) { return r.Continuable(ctx, v, limit) },
	} {
		for limit, want := range map[int][]string{3: {"t_a", "t_B", "t_0"}, 2: {"t_a", "t_B"}} {
			rows, err := list(limit)
			must(t, err)
			if got := threadIDs(rows); !slices.Equal(got, want) {
				t.Errorf("%s, %d at most: %v, want %v", name, limit, got, want)
			}
		}
	}
}

// Replies tied on seq and created_at list in id order, matching
// Undelivered's order; inserting them backwards catches arbitrary ties.
func testReplyTieOrder(t *testing.T, s Store) {
	r := s.Library()
	mID, sID := seed(t, s)
	th := library.NewThread(library.Actor{Owner: owner, SessionID: sID, MachineID: mID}, "x", t0)
	must(t, r.CreateThread(ctx, th))
	for i := 204; i >= 0; i-- {
		rep := &library.Reply{ID: fmt.Sprintf("r_tie_%03d", i), Owner: owner, ThreadID: th.ID, SessionID: sID,
			Kind: librarydomain.ReplyNote, Seq: 7, CreatedAt: t0}
		must(t, r.CreateReply(ctx, rep))
	}
	must(t, r.CreateReply(ctx, &library.Reply{ID: "r_late_a", Owner: owner, ThreadID: th.ID, SessionID: sID,
		Kind: librarydomain.ReplyNote, Seq: 8, CreatedAt: t0.Add(time.Second)}))
	must(t, r.CreateReply(ctx, &library.Reply{ID: "r_early_z", Owner: owner, ThreadID: th.ID, SessionID: sID,
		Kind: librarydomain.ReplyNote, Seq: 8, CreatedAt: t0}))
	reps, err := r.ListReplies(ctx, owner, th.ID)
	must(t, err)
	if len(reps) != 207 {
		t.Fatalf("ListReplies returned %d replies", len(reps))
	}
	for i := range 205 {
		if want := fmt.Sprintf("r_tie_%03d", i); reps[i].ID != want {
			t.Fatalf("tie %d: got %s, want %s", i, reps[i].ID, want)
		}
	}
	if reps[205].ID != "r_early_z" || reps[206].ID != "r_late_a" {
		t.Fatalf("created_at tie order: %s, %s", reps[205].ID, reps[206].ID)
	}
}
