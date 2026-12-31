package access_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

var ctx = context.Background()

func TestSetupLoginLogout(t *testing.T) {
	e := testkit.New(t)
	if has, _ := e.Access.HasOwner(ctx); has {
		t.Fatal("fresh server has no owner")
	}
	login := func(pw string) (string, error) {
		g, _, err := e.Signin.PasswordLogin(ctx, access.Client{}, pw)
		return g.Token, err
	}
	if _, err := login("anything at all"); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("login before setup: %v", err)
	}
	if err := e.Access.Setup(ctx, "short"); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatal("weak password accepted")
	}
	if err := e.Access.Setup(ctx, "correct horse battery"); err != nil {
		t.Fatal(err)
	}
	if err := e.Access.Setup(ctx, "another long password"); !kernel.Is(err, kernel.KindConflict) {
		t.Fatal("second setup must fail")
	}
	if _, err := login("wrong horse battery"); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatal("wrong password accepted")
	}
	tok, err := login("correct horse battery")
	if err != nil || !strings.HasPrefix(tok, accessdomain.PrefixWebSession) {
		t.Fatalf("login: %q %v", tok, err)
	}
	p, err := e.Access.Authenticate(ctx, tok)
	if err != nil || p.Role != accessdomain.RoleOwner {
		t.Fatalf("auth: %+v %v", p, err)
	}
	e.Clock.Advance(accessdomain.WebSessionTTL)
	if _, err := e.Access.Authenticate(ctx, tok); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatal("expired web session accepted")
	}
	tok, _ = login("correct horse battery")
	if err := e.Signin.Signout(ctx, tok); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Access.Authenticate(ctx, tok); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatal("logged-out token accepted")
	}
	if _, err := e.Access.Authenticate(ctx, "garbage"); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatal("garbage accepted")
	}
}

func TestResetPassword(t *testing.T) {
	e := testkit.New(t)
	if err := e.Access.ResetPassword(ctx, "first long password"); err != nil {
		t.Fatal(err)
	}
	if err := e.Access.ResetPassword(ctx, "second long password"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.Signin.PasswordLogin(ctx, access.Client{}, "first long password"); err == nil {
		t.Fatal("old password still works")
	}
	if _, _, err := e.Signin.PasswordLogin(ctx, access.Client{}, "second long password"); err != nil {
		t.Fatal(err)
	}
	if err := e.Access.ResetPassword(ctx, "x"); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatal("weak reset accepted")
	}
}

func TestPairingFlow(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	start, err := e.Access.PairStart(ctx, "vm-03", access.PairOrigin{Private: true, Addr: "192.168.1.20"})
	if err != nil {
		t.Fatal(err)
	}
	poll, err := e.Access.PairPoll(ctx, start.PairID, start.Secret)
	if err != nil || poll.Status != access.PairPending || poll.MachineKey != "" {
		t.Fatalf("pending poll: %+v %v", poll, err)
	}
	if _, err := e.Access.PairPoll(ctx, start.PairID, "wrong"); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatal("wrong secret accepted")
	}
	if _, err := e.Access.PairApprove(ctx, owner, "AAA-AAA", "x"); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatal("unknown code approved")
	}
	// People type codes loosely.
	appr, err := e.Access.PairApprove(ctx, owner, strings.ToLower(strings.ReplaceAll(start.Code, "-", "")), "")
	if err != nil || appr.Name != "vm-03" {
		t.Fatalf("approve: %+v %v", appr, err)
	}
	poll, err = e.Access.PairPoll(ctx, start.PairID, start.Secret)
	if err != nil || poll.Status != access.PairApproved || !strings.HasPrefix(poll.MachineKey, accessdomain.PrefixMachine) {
		t.Fatalf("approved poll: %+v %v", poll, err)
	}
	if _, err := e.Access.PairPoll(ctx, start.PairID, start.Secret); !kernel.Is(err, kernel.KindConflict) {
		t.Fatal("the machine key must be handed out only once")
	}
	p, err := e.Access.Authenticate(ctx, poll.MachineKey)
	if err != nil || p.Role != accessdomain.RoleMachine || p.MachineName != "vm-03" {
		t.Fatalf("machine auth: %+v %v", p, err)
	}
	list, _ := e.Access.Machines(ctx, person(owner))
	if len(list.Machines) != 1 || list.Machines[0].Name != "vm-03" {
		t.Fatalf("machines: %+v", list)
	}
}

func TestPairingExpires(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	start, _ := e.Access.PairStart(ctx, "box", access.PairOrigin{Private: true, Addr: "192.168.1.20"})
	e.Clock.Advance(accessdomain.PairingTTL)
	if poll, _ := e.Access.PairPoll(ctx, start.PairID, start.Secret); poll.Status != access.PairExpired {
		t.Fatalf("status %s", poll.Status)
	}
	if _, err := e.Access.PairApprove(ctx, owner, start.Code, "box"); !kernel.Is(err, kernel.KindConflict) {
		t.Fatal("expired code approved")
	}
}

