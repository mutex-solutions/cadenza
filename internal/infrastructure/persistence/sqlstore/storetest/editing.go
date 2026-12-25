package storetest

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// Agents editing together: what the store keeps of it, and a post racing the
// owner taking editing away.

func editingTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"EditGrants":          testEditGrants,
		"EditRequests":        testEditRequests,
		"VersionsSeen":        testVersionsSeen,
		"AgentsEdit":          testAgentsEdit,
		"EditRefusals":        testEditRefusals,
		"LiveSessions":        testLiveSessions,
		"SessionPolicy":       testSessionPolicy,
		"MadeBy":              testMadeBy,
		"LeftUnread":          testLeftUnread,
		"PickedUp":            testPickedUp,
		"OpenQuestionsBefore": testOpenQuestionsBefore,
		"ThreadSessions":      testThreadSessions,
		"EditRemoveRaces":     testEditRemoveRaces,
		"EditPostRaces":       testEditPostRaces,
		"UndeleteEditors":     testUndeleteEditors,
	}
}

// A grant keeps whether it gives editing; only a session's grant can.
func testEditGrants(t *testing.T, s Store) {
	r := s.Permission()
	g := newGrant(t, "t_1", permissiondomain.ScopeSession, pv1.SessionID)
	g.CanEdit = true
	must(t, r.CreateGrant(ctx, g))
	read := newGrant(t, "t_1", permissiondomain.ScopeSession, pv2.SessionID)
	must(t, r.CreateGrant(ctx, read))
	machine := newGrant(t, "t_1", permissiondomain.ScopeMachine, pv1.MachineID)
	must(t, r.CreateGrant(ctx, machine))

	got, err := r.GetGrant(ctx, owner, g.ID)
	must(t, err)
	found, err := r.GrantFor(ctx, owner, "t_1", permissiondomain.ScopeSession, pv1.SessionID)
	must(t, err)
	if !got.CanEdit || found.ID != g.ID || !found.CanEdit {
		t.Fatalf("the grant: %+v, found %+v", got, found)
	}
	_, err = r.GrantFor(ctx, owner, "t_1", permissiondomain.ScopeSession, "s_none")
	wantNotFound(t, err)
	_, err = r.GrantFor(ctx, "o_2", "t_1", permissiondomain.ScopeSession, pv1.SessionID)
	wantNotFound(t, err)

	canvas := permissiondomain.Artifact{ID: "t_1", Owner: owner, Author: permissiondomain.AuthorOwner, Editable: true}
	edits := func(v permissiondomain.Viewer) bool {
		t.Helper()
		d, err := r.PolicyFor(ctx, v, "t_1")
		must(t, err)
		return permissiondomain.NewPolicy(v, d).MayEdit(canvas)
	}
	if !edits(pv1) || edits(pv2) || edits(permissiondomain.Viewer{Owner: "o_2", MachineID: pv1.MachineID, SessionID: pv1.SessionID}) {
		t.Fatal("who edits: want s_1 only")
	}
	must(t, r.SetGrantEdit(ctx, owner, read.ID, true))
	must(t, r.SetGrantEdit(ctx, owner, g.ID, false))
	if edits(pv1) || !edits(pv2) {
		t.Fatal("after the switch: want s_2 only")
	}
	wantNotFound(t, r.SetGrantEdit(ctx, owner, machine.ID, true))
	wantNotFound(t, r.SetGrantEdit(ctx, "o_2", read.ID, false))
	wantNotFound(t, r.SetGrantEdit(ctx, owner, "g_none", true))
	if m, _ := r.GetGrant(ctx, owner, machine.ID); m.CanEdit || !edits(pv2) {
		t.Fatal("a refused switch changed a grant")
	}
	must(t, r.DeleteGrant(ctx, owner, read.ID))
	if edits(pv2) {
		t.Fatal("a removed grant still gives editing")
	}
}

