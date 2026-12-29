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
	createErr error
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
	if s.createErr != nil {
		return s.createErr
	}
	if s.winnerKey == "" {
		s.winner = as
		return nil
	}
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
	store.winner = &accessdomain.AgentSession{ID: "s_1", MachineID: "m_1", LastUsedAt: svc.clock.Now()}
	if out, err := svc.MintSessionKey(context.Background(), machine, in); err != nil || out.SessionID != "s_1" {
		t.Fatalf("a session that exists: %+v %v", out, err)
	}
}

func TestOnlyStartedSessionsCountTowardsTheMinute(t *testing.T) {
	for _, tc := range []struct {
		name      string
		live      int
		createErr error
		want      kernel.Kind
	}{
		{"machine full", maxLiveSessions, nil, kernel.KindForbidden},
		{"insert failed", 0, kernel.Conflict("insert failed"), kernel.KindConflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &mintFakeStore{before: BeforeNewSession{Live: tc.live}, createErr: tc.createErr}
			svc := NewService(store, kernel.NewFakeClock(time.Unix(100, 0)), nil)
			machine := &accessdomain.Principal{Role: accessdomain.RoleMachine, Owner: "o_1", MachineID: "m_1"}
			in := SessionKeyInput{Agent: "claude-code", AgentSessionID: "one"}
			for range sessionsPerMinute {
				if _, err := svc.MintSessionKey(t.Context(), machine, in); !kernel.Is(err, tc.want) {
					t.Fatalf("refused session: %v, want %v", err, tc.want)
				}
			}
			store.before.Live, store.createErr = 0, nil
			if _, err := svc.MintSessionKey(t.Context(), machine, in); err != nil {
				t.Fatalf("starting a session once there is room: %v", err)
			}
		})
	}
}

// A session nobody used for so long that its key stopped working counts like
// a new one when it wakes up: under the limit it gets a key, past it none, and
// its old key stays as it was.
func TestAnIdleSessionWakesUpOnlyUnderTheLimit(t *testing.T) {
	now := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	machine := &accessdomain.Principal{Role: accessdomain.RoleMachine, Owner: "o_1", MachineID: "m_1"}
	in := SessionKeyInput{Agent: "claude-code", AgentSessionID: "one"}
	for name, tc := range map[string]struct {
		idle    time.Duration
		live    int
		refused bool
	}{
		"idle, one place left":         {accessdomain.SessionKeyIdleTTL, maxLiveSessions - 1, false},
		"idle, no place left":          {accessdomain.SessionKeyIdleTTL, maxLiveSessions, true},
		"nearly idle, no place left":   {accessdomain.SessionKeyIdleTTL - time.Millisecond, maxLiveSessions, false},
		"in use, far past the limit":   {time.Minute, 2 * maxLiveSessions, false},
		"idle for long, no place left": {80 * 24 * time.Hour, maxLiveSessions, true},
	} {
		t.Run(name, func(t *testing.T) {
			store := &mintFakeStore{before: BeforeNewSession{Live: tc.live},
				winner: &accessdomain.AgentSession{ID: "s_1", MachineID: "m_1", KeyHash: "old", LastUsedAt: now.Add(-tc.idle)}}
			out, err := NewService(store, kernel.NewFakeClock(now), nil).MintSessionKey(t.Context(), machine, in)
			if tc.refused {
				if !kernel.Is(err, kernel.KindForbidden) || store.winner.KeyHash != "old" || out.SessionKey != "" {
					t.Fatalf("%+v %v, key %s; want it refused and nothing changed", out, err, store.winner.KeyHash)
				}
				return
			}
			if err != nil || out.SessionID != "s_1" || store.winner.KeyHash != kernel.HashSecret(out.SessionKey) {
				t.Fatalf("%+v %v, want a new key for the same session", out, err)
			}
		})
	}
}

// Sessions that wake up count against how many a machine starts a minute.
func TestWakingSessionsShareTheLimitOfAMinute(t *testing.T) {
	now := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	store := &mintFakeStore{winner: &accessdomain.AgentSession{ID: "s_1", MachineID: "m_1", LastUsedAt: now.Add(-accessdomain.SessionKeyIdleTTL)}}
	svc := NewService(store, kernel.NewFakeClock(now), nil)
	machine := &accessdomain.Principal{Role: accessdomain.RoleMachine, Owner: "o_1", MachineID: "m_1"}
	for i := range sessionsPerMinute + 1 { // the store leaves the session idle
		_, err := svc.MintSessionKey(t.Context(), machine, SessionKeyInput{Agent: "claude-code", AgentSessionID: "one"})
		if refused := kernel.Is(err, kernel.KindRateLimited); refused != (i == sessionsPerMinute) || err != nil && !refused {
			t.Fatalf("waking session %d: %v", i+1, err)
		}
	}
}