func TestSessionKeys(t *testing.T) {
	e := testkit.New(t)
	owner, ownerTok := e.Owner(t)
	mk := e.Machine(t, "vm-03")
	m, _ := e.Access.Authenticate(ctx, mk)
	ownerP, _ := e.Access.Authenticate(ctx, ownerTok)
	if _, err := e.Access.MintSessionKey(ctx, ownerP, access.SessionKeyInput{Agent: "x", AgentSessionID: "y"}); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatal("only machine keys may mint session keys")
	}
	if _, err := e.Access.MintSessionKey(ctx, m, access.SessionKeyInput{Agent: "claude-code"}); !kernel.Is(err, kernel.KindInvalid) ||
		!strings.Contains(err.Error(), "--session") {
		t.Fatalf("missing session id must explain --session: %v", err)
	}
	a, err := e.Access.MintSessionKey(ctx, m, access.SessionKeyInput{Agent: "Claude-Code", AgentSessionID: "abc", Cwd: "/w"})
	if err != nil {
		t.Fatal(err)
	}
	// Resume: same agent session id, same session, new key; the old key stops.
	b, err := e.Access.MintSessionKey(ctx, m, access.SessionKeyInput{Agent: "claude-code", AgentSessionID: "abc"})
	if err != nil || b.SessionID != a.SessionID || b.SessionKey == a.SessionKey {
		t.Fatalf("resume: %+v vs %+v", a, b)
	}
	if _, err := e.Access.Authenticate(ctx, a.SessionKey); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatal("replaced key still works")
	}
	p, err := e.Access.Authenticate(ctx, b.SessionKey)
	if err != nil || p.Role != accessdomain.RoleSession || p.SessionID != b.SessionID || p.Agent != "claude-code" || p.MachineName != "vm-03" {
		t.Fatalf("session auth: %+v %v", p, err)
	}
	s, _ := e.Access.Session(ctx, owner, b.SessionID)
	if s.Cwd != "/w" {
		t.Fatal("cwd from the first mint must be kept when later mints omit it")
	}
	// Idle for 7 days: the key expires; minting again revives the session.
	e.Clock.Advance(accessdomain.SessionKeyIdleTTL)
	if _, err := e.Access.Authenticate(ctx, b.SessionKey); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatal("idle key accepted")
	}
	c, _ := e.Access.MintSessionKey(ctx, m, access.SessionKeyInput{Agent: "claude-code", AgentSessionID: "abc"})
	if c.SessionID != a.SessionID {
		t.Fatal("expired session must be revived, not replaced")
	}
	if err := e.Access.RevokeSession(ctx, owner, c.SessionID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Access.Authenticate(ctx, c.SessionKey); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatal("revoked key accepted")
	}
	// Revoking is final: the same agent session id gets no new key.
	d, err := e.Access.MintSessionKey(ctx, m, access.SessionKeyInput{Agent: "claude-code", AgentSessionID: "abc"})
	if !kernel.Is(err, kernel.KindUnauthorized) || d.SessionKey != "" {
		t.Fatalf("a revoked session must never come back: %+v, %v", d, err)
	}
	if _, err := e.Access.Authenticate(ctx, c.SessionKey); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatal("the revoked key must stay revoked")
	}
}

func TestSessionsList(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	mk := e.Machine(t, "vm-03")
	e.Session(t, mk, "a")
	e.Clock.Advance(time.Minute)
	_, b := e.Session(t, mk, "b")
	list, err := e.Access.Sessions(ctx, person(owner))
	if err != nil || len(list.Sessions) != 2 || list.Sessions[0].ID != b.SessionID || list.Sessions[0].Machine != "vm-03" {
		t.Fatalf("sessions: %+v %v", list, err)
	}
	if err := e.Access.RevokeSession(ctx, owner, b.SessionID); err != nil {
		t.Fatal(err)
	}
	if list, _ = e.Access.Sessions(ctx, person(owner)); len(list.Sessions) != 1 {
		t.Fatal("revoked sessions are not listed")
	}
}

