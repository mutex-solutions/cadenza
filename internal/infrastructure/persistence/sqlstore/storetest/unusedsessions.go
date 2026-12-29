package storetest

import (
	"maps"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/keydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/keyuse"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// testUnusedSessions: a session last used before a time goes once nothing
// names it; a revoked one only when its machine is gone too. The live ones of a
// machine are counted, and the list of them has an end.
func testUnusedSessions(t *testing.T, s Store) {
	a, r := s.Access(), s.Library()
	mID, _ := seed(t, s)
	soon := t0.Add(time.Hour)
	add := func(machine string) string {
		t.Helper()
		_, id := seedOn(t, s, machine)
		return id
	}
	with := func(use func(id string)) string {
		t.Helper()
		id := add(mID)
		use(id)
		return id
	}
	thread := library.NewThread(library.Actor{Owner: owner, SessionID: with(func(string) {}), MachineID: mID}, "Plan", t0)
	must(t, r.CreateThread(ctx, thread))
	kept := map[string]string{
		"made an artifact": thread.SessionID,
		"read one": with(func(id string) {
			must(t, r.RecordRead(ctx, owner, id, library.ReadVersion{ArtifactID: thread.ID, Version: 1}, t0))
		}),
		"is in a trace": with(func(id string) {
			must(t, a.AddTrace(ctx, librarydomain.TraceLine{Owner: owner, ArtifactID: thread.ID, By: librarydomain.ByAgent(id, owner),
				Action: librarydomain.TraceOpened, Version: 1, At: t0}))
		}),
		"has a reply": with(func(id string) {
			must(t, r.CreateReply(ctx, &library.Reply{ID: "r_1", Owner: owner, ThreadID: thread.ID, SessionID: id, Kind: librarydomain.ReplyNote, Seq: 1, CreatedAt: t0}))
		}),
		"is muted": with(func(id string) {
			must(t, s.Permission().CreateMute(ctx, &permission.Mute{ID: "mu_1", Owner: owner, Scope: permissiondomain.ScopeSession, SubjectID: id, CreatedAt: t0}))
		}),
		"acknowledged replies":          with(func(id string) { must(t, r.SetCursor(ctx, id, 1)) }),
		"was used since":                with(func(id string) { must(t, a.TouchAgentSession(ctx, id, soon)) }),
		"was revoked, its machine here": with(func(id string) { revoke(t, s, id) }),
	}
	maps.Copy(kept, sessionsWithOneRow(t, s, mID, thread.ID, with))
	free := map[string]string{"left nothing": add(mID), "left nothing either": add(mID)}

	live := len(kept) + len(free) + 1 - 1 // and the seeded one, without the revoked one
	before, err := a.BeforeNewSession(ctx, mID, "claude-code", "new", t0.Add(-time.Millisecond))
	if err != nil || before.Live != live || before.Revoked {
		t.Fatalf("before a new session: %+v %v, want %d live", before, err, live)
	}
	if before, err = a.BeforeNewSession(ctx, mID, "claude-code", "new", t0); err != nil || before.Live != 1 {
		t.Fatalf("used since: %+v %v, want 1", before, err)
	}
	if list, err := a.ListAgentSessions(ctx, owner, 2); err != nil || len(list) != 2 || list[0].ID != kept["was used since"] {
		t.Fatalf("the two used last: %+v %v", list, err)
	}

	gone := &accessdomain.Machine{ID: kernel.NewID("m"), Owner: owner, Name: "gone", KeyHash: kernel.NewID("k"), CreatedAt: t0, LastSeenAt: t0}
	must(t, a.CreateMachine(ctx, gone))
	free["its machine is gone"] = add(gone.ID)
	revoke(t, s, free["its machine is gone"])
	must(t, a.RemoveMachine(ctx, owner, gone.ID, t0))

	for _, step := range []struct {
		what   string
		before time.Time
		limit  int
		want   int
	}{
		{"before any was unused for long", t0, 100, 0},
		{"one at a time", soon, 1, 1},
		{"the others", soon, 100, len(free)}, // and the seeded one
	} {
		if n, err := a.DeleteUnusedSessions(ctx, step.before, step.limit); err != nil || n != step.want {
			t.Fatalf("%s: %d %v, want %d", step.what, n, err, step.want)
		}
	}
	wantSessions(t, s, free, kept)
}

// WakeAtOnce wakes several idle sessions of one machine at the same moment,
// with room for only one more. fill gives the machine n sessions in use.
func WakeAtOnce(t *testing.T, s Store, fill func(machineID string, n int)) {
	t.Helper()
	const most, idle = 20_000, 6 // most: how many a machine may have in use
	a := s.Access()
	mID, _ := seed(t, s)
	now := t0.Add(accessdomain.SessionKeyIdleTTL)
	ids := make([]string, idle)
	for i := range ids {
		ids[i] = kernel.NewID("s")
		must(t, a.CreateAgentSession(ctx, &accessdomain.AgentSession{ID: ids[i], Owner: owner, MachineID: mID, Agent: "claude-code",
			ExternalID: "idle-" + ids[i], KeyHash: "old-" + ids[i], CreatedAt: t0, LastUsedAt: t0}))
	}
	fill(mID, most-1)
	svc := access.NewService(a, kernel.NewFakeClock(now), eventlog.NewBus(0))
	machine := &accessdomain.Principal{Role: accessdomain.RoleMachine, Owner: owner, MachineID: mID}
	mint := func(id string) (access.SessionKeyOutput, error) {
		return svc.MintSessionKey(ctx, machine, access.SessionKeyInput{Agent: "claude-code", AgentSessionID: "idle-" + id})
	}
	errs := make([]error, idle)
	concurrently(idle, func(i int) { _, errs[i] = mint(ids[i]) })
	woke := 0
	for i, id := range ids {
		as, err := a.GetAgentSession(ctx, owner, id)
		must(t, err)
		switch {
		case errs[i] == nil:
			woke++
			if out, err := mint(id); err != nil || out.SessionID != id {
				t.Errorf("a session in use asks for its key again: %+v, %v", out, err)
			}
		case !kernel.Is(errs[i], kernel.KindForbidden) || as.KeyHash != "old-"+id || as.RevokedAt != nil || !as.LastUsedAt.Equal(t0):
			t.Errorf("a refused session: %v, %+v; want it as it was", errs[i], as)
		}
	}
	before, err := a.BeforeNewSession(ctx, mID, "claude-code", "new", now.Add(-accessdomain.SessionKeyIdleTTL))
	must(t, err)
	if woke != 1 || before.Live != most {
		t.Errorf("%d sessions woke up and %d are in use, want 1 and %d", woke, before.Live, most)
	}
}

// sessionsWithOneRow are sessions that one other kind of row names each: a
// version in somebody else's artifact, a question, a permission, a request or
// an upload. Each keeps its session.
func sessionsWithOneRow(t *testing.T, s Store, mID, artifact string, with func(func(id string)) string) map[string]string {
	t.Helper()
	r := s.Library()
	kept := map[string]string{
		"wrote a version": with(func(id string) {
			must(t, r.CreatePost(ctx, &library.Post{ID: kernel.NewID("p"), Owner: owner, ThreadID: artifact, Seq: 2, Title: "t", SessionID: id,
				RetryID: "r", CreatedAt: t0}))
		}),
		"asked a question": with(func(id string) {
			must(t, r.CreateQuestion(ctx, &library.Question{ID: kernel.NewID("q"), Owner: owner, ThreadID: artifact, SessionID: id,
				Text: "Ship it?", Status: librarydomain.QuestionOpen, RetryID: "r", CreatedAt: t0}))
		}),
		"may read an artifact": with(func(id string) {
			must(t, s.Permission().CreateGrant(ctx, newGrant(t, artifact, permissiondomain.ScopeSession, id)))
		}),
		"asked to read one": with(func(id string) {
			x, err := permission.NewRequest(permissiondomain.Viewer{Owner: owner, MachineID: mID, SessionID: id}, artifact, "", false, t0)
			must(t, err)
			must(t, s.Permission().CreateRequest(ctx, x))
		}),
		"asked to send one": with(func(id string) {
			must(t, s.Sharing().CreatePublishRequest(ctx, &sharingdomain.PublishRequest{ID: kernel.NewID("pr"), Owner: owner, SessionID: id,
				MachineID: mID, ArtifactID: artifact, Dest: sharingdomain.DestPerson, To: "@bao", Status: sharingdomain.RequestOpen, CreatedAt: t0}))
		}),
		"uploaded a file": with(func(id string) { must(t, s.Files().RecordUpload(ctx, owner, sha('u'), id, t0)) }),
	}
	if keys, ok := s.(KeyStore); ok {
		kept["asked for a key"] = with(func(id string) {
			must(t, keys.Keys().InTx(ctx, func(k keyuse.Repo) error {
				return k.AddKeyRequest(ctx, &keydomain.Request{ID: kernel.NewID("kr"), Owner: owner, MachineID: mID, SessionID: id, HelperID: "h_1",
					Key: "k_1", Body: "r", Sig: "g", AskedAt: t0, Deadline: t0.Add(time.Hour), State: keydomain.RequestWaiting, Warned: "unknown"})
			}))
		})
	}
	return kept
}

// wantSessions checks which sessions are gone and which are still there, each by its reason.
func wantSessions(t *testing.T, s Store, free, kept map[string]string) {
	t.Helper()
	a := s.Access()
	for why, id := range free {
		if _, err := a.GetAgentSession(ctx, owner, id); !kernel.Is(err, kernel.KindNotFound) {
			t.Errorf("%s: %v, want it gone", why, err)
		}
	}
	for why, id := range kept {
		if _, err := a.GetAgentSession(ctx, owner, id); err != nil {
			t.Errorf("%s: %v, want it kept", why, err)
		}
	}
}

func revoke(t *testing.T, s Store, id string) {
	t.Helper()
	if ok, err := s.Access().RevokeAgentSession(ctx, owner, id, t0); err != nil || !ok {
		t.Fatalf("revoke: %v %v", ok, err)
	}
}
