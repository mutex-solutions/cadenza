package storetest

import (
	"fmt"
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// setupRaceCalls is how many setups or resets race on a fresh store. Argon2
// uses 64 MiB per call, so this stays small.
const setupRaceCalls = 2

// concurrently runs fn(0) … fn(n-1) at once and waits for them.
func concurrently(n int, fn func(i int)) {
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			fn(i)
		}()
	}
	close(start)
	wg.Wait()
}

// testSetupRace: concurrent setups on a fresh server leave one owner and one
// account; one call wins and the rest get a Conflict, so no password is
// overwritten.
func testSetupRace(t *testing.T, s Store) {
	t.Helper()
	svc := access.NewService(s.Access(), kernel.NewFakeClock(t0), eventlog.NewBus(0))
	passwords := make([]string, setupRaceCalls)
	errs := make([]error, setupRaceCalls)
	for i := range passwords {
		passwords[i] = fmt.Sprintf("owner password %d", i)
	}
	concurrently(setupRaceCalls, func(i int) { errs[i] = svc.Setup(ctx, passwords[i]) })
	winner := singleOwnerWinner(t, errs)
	o, err := s.Access().GetOwner(ctx)
	must(t, err)
	if o.ID != accessdomain.SingletonOwnerID {
		t.Fatalf("owner id = %q, want the singleton %q", o.ID, accessdomain.SingletonOwnerID)
	}
	if !access.VerifyPassword(passwords[winner], o.PasswordHash) {
		t.Fatal("the stored owner password is not the winner's")
	}
	acct, err := s.Access().Account(ctx, o.ID)
	must(t, err)
	if acct.Role != access.AccountOwner {
		t.Fatalf("owner account role = %q", acct.Role)
	}
}

// testResetPasswordRace: concurrent resets on a fresh server still create
// one owner: the first inserts it and later ones either update it or, if
// they raced the insert, get a Conflict. No second owner or account appears.
func testResetPasswordRace(t *testing.T, s Store) {
	t.Helper()
	svc := access.NewService(s.Access(), kernel.NewFakeClock(t0), eventlog.NewBus(0))
	passwords := make([]string, setupRaceCalls)
	errs := make([]error, setupRaceCalls)
	for i := range passwords {
		passwords[i] = fmt.Sprintf("reset password %d", i)
	}
	concurrently(setupRaceCalls, func(i int) { errs[i] = svc.ResetPassword(ctx, passwords[i]) })
	var succeeded []string
	for i, err := range errs {
		switch {
		case err == nil:
			succeeded = append(succeeded, passwords[i])
		case !kernel.Is(err, kernel.KindConflict):
			t.Fatalf("call %d: %v, want success or Conflict", i, err)
		}
	}
	if len(succeeded) == 0 {
		t.Fatal("no reset set the owner password")
	}
	o, err := s.Access().GetOwner(ctx)
	must(t, err)
	if o.ID != accessdomain.SingletonOwnerID {
		t.Fatalf("owner id = %q, want the singleton %q", o.ID, accessdomain.SingletonOwnerID)
	}
	matched := false
	for _, pw := range succeeded {
		matched = matched || access.VerifyPassword(pw, o.PasswordHash)
	}
	if !matched {
		t.Fatal("the stored owner password is not one of the successful resets")
	}
	acct, err := s.Access().Account(ctx, o.ID)
	must(t, err)
	if acct.Role != access.AccountOwner {
		t.Fatalf("owner account role = %q", acct.Role)
	}
}

// singleOwnerWinner checks one call succeeded and every other one got a
// Conflict; it returns the winner's index.
func singleOwnerWinner(t *testing.T, errs []error) int {
	t.Helper()
	winner := -1
	for i, err := range errs {
		switch {
		case err == nil && winner < 0:
			winner = i
		case err == nil:
			t.Fatalf("call %d also set up the owner", i)
		case !kernel.Is(err, kernel.KindConflict):
			t.Fatalf("call %d: %v, want Conflict", i, err)
		}
	}
	if winner < 0 {
		t.Fatal("no call set up the owner")
	}
	return winner
}