// The sessions the permission check counts as readers: used since the given
// moment, not revoked, on a machine that is still there.
func TestActiveSessions(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	gone, mk := e.Machine(t, "vm-02"), e.Machine(t, "vm-03")
	e.Session(t, gone, "on a removed machine")
	e.Session(t, mk, "old")
	e.Clock.Advance(time.Hour)
	since := e.Clock.Now()
	e.Session(t, mk, "a")
	_, b := e.Session(t, mk, "b")
	_, c := e.Session(t, gone, "c")
	if err := e.Access.RevokeSession(ctx, owner, b.SessionID); err != nil {
		t.Fatal(err)
	}
	if err := e.Access.RemoveMachine(ctx, owner, c.MachineID); err != nil {
		t.Fatal(err)
	}
	all := permissiondomain.ReaderSet{All: true}
	got, err := e.Access.CountActiveSessions(ctx, owner, since, all)
	if err != nil || got != 1 {
		t.Fatalf("active sessions: %+v %v", got, err)
	}
	if other, err := e.Access.CountActiveSessions(ctx, "o_other", since, all); err != nil || other != 0 {
		t.Fatalf("another account's: %+v %v", other, err)
	}
}

func TestRenameMachineRefusesATakenName(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	m, _ := e.Access.Authenticate(ctx, e.Machine(t, "build-box"))
	other, _ := e.Access.Authenticate(ctx, e.Machine(t, "old-laptop"))
	if err := e.Access.RenameMachine(ctx, person(owner), other.MachineID, "Build-Box"); !kernel.Is(err, kernel.KindConflict) {
		t.Fatal("a name another computer has was accepted")
	}
	if err := e.Access.RenameMachine(ctx, person(owner), m.MachineID, "build-box"); err != nil {
		t.Fatal("a computer keeps its own name: ", err)
	}
	if err := e.Access.RemoveMachine(ctx, owner, m.MachineID); err != nil {
		t.Fatal(err)
	}
	if err := e.Access.RenameMachine(ctx, person(owner), other.MachineID, "build-box"); err != nil {
		t.Fatal("the name of a removed computer is free: ", err)
	}
}

func TestRenameAndRemoveMachine(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	mk := e.Machine(t, "vm-03")
	m, _ := e.Access.Authenticate(ctx, mk)
	sk, _ := e.Session(t, mk, "abc")
	if err := e.Access.RenameMachine(ctx, person(owner), m.MachineID, " "); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatal("empty name accepted")
	}
	if err := e.Access.RenameMachine(ctx, person(owner), m.MachineID, "build-box"); err != nil {
		t.Fatal(err)
	}
	if p, _ := e.Access.Authenticate(ctx, mk); p.MachineName != "build-box" {
		t.Fatal("rename lost")
	}
	if err := e.Access.RemoveMachine(ctx, owner, m.MachineID); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{mk, sk} {
		if _, err := e.Access.Authenticate(ctx, key); !kernel.Is(err, kernel.KindUnauthorized) {
			t.Fatal("keys of a removed machine must stop at once")
		}
	}
	if err := e.Access.RemoveMachine(ctx, owner, m.MachineID); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatal("removing twice")
	}
	if list, _ := e.Access.Machines(ctx, person(owner)); len(list.Machines) != 0 {
		t.Fatal("removed machine listed")
	}
}

func TestLastSeenIsThrottled(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	mk := e.Machine(t, "vm-03")
	e.Clock.Advance(30 * time.Second)
	if _, err := e.Access.Authenticate(ctx, mk); err != nil {
		t.Fatal(err)
	}
	list, _ := e.Access.Machines(ctx, person(owner))
	first := list.Machines[0].LastSeenAt
	e.Clock.Advance(2 * time.Minute)
	if _, err := e.Access.Authenticate(ctx, mk); err != nil {
		t.Fatal(err)
	}
	list, _ = e.Access.Machines(ctx, person(owner))
	if list.Machines[0].LastSeenAt <= first {
		t.Fatal("last seen not updated after a minute")
	}
}

// A machine keeps as many Vietnamese characters of its name as English ones.
func TestAMachinesNameIsCutByCharacters(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	name := strings.Repeat("ế", 64)
	mk := e.Machine(t, name+"ế") // the name comes with the pairing
	p, err := e.Access.Authenticate(ctx, mk)
	if err != nil || p.MachineName != name {
		t.Fatalf("paired as %q: %v", p.MachineName, err)
	}
	if err := e.Access.RenameMachine(ctx, person(owner), p.MachineID, "ộ"+name); err != nil {
		t.Fatal(err)
	}
	if p, err = e.Access.Authenticate(ctx, mk); err != nil || p.MachineName != "ộ"+strings.Repeat("ế", 63) {
		t.Fatalf("renamed to %q: %v", p.MachineName, err)
	}
}

func TestPairNamesAreDistinct(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	for i, want := range []string{"Studio", "studio 2", "Studio 3"} {
		start, err := e.Access.PairStart(ctx, "Studio", access.PairOrigin{})
		if err != nil {
			t.Fatal(err)
		}
		name := ""
		if i == 1 {
			name = "studio"
		}
		got, err := e.Access.PairApprove(ctx, owner, start.Code, name)
		if err != nil || got.Name != want {
			t.Fatalf("got %q want %q: %v", got.Name, want, err)
		}
	}
}
