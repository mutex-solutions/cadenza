package storetest

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// agentArchiveTests are the cases Run adds for agents archiving work.
func agentArchiveTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"AgentArchives":       testAgentArchives,
		"AgentArchivesDue":    testAgentArchivesDue,
		"ArchiveUndone":       testArchiveUndone,
		"AgentsArchiveOthers": testAgentsArchiveOthers,
		"UnsentMarks":         testUnsentMarks,
		"ShareRequestWaits":   testShareRequestWaits,
	}
}

// testAgentArchives: who archived an artifact and when the owner first saw it
// round-trip, and ending it forgets both.
func testAgentArchives(t *testing.T, s Store) {
	r := s.Library()
	id := archivedThread(t, s)
	if a, err := r.GetAgentArchive(ctx, owner, id); err != nil || a != nil {
		t.Fatalf("nobody archived it yet: %+v %v", a, err)
	}
	must(t, r.SaveAgentArchive(ctx, owner, id, library.AgentArchive{Agent: "codex", At: t0, Was: librarydomain.ThreadReady}))
	a, err := r.GetAgentArchive(ctx, owner, id)
	must(t, err)
	if a == nil || a.Agent != "codex" || !a.At.Equal(t0) || a.Was != librarydomain.ThreadReady || !a.SeenAt.IsZero() {
		t.Fatalf("saved: %+v", a)
	}
	seen, row := t0.Add(time.Hour), library.SeenArchive{ID: id, ArchivedAt: t0}
	must(t, r.SeeAgentArchive(ctx, owner, library.SeenArchive{ID: id, ArchivedAt: t0.Add(-time.Hour)}, seen))
	if a, err = r.GetAgentArchive(ctx, owner, id); err != nil || !a.SeenAt.IsZero() {
		t.Fatalf("an earlier archiving was seen, not this one: %+v %v", a, err)
	}
	must(t, r.SeeAgentArchive(ctx, owner, row, seen))
	must(t, r.SeeAgentArchive(ctx, owner, row, seen.Add(time.Hour)))
	if a, err = r.GetAgentArchive(ctx, owner, id); err != nil || !a.SeenAt.Equal(seen) {
		t.Fatalf("the first time counts: %+v %v", a, err)
	}
	must(t, r.EndAgentArchive(ctx, owner, id))
	if a, err := r.GetAgentArchive(ctx, owner, id); err != nil || a != nil {
		t.Fatalf("ended: %+v %v", a, err)
	}
}

// testAgentArchivesDue: retention takes what the owner archived, and what an
// agent did only from when the owner saw it.
func testAgentArchivesDue(t *testing.T, s Store) {
	r := s.Library()
	id := archivedThread(t, s)
	seen := t0.Add(time.Hour)
	expect := func(what string, before time.Time, want int) {
		t.Helper()
		if ids, err := r.ArchivedBefore(ctx, owner, before, 10); err != nil || len(ids) != want {
			t.Fatalf("%s: %v due, %v; want %d", what, ids, err, want)
		}
	}
	expect("archived by the owner", seen, 1)
	must(t, r.SaveAgentArchive(ctx, owner, id, library.AgentArchive{Agent: "codex", At: t0, Was: librarydomain.ThreadReady}))
	expect("not seen", t0.Add(48*time.Hour), 0)
	must(t, r.SeeAgentArchive(ctx, owner, library.SeenArchive{ID: id, ArchivedAt: t0}, seen))
	expect("before it was seen", seen.Add(-time.Minute), 0)
	expect("from when it was seen", seen, 1)
}

// testArchiveUndone: the owner's archiving is remembered with the artifact's
// status and times, names no agent, and its days count from when it was done.
func testArchiveUndone(t *testing.T, s Store) {
	lib := libraryAt(s.Library(), kernel.NewFakeClock(t0.Add(time.Hour)))
	mID, sID := seed(t, s)
	th := library.NewThread(library.Actor{Owner: owner, SessionID: sID, MachineID: mID}, "Approved", t0)
	th.Status, th.Summary, th.ReadAt = librarydomain.ThreadApproved, "All green.", t0.Add(time.Minute)
	must(t, s.Library().CreateThread(ctx, th))
	set := func(status string) {
		t.Helper()
		must(t, lib.SetThreadStatus(ctx, owner, th.ID, library.ThreadStatusInput{Status: status}))
	}
	set(librarydomain.ThreadArchived)
	put, err := s.Library().GetThread(ctx, owner, th.ID)
	must(t, err)
	if ids, err := s.Library().ArchivedBefore(ctx, owner, put.UpdatedAt, 10); err != nil || len(ids) != 1 {
		t.Fatalf("due from when the owner archived it: %v %v", ids, err)
	}
	page, err := lib.Library(ctx, owner, library.Query{Also: librarydomain.AlsoArchived})
	must(t, err)
	if len(page.Items) != 1 || page.Items[0].ArchivedBy != nil {
		t.Fatalf("in Archived: %+v", page.Items)
	}
	set(librarydomain.ThreadActive)
	got, err := s.Library().GetThread(ctx, owner, th.ID)
	must(t, err)
	if got.Status != th.Status || got.Summary != th.Summary || !got.UpdatedAt.Equal(t0) || !got.ReadAt.Equal(th.ReadAt) {
		t.Fatalf("brought back as %s %q, changed %v, read %v; it was %s %q, %v, %v", got.Status, got.Summary, got.UpdatedAt, got.ReadAt,
			th.Status, th.Summary, th.UpdatedAt, th.ReadAt)
	}
}