// A request keeps what it asks for, and a waiting one can be raised.
func testEditRequests(t *testing.T, s Store) {
	r := s.Permission()
	req, err := permission.NewRequest(pv1, "t_1", "to fix it", true, t0)
	must(t, err)
	must(t, r.CreateRequest(ctx, req))
	read, err := permission.NewRequest(pv2, "t_1", "", false, t0)
	must(t, err)
	must(t, r.CreateRequest(ctx, read))
	got, err := r.GetRequest(ctx, owner, req.ID)
	must(t, err)
	other, err := r.OpenRequest(ctx, owner, pv2.SessionID, "t_1")
	must(t, err)
	if !got.WantsEdit || other.WantsEdit {
		t.Fatalf("what they ask for: %+v, %+v", got, other)
	}
	other.WantsEdit, other.Reason = true, "and to edit"
	must(t, r.SetRequestReason(ctx, other))
	rows, err := r.ListOpenRequests(ctx, owner, t0)
	must(t, err)
	if len(rows) != 2 || !rows[0].WantsEdit || !rows[1].WantsEdit {
		t.Fatalf("the owner's list: %+v", rows)
	}
}

// editWork is an agent's artifact at version 1, with another session on
// another machine.
type editWork struct {
	agentWork
	ed library.Actor
}

func newEditWork(t *testing.T, s Store, name string) editWork {
	t.Helper()
	w := editWork{agentWork: newAgentWork(t, s, name, false)}
	mID, sID := seed(t, s)
	w.ed = library.Actor{Owner: owner, SessionID: sID, MachineID: mID, Agent: "codex"}
	return w
}

func (w editWork) allow(t *testing.T, s Store) *permissiondomain.Grant {
	t.Helper()
	g := newGrant(t, w.thread, permissiondomain.ScopeSession, w.ed.SessionID)
	g.CanEdit = true
	must(t, s.Permission().CreateGrant(ctx, g))
	return g
}

func addPost(t *testing.T, s Store, threadID string, seq int, sessionID string, byGrant bool) {
	t.Helper()
	must(t, s.Library().CreatePost(ctx, &library.Post{ID: kernel.NewID("p"), Owner: owner, ThreadID: threadID, Seq: seq, Title: "t",
		SessionID: sessionID, RetryID: fmt.Sprintf("v%d", seq), CreatedAt: t0, BaseSeq: seq - 1, ByGrant: byGrant, ByAgent: "codex", ByMachine: "macbook"}))
}

// VersionsSeen tells a session's own versions from everybody else's.
func testVersionsSeen(t *testing.T, s Store) {
	w := newEditWork(t, s, "Plan")
	r := s.Library()
	seen := func(session string) library.VersionsSeen {
		t.Helper()
		v, err := r.VersionsSeen(ctx, owner, w.thread, session)
		must(t, err)
		return v
	}
	if got := seen(w.a.SessionID); got != (library.VersionsSeen{Latest: 1, Own: 1}) {
		t.Fatalf("the maker alone: %+v", got)
	}
	if got := seen(w.ed.SessionID); got != (library.VersionsSeen{Latest: 1, Others: 1}) {
		t.Fatalf("a session that never posted: %+v", got)
	}
	_, next := seedOn(t, s, w.a.MachineID)
	addPost(t, s, w.thread, 2, next, true)           // the maker's agent in a new session
	addPost(t, s, w.thread, 3, w.ed.SessionID, true) // a session the owner let edit
	addPost(t, s, w.thread, 4, "", false)            // the owner
	// A post that is only a question is no version of the content.
	must(t, r.CreatePost(ctx, &library.Post{ID: kernel.NewID("p"), Owner: owner, ThreadID: w.thread, Seq: 5, Title: "t",
		SessionID: w.ed.SessionID, RetryID: "q5", CreatedAt: t0, Question: true, ByGrant: true}))
	if got := seen(next); got != (library.VersionsSeen{Latest: 4, Own: 2, Others: 4}) {
		t.Fatalf("the new session: %+v", got)
	}
	if got := seen(w.ed.SessionID); got != (library.VersionsSeen{Latest: 4, Own: 3, Others: 4}) {
		t.Fatalf("the editor: %+v", got)
	}
	if got := seen(w.a.SessionID); got != (library.VersionsSeen{Latest: 4, Own: 1, Others: 4}) {
		t.Fatalf("the maker, whose agent's next session posted: %+v", got)
	}
	// Its own versions after the last one somebody else made.
	addPost(t, s, w.thread, 6, w.ed.SessionID, true)
	addPost(t, s, w.thread, 7, w.ed.SessionID, true)
	if got := seen(w.ed.SessionID); got != (library.VersionsSeen{Latest: 7, Own: 7, Others: 4}) {
		t.Fatalf("the editor after two more of its own: %+v", got)
	}
	posts, err := r.ListPosts(ctx, owner, w.thread)
	must(t, err)
	if p := posts[2]; !p.ByGrant || p.BaseSeq != 2 || p.ByAgent != "codex" || p.ByMachine != "macbook" || posts[0].ByGrant || posts[0].BaseSeq != 0 {
		t.Fatalf("what a version keeps: %+v", p)
	}
	if v, err := r.VersionsSeen(ctx, "o_2", w.thread, next); err != nil || v != (library.VersionsSeen{}) {
		t.Fatalf("another account: %+v, %v", v, err)
	}
}