// testMintSessionRace: concurrent first mints for one agent session id all
// return the same session; overlapping mints share one key, and only the
// session's current key works.
func testMintSessionRace(t *testing.T, s Store) {
	t.Helper()
	svc := access.NewService(s.Access(), kernel.NewFakeClock(t0), eventlog.NewBus(0))
	m := &accessdomain.Machine{ID: "m_mint", Owner: owner, Name: "vm-mint", KeyHash: "kh_mint", CreatedAt: t0, LastSeenAt: t0}
	must(t, s.Access().CreateMachine(ctx, m))
	p := &accessdomain.Principal{Role: accessdomain.RoleMachine, Owner: owner, MachineID: m.ID}
	outs := make([]access.SessionKeyOutput, raceCalls)
	errs := make([]error, raceCalls)
	parallel(func(i int) {
		outs[i], errs[i] = svc.MintSessionKey(ctx, p, access.SessionKeyInput{Agent: "claude-code", AgentSessionID: "same", Cwd: "/w"})
	})
	keys := map[string]bool{}
	for i := range outs {
		if errs[i] != nil {
			t.Fatalf("mint %d: %v", i, errs[i])
		}
		if outs[i].SessionID == "" || outs[i].SessionID != outs[0].SessionID {
			t.Fatalf("mint %d returned session %q, want %q", i, outs[i].SessionID, outs[0].SessionID)
		}
		keys[outs[i].SessionKey] = true
	}
	got, err := s.Access().GetAgentSessionByExternal(ctx, m.ID, "claude-code", "same")
	must(t, err)
	if got.ID != outs[0].SessionID || got.Cwd != "/w" {
		t.Fatalf("stored session = %+v", got)
	}
	works := 0
	for key := range keys {
		_, err := svc.Authenticate(ctx, key)
		switch {
		case err == nil:
			works++
		case !kernel.Is(err, kernel.KindUnauthorized):
			t.Fatalf("authenticate key: %v", err)
		}
	}
	if works != 1 {
		t.Fatalf("%d distinct returned keys work, want the session's current key only", works)
	}
}

// testRemoveMachineClearsRules: removing a machine makes artifact rules that
// name it owner-only, keeping Hidden, so access never widens; another
// machine's rule stays.
func testRemoveMachineClearsRules(t *testing.T, s Store) {
	t.Helper()
	svc, since := seedMachineRules(t, s)
	must(t, svc.RemoveMachine(ctx, owner, "m_doomed"))
	checkMachineRulesCleared(t, s)
	checkRuleCleanupEvents(t, s, since)
	t.Run("asks", func(t *testing.T) { testRemoveMachineClosesAsks(t, s) })
}

// testRemoveMachineClosesAsks: a removed machine's open questions and publish
// requests close; another machine's stay.
func testRemoveMachineClosesAsks(t *testing.T, s Store) {
	t.Helper()
	svc := access.NewService(s.Access(), kernel.NewFakeClock(t0), eventlog.NewBus(0))
	statuses := func(sessionID string) (string, string) {
		q, err := s.Library().GetQuestion(ctx, owner, "q_"+sessionID)
		must(t, err)
		p, err := s.Sharing().GetPublishRequest(ctx, owner, "pr_"+sessionID)
		must(t, err)
		return q.Status, p.Status
	}
	var machines, sessions []string
	for range 2 {
		mID, _, sID, _ := keyed(t, s)
		machines, sessions = append(machines, mID), append(sessions, sID)
		must(t, s.Library().CreateQuestion(ctx, &library.Question{ID: "q_" + sID, Owner: owner, ThreadID: "t_" + sID, SessionID: sID,
			Text: "Ship it?", Status: librarydomain.QuestionOpen, RetryID: "r", CreatedAt: t0}))
		must(t, s.Sharing().CreatePublishRequest(ctx, &sharingdomain.PublishRequest{ID: "pr_" + sID, Owner: owner, SessionID: sID, MachineID: mID,
			ArtifactID: "t_" + sID, Dest: sharingdomain.DestPerson, To: "@bao", Status: sharingdomain.RequestOpen, CreatedAt: t0}))
	}
	must(t, svc.RemoveMachine(ctx, owner, machines[0]))
	if q, p := statuses(sessions[0]); q != librarydomain.QuestionDismissed || p != sharingdomain.RequestExpired {
		t.Fatalf("the removed machine's question is %s and its request %s", q, p)
	}
	if q, p := statuses(sessions[1]); q != librarydomain.QuestionOpen || p != sharingdomain.RequestOpen {
		t.Fatalf("another machine's question is %s and its request %s", q, p)
	}
}

