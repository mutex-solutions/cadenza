package access

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// mintFakeStore simulates two first mints racing: the winner commits
// between the loser's read and insert.
type mintFakeStore struct {
	Store
	mu        sync.Mutex
	winner    *accessdomain.AgentSession
	winnerKey string
	inTx      int
	rekeys    int
	before    BeforeNewSession
}

func (*mintFakeStore) LockRequests(context.Context, kernel.OwnerID, string) error { return nil }

func (*mintFakeStore) GetMachine(_ context.Context, owner kernel.OwnerID, id string) (*accessdomain.Machine, error) {
	return &accessdomain.Machine{ID: id, Owner: owner}, nil
}

func (s *mintFakeStore) InTx(_ context.Context, fn func(Repo) error) error {
	s.mu.Lock()
	s.inTx++
	s.mu.Unlock()
	return fn(s)
}

func (s *mintFakeStore) GetAgentSessionByExternal(context.Context, string, string, string) (*accessdomain.AgentSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.winner == nil {
		return nil, kernel.NotFound("agent session")
	}
	got := *s.winner
	return &got, nil
}

func (s *mintFakeStore) BeforeNewSession(context.Context, string, string, string, time.Time) (BeforeNewSession, error) {
	return s.before, nil
}

func (s *mintFakeStore) CreateAgentSession(_ context.Context, as *accessdomain.AgentSession) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.winner == nil {
		s.winner = &accessdomain.AgentSession{ID: "s_winner", Owner: as.Owner, MachineID: as.MachineID, Agent: as.Agent,
			ExternalID: as.ExternalID, Cwd: as.Cwd, Repo: as.Repo, KeyHash: kernel.HashSecret(s.winnerKey),
			CreatedAt: as.CreatedAt, LastUsedAt: as.LastUsedAt}
	}
	return kernel.Conflict("an agent session with this id exists already")
}

func (s *mintFakeStore) RekeyAgentSession(_ context.Context, k Rekey) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rekeys++
	if s.winner == nil || s.winner.RevokedAt != nil {
		return false, nil
	}
	s.winner.KeyHash = k.KeyHash
	return true, nil
}

// A mint that lost the insert returns Conflict and never rekeys the key the
// winner returned.
func TestMintSessionKeyConflictDoesNotRekeyWinner(t *testing.T) {
	winnerKey := kernel.NewSecret(accessdomain.PrefixSession)
	store := &mintFakeStore{winnerKey: winnerKey}
	svc := NewService(store, kernel.NewFakeClock(time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)), nil)
	machine := &accessdomain.Principal{Role: accessdomain.RoleMachine, Owner: "o_1", MachineID: "m_1"}
	_, err := svc.MintSessionKey(context.Background(), machine, SessionKeyInput{Agent: "claude-code", AgentSessionID: "same", Cwd: "/w"})
	if !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("the losing mint must return Conflict, got %v", err)
	}
	store.mu.Lock()
	inTx, rekeys, stored := store.inTx, store.rekeys, store.winner.KeyHash
	store.mu.Unlock()
	if inTx != 1 {
		t.Fatalf("the losing mint ran %d transactions, want 1 (no retry)", inTx)
	}
	if rekeys != 0 {
		t.Fatalf("the losing mint rekeyed the session %d times", rekeys)
	}
	if stored != kernel.HashSecret(winnerKey) {
		t.Fatal("the losing mint overwrote the winner's key")
	}
}

// Concurrent callers for one agent session share one in-flight mint.
func TestMintGroupSharesOneCall(t *testing.T) {
	group := newMintGroups()
	key := mintKey{owner: "o_1", machineID: "m_1", agent: "claude-code", external: "same"}
	call, leader := group.join(key)
	if !leader {
		t.Fatal("the first caller must lead the mint")
	}
	joined := make(chan *mintCall, 1)
	done := make(chan SessionKeyOutput, 1)
	go func() {
		follower, lead := group.join(key)
		joined <- follower
		if lead {
			return
		}
		<-follower.done
		done <- follower.out
	}()
	if follower := <-joined; follower != call {
		t.Fatal("the second concurrent caller must share the in-flight call")
	}
	want := SessionKeyOutput{SessionID: "s_1", SessionKey: "cz_sk_one"}
	call.out = want
	close(call.done)
	group.leave(key, call)
	if got := <-done; got != want {
		t.Fatalf("the follower got %+v, want the leader's %+v", got, want)
	}
	next, lead := group.join(key)
	if !lead || next == call {
		t.Fatal("a later mint must start a new call")
	}
	group.leave(key, next)
}

// A machine with too many live sessions starts no more, and one that has its
// session still gets a key for it.
func TestMintSessionKeyStopsAtTheMostLiveSessions(t *testing.T) {
	store := &mintFakeStore{before: BeforeNewSession{Live: maxLiveSessions}}
	svc := NewService(store, kernel.NewFakeClock(time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)), nil)
	machine := &accessdomain.Principal{Role: accessdomain.RoleMachine, Owner: "o_1", MachineID: "m_1"}
	in := SessionKeyInput{Agent: "claude-code", AgentSessionID: "one"}
	if _, err := svc.MintSessionKey(context.Background(), machine, in); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("one session past the most: %v", err)
	}
	store.winner = &accessdomain.AgentSession{ID: "s_1", MachineID: "m_1"}
	if out, err := svc.MintSessionKey(context.Background(), machine, in); err != nil || out.SessionID != "s_1" {
		t.Fatalf("a session that exists: %+v %v", out, err)
	}
}