// One read names the sessions that asked in a thread or that its replies
// are for, with their computers; a session that is gone is not among them.
func testThreadSessions(t *testing.T, s Store) {
	w := newEditWork(t, s, "Plan")
	r := s.Library()
	// The maker asked a question with version 1.
	if got, err := r.ThreadSessions(ctx, owner, w.thread); err != nil || len(got) != 1 || got[0].ID != w.a.SessionID {
		t.Fatalf("before anything is sent: %+v, %v", got, err)
	}
	for id, session := range map[string]string{"r_holder": w.a.SessionID, "r_again": w.a.SessionID, "r_editor": w.ed.SessionID, "r_gone": "s_gone"} {
		must(t, r.CreateReply(ctx, &library.Reply{ID: id, Owner: owner, ThreadID: w.thread, SessionID: session, Kind: librarydomain.ReplyNote,
			Text: "see", Seq: 5, CreatedAt: t0}))
	}
	got, err := r.ThreadSessions(ctx, owner, w.thread)
	must(t, err)
	names := map[string]library.SessionName{}
	for _, n := range got {
		names[n.ID] = n
	}
	ed, holder := names[w.ed.SessionID], names[w.a.SessionID]
	if len(got) != 2 || ed.Machine == "" || ed.Agent == "" || !ed.LastUsedAt.Equal(t0) || ed.RevokedAt != nil || holder.Machine == "" {
		t.Fatalf("the thread's sessions: %+v", got)
	}
	if other, err := r.ThreadSessions(ctx, "o_2", w.thread); err != nil || len(other) != 0 {
		t.Fatalf("another account: %+v, %v", other, err)
	}
}

func noteData(body string) []library.AttachmentInput {
	data, _ := json.Marshal(map[string]string{"body": body})
	return []library.AttachmentInput{{Template: library.NoteTemplate, Data: data}}
}

