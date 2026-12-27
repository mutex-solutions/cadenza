package storetest

// Undoing a delete through the real library service: everything comes back as
// it was, except access that ended meanwhile, and only until the purge.

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func undeleteTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"UndeleteWhole":        testUndeleteWhole,
		"UndeleteDraft":        testUndeleteDraft,
		"MadeDeleted":          testMadeDeleted,
		"UndeleteSharedFiles":  testUndeleteSharedFiles,
		"UndeleteSearch":       testUndeleteSearch,
		"UndeleteEndedAccess":  testUndeleteEndedAccess,
		"UndeleteLowerLevel":   testUndeleteLowerLevel,
		"UndeleteReplyGrants":  testUndeleteReplyGrants,
		"UndeleteArchived":     testUndeleteArchived,
		"UndeleteRefused":      testUndeleteRefused,
		"UndeleteLimits":       testUndeleteLimits,
		"UndeletePurgeRace":    testUndeletePurgeRace,
		"UndeleteEndRaces":     testUndeleteEndRaces,
		"UndeleteLevelRace":    testUndeleteLevelRace,
		"UndeleteTakeBackRace": testUndeleteTakeBackRace,
		"UndeleteDismissRace":  testUndeleteDismissRace,
		"UndeleteTwiceRace":    testUndeleteTwiceRace,
		"UndeleteQuotaRace":    testUndeleteQuotaRace,
		"UploadRetryQuotaRace": testUploadRetryQuotaRace,
		"NoteQuotaRace":        testNoteQuotaRace,
		"UndeleteSharedRace":   testUndeleteSharedRace,
		"UndeleteSaveRace":     testUndeleteSaveRace,
	}
}

// ofArtifact is the account's rows a delete and its undo touch.
func ofArtifact(t *testing.T, s Store) map[string]string {
	t.Helper()
	rows, out := export(t, s, owner), map[string]string{}
	for _, table := range []string{"threads", "posts", "attachments", "questions", "replies", "files", "artifact_files",
		"artifact_access", "grants", "reply_grants", "stars", "drafts"} {
		lines := make([]string, 0, len(rows[table]))
		for _, r := range rows[table] {
			lines = append(lines, fmt.Sprint(r)) // maps print sorted by key
		}
		slices.Sort(lines)
		out[table] = fmt.Sprint(lines)
	}
	return out
}

func wantSameRows(t *testing.T, before, after map[string]string) {
	t.Helper()
	for table, want := range before {
		if after[table] != want {
			t.Errorf("%s:\n got %s\nwant %s", table, after[table], want)
		}
	}
}

// Every row of an agent's artifact is as it was: status, versions, counts,
// questions, the rule, grants with the replies that gave them, and the star.
func testUndeleteWhole(t *testing.T, s Store) {
	id := fillAccount(t, s)
	w := newAgentWork(t, s, "Plan", true)
	must(t, s.Library().SaveArtifactSetting(ctx, owner, permissiondomain.Setting{ArtifactID: w.thread, Hidden: true, UpdatedAt: t0}))
	lib := libraryOver(s.Library())
	_, err := lib.AddReply(ctx, owner, library.ReplyInput{PostID: w.post, Kind: librarydomain.ReplyNote, Text: "see"})
	must(t, err)
	for _, starred := range []string{id, w.thread} {
		_, err := s.Library().AddStar(ctx, owner, starred, t0.Add(time.Minute))
		must(t, err)
	}
	before := ofArtifact(t, s)
	for _, table := range []string{"questions", "replies", "artifact_access", "grants", "stars"} {
		if before[table] == "[]" {
			t.Fatalf("the fixture has no %s", table)
		}
	}
	must(t, firstErr(lib.Delete(ctx, owner, id), lib.Delete(ctx, owner, w.thread)))
	if gone := ofArtifact(t, s); gone["threads"] == before["threads"] || gone["stars"] == before["stars"] {
		t.Fatal("the delete left the artifact")
	}
	must(t, firstErr(lib.Restore(ctx, owner, id), lib.Restore(ctx, owner, w.thread)))
	wantSameRows(t, before, ofArtifact(t, s))
	must(t, lib.Restore(ctx, owner, id)) // again: nothing changes
	wantSameRows(t, before, ofArtifact(t, s))
	// Deleting and undoing once more starts from what is there now.
	must(t, firstErr(lib.Delete(ctx, owner, id), lib.Restore(ctx, owner, id)))
	wantSameRows(t, before, ofArtifact(t, s))
}

