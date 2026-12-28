package storetest

import (
	"context"
	"testing"
	"time"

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
		for _, end := range []string{"remove", "off", "view"} {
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
				switch end {
				case "off":
					err = lib.SetMemberAgents(ctx, person, false)
				case "view":
					err = s.Sharing().SaveSharePerson(ctx, opened(owner, id, guest))
				default:
					err = remove(s, id, guest)
				}
				close(gate.resume)
				writeErr := <-done
				must(t, err)
				if end != "view" {
					wantNotFound(t, writeErr)
				} else if !kernel.Is(writeErr, kernel.KindForbidden) { // it may open it still, so it is told why
					t.Errorf("made Can view beside the write: %v", writeErr)
				}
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
	reader := permissiondomain.Viewer{Owner: owner, MachineID: "m_reader", SessionID: "s_reader"}
	must(t, s.Permission().SetLevel(ctx, owner, permissiondomain.LevelEverything, t0))
	must(t, s.Library().RecordRead(ctx, owner, reader.SessionID, library.ReadVersion{ArtifactID: id, Version: 1}, t0))
	ups, err := s.Library().ArtifactUpdates(ctx, reader, 10)
	must(t, err)
	if len(ups) != 1 || ups[0].LatestVersion != 2 {
		t.Fatalf("updates: %+v", ups)
	}
	who, byAgent := ups[0].VersionAuthor, ups[0].ByAgent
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
	// The agent already commented once. Versions have a separate allowance.
	for range 29 {
		_, err = lib.AddReplyAs(ctx, person, library.ReplyInput{PostID: post.ID, Kind: librarydomain.ReplyNote, Text: "yes"})
		must(t, err)
	}
	if _, err = lib.SharedComment(ctx, agent, "one more"); !kernel.Is(err, kernel.KindRateLimited) {
		t.Fatalf("comment 31: want rate limit, got %v", err)
	}
}

func testLeavingKeepsCommentsButStopsDelivery(t *testing.T, s Store) {
	withAccounts(t, s)
	id := note(t, s, "Trip")
	person := editor(t, s, owner, id, guest)
	for i, delivered := range []*time.Time{nil, &t0} {
		must(t, s.Library().CreateReply(ctx, &library.Reply{ID: kernel.NewID("r"), ThreadID: id, Owner: owner, Author: guest,
			SessionID: "s_reader", Seq: int64(i + 1), Kind: librarydomain.ReplyNote, Text: "hello", CreatedAt: t0, DeliveredAt: delivered}))
	}
	must(t, handleService(s, nil).Leave(ctx, person))
	replies, err := s.Library().ListReplies(ctx, owner, id)
	must(t, err)
	if len(replies) != 2 || replies[0].SessionID != "" || replies[0].DeliveredAt != nil || replies[1].SessionID != "s_reader" || replies[1].DeliveredAt == nil {
		t.Fatalf("expected only the unread comment to lose its recipient: %+v", replies)
	}
}