// testEditRemoveRaces: sessions the owner lets edit post a version while the
// owner removes them, or switches them to reading. Each post is in before
// the removal or refused, and nothing is left half done: both take the
// artifact's lock.
func testEditRemoveRaces(t *testing.T, s Store) {
	for name, remove := range map[string]bool{"remove": true, "can view": false} {
		svc := newRaceServices(s)
		owners := permission.NewService(permission.Deps{Store: s.Permission(), Artifacts: library.Artifacts{Store: s.Library()},
			Sessions: svc.access, Clock: svc.clock, Publisher: eventlog.NewBus(0)})
		lib := libraryWith(s.Library(), raceServices{access: svc.access, perms: owners, clock: svc.clock})
		works := make([]editWork, racePairs)
		grants := make([]*permissiondomain.Grant, racePairs)
		for i := range works {
			works[i] = newEditWork(t, s, fmt.Sprintf("%s %d", name, i))
			grants[i] = works[i].allow(t, s)
		}
		posts, ends := make([]error, racePairs), make([]error, racePairs)
		raceSides(func(p int) {
			_, posts[p] = lib.Show(ctx, works[p].ed, library.ShowInput{Title: "Plan", ThreadID: works[p].thread, RetryID: "mine",
				BaseVersion: 1, Attachments: noteData("mine")})
		}, func(p int) {
			if remove {
				ends[p] = owners.RemoveGrant(ctx, owner, grants[p].ID)
				return
			}
			ends[p] = owners.SetGrantEdit(ctx, owner, grants[p].ID, permission.GrantEditInput{})
		})
		in, out := 0, 0
		for p, w := range works {
			must(t, ends[p])
			stored, err := s.Library().ListPosts(ctx, owner, w.thread)
			must(t, err)
			switch {
			case posts[p] == nil && len(stored) == 2:
				in++
			case (kernel.Is(posts[p], kernel.KindForbidden) || kernel.Is(posts[p], kernel.KindNotFound)) && len(stored) == 1:
				out++
			default:
				t.Fatalf("%s, pair %d: post %v with %d versions stored", name, p, posts[p], len(stored))
			}
			if storedMayEdit(t, s, w.thread, w.ed.SessionID) {
				t.Fatalf("%s, pair %d: it can still edit", name, p)
			}
			_, err = lib.Show(ctx, w.ed, library.ShowInput{Title: "Plan", ThreadID: w.thread, RetryID: "after", BaseVersion: len(stored),
				Attachments: noteData("after")})
			if err == nil {
				t.Fatalf("%s, pair %d: a post after the removal went in", name, p)
			}
		}
		if in == 0 || out == 0 {
			t.Fatalf("%s: %d posts in and %d refused; both orders must occur", name, in, out)
		}
	}
}

// Undoing a delete gives a session its editing back.
func testUndeleteEditors(t *testing.T, s Store) {
	w := newEditWork(t, s, "Plan")
	g := w.allow(t, s)
	lib := libraryOver(s.Library())
	must(t, lib.Delete(ctx, owner, w.thread))
	if storedMayEdit(t, s, w.thread, w.ed.SessionID) {
		t.Fatal("a deleted artifact is still edited")
	}
	must(t, lib.Restore(ctx, owner, w.thread))
	got, err := s.Permission().GetGrant(ctx, owner, g.ID)
	must(t, err)
	if !storedMayEdit(t, s, w.thread, w.ed.SessionID) || !got.CanEdit {
		t.Fatalf("after the undo: %+v", got)
	}
}

// testEditPostRaces: the maker and a session the owner lets edit each post
// a version made from the same one, at the same moment. One is stored; the
// other was not made from it and is refused, so no version drops another's
// changes without its author knowing.
func testEditPostRaces(t *testing.T, s Store) {
	svc := newRaceServices(s)
	perms := permission.NewService(permission.Deps{Store: s.Permission(), Artifacts: library.Artifacts{Store: s.Library()},
		Sessions: svc.access, Clock: svc.clock, Publisher: eventlog.NewBus(0)})
	lib := libraryWith(s.Library(), raceServices{access: svc.access, perms: perms, clock: svc.clock})
	works := make([]editWork, racePairs)
	for i := range works {
		works[i] = newEditWork(t, s, fmt.Sprintf("both %d", i))
		works[i].allow(t, s)
	}
	post := func(a library.Actor, thread, retry string) error {
		_, err := lib.Show(ctx, a, library.ShowInput{Title: "Plan", ThreadID: thread, RetryID: retry, BaseVersion: 1, Attachments: noteData(retry)})
		return err
	}
	makers, editors := make([]error, racePairs), make([]error, racePairs)
	raceSides(func(p int) { makers[p] = post(works[p].a, works[p].thread, "maker") },
		func(p int) { editors[p] = post(works[p].ed, works[p].thread, "editor") })
	for p, w := range works {
		stored, err := s.Library().ListPosts(ctx, owner, w.thread)
		must(t, err)
		lost := orNil(makers[p], editors[p])
		if (makers[p] == nil) == (editors[p] == nil) || !kernel.Is(lost, kernel.KindConflict) || len(stored) != 2 {
			t.Fatalf("pair %d: maker %v, editor %v, %d versions; want one in and one conflict", p, makers[p], editors[p], len(stored))
		}
		wantBy := makers[p] != nil
		if stored[1].ByGrant != wantBy || stored[1].BaseSeq != 1 {
			t.Fatalf("pair %d: version 2 is %+v", p, stored[1])
		}
	}
}