// Only the session that made a deleted artifact made it, and nobody once it is
// back.
func testMadeDeleted(t *testing.T, s Store) {
	w := newEditWork(t, s, "Plan")
	w.allow(t, s)
	lib := libraryOver(s.Library())
	made := func(o kernel.OwnerID, sessionID string) bool {
		t.Helper()
		ok, err := s.Library().MadeDeleted(ctx, o, sessionID, w.thread)
		must(t, err)
		return ok
	}
	if made(owner, w.a.SessionID) {
		t.Error("before the delete")
	}
	must(t, lib.Delete(ctx, owner, w.thread))
	if !made(owner, w.a.SessionID) || made(owner, w.ed.SessionID) || made("o_2", w.a.SessionID) {
		t.Errorf("deleted: the maker %v, an editor %v, another account %v; want only the maker",
			made(owner, w.a.SessionID), made(owner, w.ed.SessionID), made("o_2", w.a.SessionID))
	}
	must(t, lib.Restore(ctx, owner, w.thread))
	if made(owner, w.a.SessionID) {
		t.Error("after Undo")
	}
}

// A canvas gets its unpublished edits back, with their files.
func testUndeleteDraft(t *testing.T, s Store) {
	w := newFileWorld(s)
	posted, drafted := w.stored(t, "posted"), w.stored(t, "drafted")
	id, draftID := w.canvas(t, posted, drafted)
	before := ofArtifact(t, s)
	was, err := s.Library().GetDraft(ctx, owner, draftID)
	must(t, err)
	must(t, w.lib.Delete(ctx, owner, id))
	_, err = s.Library().GetDraft(ctx, owner, draftID)
	wantNotFound(t, err)
	w.clock.Advance(6 * 24 * time.Hour)
	w.sweep(t, 0)
	must(t, w.lib.Restore(ctx, owner, id))
	wantSameRows(t, before, ofArtifact(t, s))
	got, err := s.Library().GetDraft(ctx, owner, draftID)
	must(t, err)
	if !reflect.DeepEqual(got, was) {
		t.Fatalf("draft %+v, want %+v", got, was)
	}
	w.clock.Advance(3 * 24 * time.Hour)
	w.sweep(t, 0)
	w.wantKept(t, posted, drafted)
}

// A deleted artifact's files, and those only its draft has, outlive the purge
// of another artifact that shares them, until its own.
func testUndeleteSharedFiles(t *testing.T, s Store) {
	w := newFileWorld(s)
	posted, drafted := w.stored(t, "posted"), w.stored(t, "drafted")
	id, draftID := w.canvas(t, posted, drafted)
	other, _ := w.artifact(t, posted, drafted)
	must(t, w.lib.Delete(ctx, owner, other))
	w.clock.Advance(24 * time.Hour)
	must(t, w.lib.Delete(ctx, owner, id))
	w.clock.Advance(library.DeleteGrace - 24*time.Hour)
	w.sweep(t, 1)
	w.wantKept(t, posted, drafted)

	must(t, w.lib.Restore(ctx, owner, id))
	d, err := s.Library().GetDraft(ctx, owner, draftID)
	must(t, err)
	posts, err := s.Library().ListPosts(ctx, owner, id)
	must(t, err)
	if len(d.Files) != 1 || d.Files[0].SHA256 != drafted.SHA256 {
		t.Fatalf("the draft has files %+v, want %s", d.Files, drafted.Name)
	}
	if !strings.Contains(fmt.Sprintf("%+v", export(t, s, owner)["artifact_files"]), posted.SHA256) || len(posts) != 1 {
		t.Fatalf("%d versions, or %s is not on record as used", len(posts), posted.Name)
	}

	// Restored, it keeps them through another purge as well; its own takes
	// what it published.
	other, _ = w.artifact(t, posted, drafted)
	must(t, w.lib.Delete(ctx, owner, other))
	w.clock.Advance(library.DeleteGrace)
	w.sweep(t, 1)
	w.wantKept(t, posted, drafted)
	must(t, w.lib.Delete(ctx, owner, id))
	w.clock.Advance(library.DeleteGrace)
	w.sweep(t, 1)
	if w.recorded(t, posted) || !slices.Contains(w.blobs.deleted, posted.SHA256) {
		t.Fatalf("%s outlived the purge of the last artifact with it", posted.Name)
	}
}