func seedMachineRules(t *testing.T, s Store) (*access.Service, int64) {
	t.Helper()
	svc := access.NewService(s.Access(), kernel.NewFakeClock(t0), eventlog.NewBus(0))
	for _, id := range []string{"m_doomed", "m_kept"} {
		m := &accessdomain.Machine{ID: id, Owner: owner, Name: id, KeyHash: "kh_" + id, CreatedAt: t0, LastSeenAt: t0}
		must(t, s.Access().CreateMachine(ctx, m))
	}
	doomed, err := permissiondomain.NewRule(permissiondomain.RuleMachine, "m_doomed")
	must(t, err)
	kept, err := permissiondomain.NewRule(permissiondomain.RuleMachine, "m_kept")
	must(t, err)
	for _, set := range []permissiondomain.Setting{
		{ArtifactID: "t_plain", Rule: doomed, UpdatedAt: t0},
		{ArtifactID: "t_hidden", Rule: doomed, Hidden: true, UpdatedAt: t0},
		{ArtifactID: "t_kept", Rule: kept, UpdatedAt: t0},
	} {
		must(t, s.Permission().SaveArtifactSetting(ctx, owner, set))
	}
	since, err := s.Events().LatestSeq(ctx, owner)
	must(t, err)
	return svc, since
}

func checkMachineRulesCleared(t *testing.T, s Store) {
	t.Helper()
	if set, err := s.Permission().GetArtifactSetting(ctx, owner, "t_plain"); err != nil ||
		set.Rule.Kind() != permissiondomain.RuleOwnerOnly || set.Rule.MachineID() != "" || set.Hidden {
		t.Fatalf("plain rule must become owner-only after removal: %+v %v", set, err)
	}
	if set, err := s.Permission().GetArtifactSetting(ctx, owner, "t_hidden"); err != nil ||
		set.Rule.Kind() != permissiondomain.RuleOwnerOnly || set.Rule.MachineID() != "" || !set.Hidden {
		t.Fatalf("hidden rule must become owner-only and stay hidden: %+v %v", set, err)
	}
	if set, err := s.Permission().GetArtifactSetting(ctx, owner, "t_kept"); err != nil ||
		set.Rule.Kind() != permissiondomain.RuleMachine || set.Rule.MachineID() != "m_kept" {
		t.Fatalf("another machine's rule changed: %+v %v", set, err)
	}
}

func checkRuleCleanupEvents(t *testing.T, s Store, since int64) {
	t.Helper()
	evs, err := s.Events().ListEvents(ctx, owner, since, 100)
	must(t, err)
	changed, removed := int64(0), int64(0)
	for _, e := range evs {
		switch e.Kind {
		case eventlogdomain.EventAccessChanged:
			changed++
			if removed != 0 {
				t.Fatalf("rule cleared after the machine removal event: %+v", evs)
			}
		case eventlogdomain.EventMachineChanged:
			removed++
		}
	}
	if changed != 2 || removed != 1 {
		t.Fatalf("events: %d rule cleared, %d machine changed; want 2 and 1", changed, removed)
	}
}