// testAgentsArchiveOthers: the setting is off until set, and apart from the days.
func testAgentsArchiveOthers(t *testing.T, s Store) {
	r := s.Library()
	if on, err := r.AgentsArchiveOthers(ctx, owner); err != nil || on {
		t.Fatalf("off when never set: %v %v", on, err)
	}
	must(t, r.SetRetention(ctx, owner, 30, t0))
	must(t, r.SetAgentsArchiveOthers(ctx, owner, true, t0))
	must(t, r.SetRetention(ctx, owner, 90, t0))
	on, err := r.AgentsArchiveOthers(ctx, owner)
	must(t, err)
	if days, err := r.GetRetention(ctx, owner); err != nil || days != 90 || !on {
		t.Fatalf("the two settings changed each other: %d %v %v", days, on, err)
	}
}

// testUnsentMarks: marks are per device, and a purge leaves neither them nor
// who archived the artifact.
func testUnsentMarks(t *testing.T, s Store) {
	r, id := s.Library(), archivedThread(t, s)
	expect := func(what string, since time.Time, want bool) {
		t.Helper()
		if got, err := r.UnsentSince(ctx, owner, id, since); err != nil || got != want {
			t.Fatalf("%s: %v %v", what, got, err)
		}
	}
	before := t0.Add(-time.Minute)
	expect("no device", before, false)
	must(t, r.MarkUnsent(ctx, owner, id, "phone", t0))
	must(t, r.MarkUnsent(ctx, owner, id, "laptop", t0))
	must(t, r.MarkUnsent(ctx, owner, id, "laptop", t0.Add(time.Hour)))
	expect("marked again later", t0, true)
	expect("marked before", t0.Add(time.Hour), false)
	must(t, r.ClearUnsent(ctx, owner, id, "laptop"))
	expect("the phone still has words", before, true)
	th, err := r.GetThread(ctx, owner, id)
	must(t, err)
	must(t, r.SaveAgentArchive(ctx, owner, id, library.AgentArchive{Agent: "codex", At: t0, Was: librarydomain.ThreadActive}))
	must(t, r.RemoveArtifact(ctx, th, t0))
	_, err = r.PurgeArtifact(ctx, owner, id, library.ContentFiles{})
	must(t, err)
	expect("purged", before, false)
	if a, err := r.GetAgentArchive(ctx, owner, id); err != nil || a != nil {
		t.Fatalf("a purge leaves %+v %v", a, err)
	}
}

// testShareRequestWaits: a request counts while it waits or goes out, and a
// no only when it is newer than the time asked about.
func testShareRequestWaits(t *testing.T, s Store) {
	mID, sID := seed(t, s)
	for status, want := range map[string]bool{sharingdomain.RequestOpen: true, sharingdomain.RequestPublishing: true, sharingdomain.RequestDenied: true,
		sharingdomain.RequestAllowed: false, sharingdomain.RequestExpired: false, sharingdomain.RequestUnsendable: false} {
		id := "t_" + status
		req := &sharingdomain.PublishRequest{ID: "pr_" + status, Owner: owner, SessionID: sID, MachineID: mID, ArtifactID: id,
			Dest: sharingdomain.DestPerson, To: "@bao", Status: status, CreatedAt: t0}
		if status == sharingdomain.RequestDenied {
			req.Status = sharingdomain.RequestOpen
		}
		must(t, s.Sharing().CreatePublishRequest(ctx, req))
		if status == sharingdomain.RequestDenied {
			req.Status, req.DecidedAt = status, t0
			must(t, s.Sharing().UpdatePublishRequest(ctx, req))
		}
		if got, err := s.Library().ShareRequestWaits(ctx, owner, id, t0.Add(-time.Second)); err != nil || got != want {
			t.Errorf("%s: %v %v, want %v", status, got, err, want)
		}
		later := want && status != sharingdomain.RequestDenied
		if got, err := s.Library().ShareRequestWaits(ctx, owner, id, t0); err != nil || got != later {
			t.Errorf("%s, a moment later: %v %v, want %v", status, got, err, later)
		}
		if got, err := s.Library().ShareRequestWaits(ctx, "o_someone_else", id, t0.Add(-time.Second)); err != nil || got {
			t.Errorf("%s, another account: %v %v", status, got, err)
		}
	}
}

// archivedThread is an agent's artifact, archived at t0.
func archivedThread(t *testing.T, s Store) string {
	t.Helper()
	mID, sID := seed(t, s)
	th := library.NewThread(library.Actor{Owner: owner, SessionID: sID, MachineID: mID}, "Old", t0)
	th.Status = librarydomain.ThreadArchived
	must(t, s.Library().CreateThread(ctx, th))
	return th.ID
}

// testArchiveImportsFromBeforeAgentArchives: an export made before agents
// could archive has no setting for it, which imports as off.
func testArchiveImportsFromBeforeAgentArchives(t *testing.T, s Store) {
	must(t, s.Library().SetRetention(ctx, owner, 30, t0))
	must(t, s.Library().SetAgentsArchiveOthers(ctx, mover, true, t0))
	rows := export(t, s, owner)
	delete(rows["retention_settings"][0], "agents_archive_others")
	must(t, s.Archive().ImportRows(ctx, mover, nil, tablesOf(rows)))
	on, err := s.Library().AgentsArchiveOthers(ctx, mover)
	must(t, err)
	if days, err := s.Library().GetRetention(ctx, mover); err != nil || days != 30 || on {
		t.Fatalf("imported %d days, agents archive others %v, %v", days, on, err)
	}
}