// Search finds the artifact again by its title and by what is in it, and
// only once.
func testUndeleteSearch(t *testing.T, s Store) {
	lib := libraryOver(s.Library())
	mID, sID := seed(t, s)
	th := library.NewThread(library.Actor{Owner: owner, SessionID: sID, MachineID: mID}, "Báo cáo quarterly", t0)
	seq, err := th.AddPost(t0)
	must(t, err)
	must(t, s.Library().CreateThread(ctx, th))
	must(t, s.Library().CreatePost(ctx, &library.Post{ID: "p_words", Owner: owner, ThreadID: th.ID, Seq: seq, Title: th.Title,
		SessionID: sID, RetryID: "r", CreatedAt: t0, Attachments: []library.Attachment{{Template: "pipeline", Version: 1, Data: []byte(`{}`)}}}))
	find := func(word string) int {
		t.Helper()
		rows, err := s.Library().LibraryPage(ctx, owner, library.PageQuery{Limit: 10, Filter: library.Filter{Words: library.SearchWords(word)}})
		must(t, err)
		return len(rows)
	}
	words := []string{"quarterly", "bao", "pipeline"}
	for _, step := range []struct {
		do   func() error
		want int
	}{
		{func() error { return nil }, 1},
		{func() error { return lib.Delete(ctx, owner, th.ID) }, 0},
		{func() error { return lib.Restore(ctx, owner, th.ID) }, 1},
		{func() error { return lib.Delete(ctx, owner, th.ID) }, 0},
	} {
		must(t, step.do())
		for _, word := range words {
			if n := find(word); n != step.want {
				t.Fatalf("%q finds %d, want %d", word, n, step.want)
			}
		}
	}
}

// What was ended while the artifact was deleted stays ended: a revoked
// session, a removed machine, its rule and the questions it asked.
func testUndeleteEndedAccess(t *testing.T, s Store) {
	svc, lib := newRaceServices(s), libraryOver(s.Library())
	w := newAgentWork(t, s, "Plan", false)
	others := newRacePairs(t, s)
	revoked, removed, stays := others[0], others[1], others[2]
	grant(t, s, w.thread, permissiondomain.ScopeSession, revoked.sessionID)
	grant(t, s, w.thread, permissiondomain.ScopeSession, removed.sessionID)
	grant(t, s, w.thread, permissiondomain.ScopeMachine, removed.machineID)
	kept := grant(t, s, w.thread, permissiondomain.ScopeSession, stays.sessionID)
	rule, err := permissiondomain.NewRule(permissiondomain.RuleMachine, removed.machineID)
	must(t, err)
	must(t, s.Library().SaveArtifactSetting(ctx, owner, permissiondomain.Setting{ArtifactID: w.thread, Rule: rule, Hidden: true, UpdatedAt: t0}))
	must(t, lib.Delete(ctx, owner, w.thread))
	must(t, firstErr(svc.access.RevokeSession(ctx, owner, revoked.sessionID), svc.access.RemoveMachine(ctx, owner, removed.machineID),
		svc.access.RemoveMachine(ctx, owner, w.a.MachineID)))
	must(t, lib.Restore(ctx, owner, w.thread))
	wantGrants(t, s, w.thread, kept)
	set, err := s.Library().GetArtifactSetting(ctx, owner, w.thread)
	must(t, err)
	if set.Rule.Kind() != permissiondomain.RuleOwnerOnly || !set.Hidden {
		t.Fatalf("rule %q hidden %v, want only the owner, still hidden", set.Rule.Kind(), set.Hidden)
	}
	wantOpenQuestions(t, s, w, 0)
}

// A lower access level set meanwhile is not undone by a grant or a wider
// rule; an artifact that follows the level follows the new one.
func testUndeleteLowerLevel(t *testing.T, s Store) {
	svc, lib := newRaceServices(s), libraryOver(s.Library())
	reader := newRacePairs(t, s)[0]
	follows, open := newAgentWork(t, s, "Follows", false), newAgentWork(t, s, "Open", false)
	all, err := permissiondomain.NewRule(permissiondomain.RuleAllAgents, "")
	must(t, err)
	must(t, s.Library().SaveArtifactSetting(ctx, owner, permissiondomain.Setting{ArtifactID: open.thread, Rule: all, UpdatedAt: t0}))
	grant(t, s, follows.thread, permissiondomain.ScopeSession, reader.sessionID)
	must(t, firstErr(lib.Delete(ctx, owner, follows.thread), lib.Delete(ctx, owner, open.thread)))
	_, err = svc.perms.SetLevel(ctx, owner, int(permissiondomain.LevelOwnWork))
	must(t, err)
	must(t, firstErr(lib.Restore(ctx, owner, follows.thread), lib.Restore(ctx, owner, open.thread)))
	wantGrants(t, s, follows.thread)
	for id, want := range map[string]string{follows.thread: permissiondomain.RuleFollow, open.thread: permissiondomain.RuleOwnerOnly} {
		set, err := s.Library().GetArtifactSetting(ctx, owner, id)
		must(t, err)
		if set.Rule.Kind() != want {
			t.Fatalf("rule %q, want %q", set.Rule.Kind(), want)
		}
	}
}

