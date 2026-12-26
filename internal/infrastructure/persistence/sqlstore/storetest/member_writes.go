package storetest

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func invitedSession(t *testing.T, s Store) library.Caller {
	t.Helper()
	withAccounts(t, s)
	must(t, s.Sharing().SaveProfile(ctx, handled(owner, "ana")))
	m := &accessdomain.Machine{ID: kernel.NewID("m"), Owner: guest, Name: "home", KeyHash: kernel.NewID("k"), CreatedAt: t0, LastSeenAt: t0}
	must(t, s.Access().CreateMachine(ctx, m))
	a := &accessdomain.AgentSession{ID: kernel.NewID("s"), Owner: guest, MachineID: m.ID, Agent: "codex", ExternalID: kernel.NewID("x"), KeyHash: kernel.NewID("k"), CreatedAt: t0, LastUsedAt: t0}
	must(t, s.Access().CreateAgentSession(ctx, a))
	must(t, s.Permission().SetLevel(ctx, guest, permissiondomain.LevelEverything, t0))
	return library.Caller{Account: guest, SessionID: a.ID}
}

// Pause the write after Resolve and preparation, just before taking locks.
type pauseMemberWrite struct {
	library.Store
	ready, resume chan struct{}
}

func (p pauseMemberWrite) InTx(ctx context.Context, fn func(library.Repo) error) error {
	close(p.ready)
	<-p.resume
	return p.Store.InTx(ctx, fn)
}

func testMemberAgentWriteOrClose(t *testing.T, s Store) {
	caller := invitedSession(t, s)
	lib := libraryOver(s.Library())
	for _, action := range []string{"save", "comment"} {
		for _, end := range []string{"remove", "off"} {
			t.Run(action+"-"+end, func(t *testing.T) {
				id := note(t, s, action+end)
				person := editor(t, s, owner, id, guest)
				agent, err := lib.Resolve(ctx, caller, id, librarydomain.RoleEdit)
				must(t, err)
				gate := pauseMemberWrite{s.Library(), make(chan struct{}), make(chan struct{})}
				slow := libraryOver(gate)
				done := make(chan error, 1)
				go func() {
					var err error
					if action == "save" {
						_, err = slow.SharedNoteSave(ctx, agent, 1, "new")
					} else {
						_, err = slow.SharedComment(ctx, agent, "new")
					}
					done <- err
				}()
				select {
				case err := <-done:
					t.Fatalf("ended before taking locks: %v", err)
				case <-gate.ready:
				}
				if end == "off" {
					err = lib.SetMemberAgents(ctx, person, false)
				} else {
					err = remove(s, id, guest)
				}
				close(gate.resume)
				writeErr := <-done
				must(t, err)
				wantNotFound(t, writeErr)
				posts, err := s.Library().ListPosts(ctx, owner, id)
				must(t, err)
				replies, err := s.Library().ListReplies(ctx, owner, id)
				must(t, err)
				if len(posts) != 1 || len(replies) != 0 {
					t.Fatalf("%d versions, %d replies", len(posts), len(replies))
				}
				if day, _ := usedBy(t, s, person, t0); day != (library.MemberUse{}) {
					t.Fatal(day)
				}
			})
		}
	}
}

func testMemberAgentUse(t *testing.T, s Store) {
	caller := invitedSession(t, s)
	lib := libraryOver(s.Library())
	id := note(t, s, "Trip")
	person := editor(t, s, owner, id, guest)
	agent, err := lib.Resolve(ctx, caller, id, librarydomain.RoleEdit)
	must(t, err)
	reply, err := lib.SharedComment(ctx, agent, "hi")
	must(t, err)
	_, err = lib.SharedNoteSave(ctx, agent, 1, "text two")
	must(t, err)
	rep, err := s.Library().GetReply(ctx, owner, reply)
	must(t, err)
	post, err := s.Library().LatestPost(ctx, owner, id)
	must(t, err)
	who, byAgent, _, err := s.Library().VersionAuthor(ctx, owner, id, 2)
	must(t, err)
	if who != guest || !byAgent || rep.Author != guest || post.Author != guest || rep.AuthorAgent != "Codex" || post.AuthorAgent != "Codex" {
		t.Errorf("wrong writer: %s %t, reply %s/%s, post %s/%s", who, byAgent, rep.Author, rep.AuthorAgent, post.Author, post.AuthorAgent)
	}
	want := library.MemberUse{Bytes: 8, Versions: 1}
	if day, minute := usedBy(t, s, person, t0); day != want || minute != want {
		t.Fatalf("day %+v minute %+v", day, minute)
	}
	must(t, s.Library().InTx(ctx, func(r library.Repo) error {
		_, _, err := r.AddMemberUse(ctx, person, t0, library.MemberUse{Versions: library.MemberVersions - 1})
		return err
	}))
	if _, err := lib.SharedNoteSave(ctx, agent, 2, "three"); !kernel.Is(err, kernel.KindRateLimited) {
		t.Fatal(err)
	}
}