// MadeBy names the artifacts a session made itself among the ones asked
// for: not another session's, not another account's, not one that is gone.
func testMadeBy(t *testing.T, s Store) {
	w := newEditWork(t, s, "Plan")
	other := newAgentWork(t, s, "Notes", false)
	ids := []string{w.thread, other.thread, "t_gone", w.thread}
	made := func(o kernel.OwnerID, sessionID string) map[string]bool {
		t.Helper()
		got, live, err := s.Library().MadeBy(ctx, o, sessionID, ids, t0.Add(-time.Hour))
		must(t, err)
		if len(got) > 0 && !live {
			t.Fatalf("session %s made %v but is not live", sessionID, got)
		}
		return got
	}
	if got := made(owner, w.a.SessionID); len(got) != 1 || !got[w.thread] {
		t.Fatalf("the maker's artifacts: %v", got)
	}
	w.allow(t, s)
	if got := made(owner, w.ed.SessionID); len(got) != 0 {
		t.Fatalf("a session the owner lets edit made none of them: %v", got)
	}
	if got := made("o_2", w.a.SessionID); len(got) != 0 {
		t.Fatalf("another account: %v", got)
	}
	if got, live, err := s.Library().MadeBy(ctx, owner, w.a.SessionID, ids, t0.Add(time.Hour)); err != nil || len(got) != 1 || live {
		t.Fatalf("a session not used for long: %v %v %v", got, live, err)
	}
	if got, _, err := s.Library().MadeBy(ctx, owner, w.a.SessionID, nil, t0); err != nil || len(got) != 0 {
		t.Fatalf("no ids: %v %v", got, err)
	}
	must(t, s.Library().InTx(ctx, func(r library.Repo) error {
		got, _, err := r.MadeBy(ctx, owner, other.a.SessionID, ids, t0.Add(-time.Hour))
		if err == nil && (len(got) != 1 || !got[other.thread]) {
			t.Errorf("in a transaction: %v", got)
		}
		return err
	}))
}

// LeftUnread lists the artifacts other sessions made on the computer with
// their session, and says when the latest reply for that session nobody
// picked up was sent.
func testLeftUnread(t *testing.T, s Store) {
	w := newEditWork(t, s, "Plan")
	r := s.Library()
	next := library.Actor{Owner: owner, MachineID: w.a.MachineID, SessionID: "s_next", Agent: w.a.Agent}
	left := func(a library.Actor, window int) []library.LeftCandidate {
		t.Helper()
		got, err := r.LeftUnread(ctx, a, window)
		must(t, err)
		return got
	}
	got := left(next, 100)
	if len(got) != 1 || got[0].ThreadID != w.thread || got[0].SessionID != w.a.SessionID || !got[0].Found || got[0].Title != "Plan" ||
		!got[0].Sent.IsZero() || got[0].OwnCwd != "" {
		t.Fatalf("with nothing sent: %+v", got)
	}
	made, err := s.Access().GetAgentSession(ctx, owner, w.a.SessionID)
	must(t, err)
	if c := got[0]; c.Agent != made.Agent || c.Cwd != made.Cwd || c.Repo != made.Repo || !c.SessionCreatedAt.Equal(made.CreatedAt) {
		t.Fatalf("the session of the artifact: %+v, want %+v", c, made)
	}
	testLeftUnreadReplies(t, s, w, next)
}