// A grant two replies gave comes back while one of them is left, and goes
// when that one is taken back.
func testUndeleteReplyGrants(t *testing.T, s Store) {
	lib := libraryOver(s.Library())
	asker := newAgentWork(t, s, "Asks", false)
	c := ownerCanvas(t, s, "Rules")
	first, second := attach(t, lib, asker, c.ID), attach(t, lib, asker, c.ID)
	must(t, lib.Delete(ctx, owner, c.ID))
	must(t, lib.TakeBack(ctx, owner, first))
	must(t, lib.Restore(ctx, owner, c.ID))
	gs, err := s.Permission().ListGrants(ctx, owner, c.ID)
	must(t, err)
	if len(gs) != 1 || gs[0].ReplyID != second {
		t.Fatalf("grants %+v, want one from reply %s", gs, second)
	}
	must(t, lib.Delete(ctx, owner, c.ID))
	must(t, lib.TakeBack(ctx, owner, second))
	must(t, lib.Restore(ctx, owner, c.ID))
	wantGrants(t, s, c.ID)
}

// Retention doesn't delete an archived artifact again right after the undo.
func testUndeleteArchived(t *testing.T, s Store) {
	clock := kernel.NewFakeClock(t0)
	lib := library.NewService(library.Deps{Store: s.Library(), Files: storedFiles{}, Renderer: plainText{}, Clock: clock,
		Publisher: eventlog.NewBus(0)})
	c := ownerCanvas(t, s, "Old")
	must(t, lib.SetThreadStatus(ctx, owner, c.ID, library.ThreadStatusInput{Status: librarydomain.ThreadArchived}))
	_, err := lib.SetRetention(ctx, owner, 30)
	must(t, err)
	clock.Advance(31 * 24 * time.Hour)
	_, err = lib.Sweep(ctx)
	must(t, err)
	_, err = s.Library().GetThread(ctx, owner, c.ID)
	wantNotFound(t, err)
	must(t, lib.Restore(ctx, owner, c.ID))
	_, err = lib.Sweep(ctx)
	must(t, err)
	th, err := s.Library().GetThread(ctx, owner, c.ID)
	must(t, err)
	if !th.Archived() || th.Unread() {
		t.Fatalf("status %s, unread %v: want archived and read", th.Status, th.Unread())
	}
}

// Nobody else can undo a delete, nor the owner once the purge is due, even
// when the sweep hasn't run yet.
func testUndeleteRefused(t *testing.T, s Store) {
	clock := kernel.NewFakeClock(t0)
	lib := library.NewService(library.Deps{Store: s.Library(), Files: storedFiles{}, Renderer: plainText{}, Clock: clock,
		Publisher: eventlog.NewBus(0)})
	c := ownerCanvas(t, s, "Gone")
	wantNotFound(t, lib.Restore(ctx, owner, "t_never"))
	must(t, lib.Delete(ctx, owner, c.ID))
	wantNotFound(t, lib.Restore(ctx, "o_other", c.ID))
	clock.Advance(library.DeleteGrace - time.Millisecond)
	must(t, firstErr(lib.Restore(ctx, owner, c.ID), lib.Delete(ctx, owner, c.ID)))
	clock.Advance(library.DeleteGrace)
	wantNotFound(t, lib.Restore(ctx, owner, c.ID))
	res, err := lib.Sweep(ctx)
	if err != nil || res.Purged != 1 {
		t.Fatalf("sweep %+v %v", res, err)
	}
	wantNotFound(t, lib.Restore(ctx, owner, c.ID))
}

// DeletedBeforeUndo deletes an artifact, then makes its deleted mark one from
// before undo (forget), and checks that it is refused and still purged.
func DeletedBeforeUndo(t *testing.T, s Store, forget func() error) {
	w := newFileWorld(s)
	id, _ := w.artifact(t, w.stored(t, "pic"))
	must(t, w.lib.Delete(ctx, owner, id))
	must(t, forget())
	wantNotFound(t, w.lib.Restore(ctx, owner, id))
	w.clock.Advance(library.DeleteGrace)
	res, err := w.lib.Sweep(ctx)
	if err != nil || res.Purged != 1 {
		t.Fatalf("sweep %+v %v", res, err)
	}
}

// artifactLimit is a library.Quota with one limit for everyone.
type artifactLimit int64

func (l artifactLimit) Limits(kernel.OwnerID) kernel.AccountLimits {
	return kernel.AccountLimits{MaxArtifacts: int64(l)}
}

func limited(s Store, n int64) *library.Service {
	return library.NewService(library.Deps{Store: s.Library(), Files: storedFiles{}, Renderer: plainText{},
		Clock: kernel.NewFakeClock(t0), Publisher: eventlog.NewBus(0), Quota: artifactLimit(n)})
}

// A refused undo changes nothing, and works once there is room.
func testUndeleteLimits(t *testing.T, s Store) {
	lib := limited(s, 1)
	w := newAgentWork(t, s, "Agent's", false)
	must(t, lib.Delete(ctx, owner, w.thread))
	c := ownerCanvas(t, s, "First")
	if err := lib.Restore(ctx, owner, w.thread); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("over the artifact limit: %v", err)
	}
	_, err := lib.SaveDraft(ctx, owner, library.DraftInput{ArtifactID: c.ID, Title: "First", Body: "x"})
	must(t, err)
	must(t, lib.Delete(ctx, owner, c.ID))
	must(t, firstErr(lib.Restore(ctx, owner, w.thread), lib.Delete(ctx, owner, w.thread)))
	for i := range library.MaxDrafts {
		must(t, s.Library().CreateDraft(ctx, &library.Draft{ID: fmt.Sprintf("d_%d", i), Owner: owner, CreatedAt: t0, UpdatedAt: t0}))
	}
	// The canvas's draft doesn't count to the limit on drafts. The other
	// drafts will be artifacts, so the limit on those needs room for them.
	must(t, limited(s, library.MaxDrafts+1).Restore(ctx, owner, c.ID))
	_, err = s.Library().ArtifactDraft(ctx, owner, c.ID)
	must(t, err)
}

// grant lets a session or machine read the artifact, by the owner's hand.
func grant(t *testing.T, s Store, artifactID, scope, subject string) string {
	t.Helper()
	g, err := permissiondomain.NewGrant(permissiondomain.GrantSpec{Owner: owner, ArtifactID: artifactID, Scope: scope, SubjectID: subject,
		Origin: permissiondomain.OriginDirect}, t0)
	must(t, err)
	must(t, s.Permission().CreateGrant(ctx, g))
	return g.ID
}

func wantGrants(t *testing.T, s Store, artifactID string, ids ...string) {
	t.Helper()
	gs, err := s.Permission().ListGrants(ctx, owner, artifactID)
	must(t, err)
	got := make([]string, 0, len(gs))
	for _, g := range gs {
		got = append(got, g.ID)
	}
	if !slices.Equal(got, append([]string{}, ids...)) {
		t.Fatalf("grants of %s: %v, want %v", artifactID, got, ids)
	}
}

// wantOpenQuestions checks the artifact's kept count against its questions.
func wantOpenQuestions(t *testing.T, s Store, w agentWork, n int) {
	t.Helper()
	th, err := s.Library().GetThread(ctx, owner, w.thread)
	must(t, err)
	qs, err := s.Library().ListQuestions(ctx, owner, w.thread)
	must(t, err)
	open := 0
	for _, q := range qs {
		if q.Open() {
			open++
		}
	}
	if th.OpenQuestions != open || open != n {
		t.Fatalf("%s counts %d open questions and has %d, want %d", w.thread, th.OpenQuestions, open, n)
	}
}

// attach replies to the agent's post with one of the owner's artifacts.
func attach(t *testing.T, lib *library.Service, w agentWork, artifactID string) string {
	t.Helper()
	out, err := lib.AddReply(ctx, owner, library.ReplyInput{PostID: w.post, Kind: librarydomain.ReplyNote, Text: "use this",
		Artifacts: []string{artifactID}})
	must(t, err)
	return out.ReplyID
}