func testLeftUnreadReplies(t *testing.T, s Store, w editWork, next library.Actor) {
	r := s.Library()
	left := func(a library.Actor, window int) []library.LeftCandidate {
		t.Helper()
		got, err := r.LeftUnread(ctx, a, window)
		must(t, err)
		return got
	}
	reply := func(id, sessionID string, seq int64, at time.Time) {
		t.Helper()
		must(t, r.CreateReply(ctx, &library.Reply{ID: id, Owner: owner, ThreadID: w.thread, PostID: w.post, SessionID: sessionID,
			Kind: librarydomain.ReplyNote, Text: "note", Seq: seq, CreatedAt: at}))
	}
	reply("r_editor", w.ed.SessionID, 1, t0)
	if got := left(next, 100); len(got) != 1 || !got[0].Sent.IsZero() {
		t.Fatalf("a reply for a session that did not make the artifact counts: %+v", got)
	}
	reply("r_maker", w.a.SessionID, 2, t0.Add(time.Minute))
	reply("r_maker2", w.a.SessionID, 3, t0.Add(time.Hour))
	if got := left(next, 100); len(got) != 1 || !got[0].Sent.Equal(t0.Add(time.Hour)) {
		t.Fatalf("the latest unread reply: %+v", got)
	}
	for name, a := range map[string]library.Actor{
		"the session it is for": w.a,
		"another computer":      {Owner: owner, MachineID: "m_other", SessionID: "s_next"},
		"another account":       {Owner: "o_2", MachineID: w.a.MachineID, SessionID: "s_next"},
	} {
		if got := left(a, 100); len(got) != 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
	if got := left(next, 0); len(got) != 0 {
		t.Fatalf("a window of no artifacts: %+v", got)
	}
	for _, id := range []string{"r_maker", "r_maker2"} {
		if ok, err := r.MarkReplyDelivered(ctx, owner, id, t0); err != nil || !ok {
			t.Fatalf("pick up: %v %v", ok, err)
		}
	}
	if got := left(next, 100); len(got) != 1 || !got[0].Sent.IsZero() {
		t.Fatalf("replies that were picked up count: %+v", got)
	}
}

// PickedUp lists only what the agent picked up, the latest limit of them
// oldest first, each with its question and whom it was for.
func testPickedUp(t *testing.T, s Store) {
	w := newEditWork(t, s, "Plan")
	r := s.Library()
	must(t, r.CreateQuestion(ctx, &library.Question{ID: "q_pick", Owner: owner, ThreadID: w.thread, PostID: w.post, SessionID: w.a.SessionID,
		Text: "Ship?", Status: librarydomain.QuestionOpen, RetryID: "q_pick", CreatedAt: t0}))
	for i, x := range []struct{ id, question, session string }{
		{"r_1", "q_pick", w.a.SessionID}, {"r_2", "", w.a.SessionID}, {"r_3", "", "s_gone"}, {"r_unread", "", w.a.SessionID},
	} {
		must(t, r.CreateReply(ctx, &library.Reply{ID: x.id, Owner: owner, ThreadID: w.thread, PostID: w.post, QuestionID: x.question,
			SessionID: x.session, Kind: librarydomain.ReplyNote, Text: x.id, Seq: int64(i + 1), CreatedAt: t0}))
		if x.id != "r_unread" {
			if ok, err := r.MarkReplyDelivered(ctx, owner, x.id, t0); err != nil || !ok {
				t.Fatalf("pick up %s: %v %v", x.id, ok, err)
			}
		}
	}
	_, machine, err := s.Access().GetAgentSessionNamed(ctx, owner, w.a.SessionID)
	must(t, err)
	testPickedUpList(t, s, w, machine)
}

func testPickedUpList(t *testing.T, s Store, w editWork, machine string) {
	r := s.Library()
	for _, c := range []struct {
		o     kernel.OwnerID
		limit int
		want  string
	}{{owner, 10, "r_1 r_2 r_3"}, {owner, 2, "r_2 r_3"}, {"o_2", 10, ""}} {
		got, err := r.PickedUp(ctx, c.o, w.thread, c.limit)
		must(t, err)
		var ids []string
		for _, p := range got {
			ids = append(ids, p.ID)
		}
		if strings.Join(ids, " ") != c.want {
			t.Fatalf("picked up for %s with limit %d: %v, want %s", c.o, c.limit, ids, c.want)
		}
	}
	got, err := r.PickedUp(ctx, owner, w.thread, 10)
	must(t, err)
	about := []string{got[0].Question, got[0].ForAgent, got[0].ForMachine, got[1].Question, got[2].ForAgent, got[2].ForMachine}
	if want := []string{"Ship?", w.a.Agent, machine, "", "", ""}; !slices.Equal(about, want) || machine == "" {
		t.Fatalf("the question, the agent and the computer it was for: %q, want %q", about, want)
	}
}

// OpenQuestionsBefore lists what still waits on the versions before one: no
// review, no closed question, none of that version or a later one, none of
// another artifact or account.
func testOpenQuestionsBefore(t *testing.T, s Store) {
	w := newEditWork(t, s, "Plan")
	other := newAgentWork(t, s, "Notes", false)
	r := s.Library()
	post := func(id, threadID string, seq int) {
		t.Helper()
		must(t, r.CreatePost(ctx, &library.Post{ID: id, Owner: owner, ThreadID: threadID, Seq: seq, Title: "t", SessionID: w.a.SessionID,
			RetryID: id, CreatedAt: t0}))
	}
	post("p_v2", w.thread, 2)
	post("p_v3", w.thread, 3)
	for _, q := range []library.Question{
		{ID: "q_late", PostID: "p_v2", Ordinal: 2}, {ID: "q_first", PostID: w.post, Ordinal: 1}, {ID: "q_early", PostID: "p_v2", Ordinal: 1},
		{ID: "q_review", PostID: w.post, Review: true}, {ID: "q_closed", PostID: w.post, Ordinal: 2, Status: librarydomain.QuestionAnswered},
		{ID: "q_now", PostID: "p_v3", Ordinal: 1}, {ID: "q_elsewhere", PostID: other.post, ThreadID: other.thread, Ordinal: 1},
	} {
		if q.Status == "" {
			q.Status = librarydomain.QuestionOpen
		}
		if q.ThreadID == "" {
			q.ThreadID = w.thread
		}
		q.Owner, q.SessionID, q.RetryID, q.Text, q.CreatedAt = owner, w.a.SessionID, q.ID, "OK?", t0
		must(t, r.CreateQuestion(ctx, &q))
	}
	ids := func(o kernel.OwnerID, seq int) string {
		t.Helper()
		qs, err := r.OpenQuestionsBefore(ctx, o, w.thread, seq)
		must(t, err)
		var got []string
		for i := range qs {
			// The fixture's own question has an id made for it.
			if len(qs[i].ID) < 12 {
				got = append(got, qs[i].ID)
			}
		}
		return strings.Join(got, " ")
	}
	if got := ids(owner, 3); got != "q_first q_early q_late" {
		t.Fatalf("open before version 3: %q", got)
	}
	if got := ids(owner, 2); got != "q_first" {
		t.Fatalf("open before version 2: %q", got)
	}
	if got := ids(owner, 1) + ids("o_2", 3); got != "" {
		t.Fatalf("before the first version, or for another account: %q", got)
	}
}
