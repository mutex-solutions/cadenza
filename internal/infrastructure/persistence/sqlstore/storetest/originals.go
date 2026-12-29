package storetest

// An artifact opened to other people: who gets in, their own marks and the trace.

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func originalTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"OriginalRequests":       testOriginalRequests,
		"OriginalAgent":          testOriginalAgent,
		"MentionDraft":           testMentionDraft,
		"MentionTurns":           testMentionTurns,
		"MentionCopy":            testMentionCopy,
		"MentionMailedCopy":      testMentionMailedCopy,
		"MentionCleanup":         testMentionCleanup,
		"MentionPermission":      testMentionPermission,
		"MentionQuote":           testMentionQuote,
		"LibraryMentions":        testLibraryMentions,
		"Mentions":               testMentions,
		"OriginalReach":          testOriginalReach,
		"OriginalOneOwner":       testOriginalOneOwner,
		"OriginalRowKeys":        testOriginalRowKeys,
		"OriginalSharedWith":     testOriginalSharedWith,
		"OriginalInvited":        testOriginalInvited,
		"CopiesSentToPeople":     testCopiesSentToPeople,
		"OriginalMarks":          testOriginalMarks,
		"OriginalTraceHow":       testOriginalTraceHow,
		"OriginalEvents":         testOriginalEvents,
		"OriginalPurge":          testOriginalPurge,
		"OriginalAccountDeleted": testOriginalAccountDeleted,
		"OriginalExport":         testOriginalExport,
		"OriginalReceipts":       testOriginalReceipts,
		"OriginalTraceTx":        testOriginalTraceTx,
		"OriginalRemovedRace":    testOriginalRemovedRace,
		"OriginalInvite":         testOriginalInvite,
		"OriginalLeastRole":      testOriginalLeastRole,
		"OriginalClosed":         testOriginalClosed,
		"OriginalTraceOpens":     testOriginalTraceOpens,
		"OriginalTraceWords":     testOriginalTraceWords,
		"OriginalTraceUndone":    testOriginalTraceUndone,
		"OriginalOthersCanEdit":  testOthersCanEdit,
		"OriginalPauseSync":      testPauseSync,
		"OriginalFirstShare":     testFirstShareReads,

		"OriginalTakedownRequests": testOriginalTakedownRequests,
	}
}

// guest is the account an owner's artifact is opened to.
const guest = kernel.OwnerID("o_guest")

func withAccounts(t *testing.T, s Store) {
	t.Helper()
	for id, email := range map[kernel.OwnerID]string{owner: "ana@example.com", guest: "eve@example.com", "o_third": "chi@example.com"} {
		must(t, s.Account().CreateAccount(ctx, &account.Account{ID: id, Email: email, Role: account.RoleMember, CreatedAt: t0}))
	}
}

func opened(of kernel.OwnerID, id string, who kernel.OwnerID) sharing.SharePerson {
	return sharing.SharePerson{Owner: of, ArtifactID: id, Person: who, Role: librarydomain.RoleView, State: librarydomain.ShareIn,
		CameBy: sharing.CameByHandle, CreatedAt: t0, AcceptedAt: t0}
}

func reach(t *testing.T, s Store, who kernel.OwnerID, id string) (library.Reach, bool) {
	t.Helper()
	x, err := libraryOver(s.Library()).Resolve(ctx, library.Caller{Account: who}, id, librarydomain.RoleView)
	if kernel.Is(err, kernel.KindNotFound) {
		return x, false
	}
	must(t, err)
	return x, true
}

// Each condition alone closes the artifact, and it opens again without it.
func testOriginalReach(t *testing.T, s Store) {
	withAccounts(t, s)
	id := newAgentWork(t, s, "Plan", false).thread
	st := s.Sharing()
	wants := func(when, role string) {
		t.Helper()
		x, in := reach(t, s, guest, id)
		if in != (role != "") || x.Role() != role {
			t.Errorf("%s: in %v as %q, want %q", when, in, x.Role(), role)
		}
		if in && (x.Owner() != owner || x.Caller() != guest || x.Owned()) {
			t.Errorf("%s: %+v", when, x)
		}
		listsName(t, s, when, guest, id, in)
		toldIf(t, s, when, id, in)
		summaryReach(t, s, when, id, in)
	}
	wants("nobody let them in", "")
	p := opened(owner, id, guest)
	must(t, st.SaveSharePerson(ctx, p))
	wants("in", librarydomain.RoleView)
	p.Role = librarydomain.RoleEdit
	must(t, st.SaveSharePerson(ctx, p))
	wants("in to edit", librarydomain.RoleEdit)
	for _, state := range []string{librarydomain.ShareInvited, librarydomain.ShareDeclined, librarydomain.ShareRemoved, librarydomain.ShareLeft, "", "IN"} {
		p.State = state
		must(t, st.SaveSharePerson(ctx, p))
		wants("state "+state, "")
	}
	p.State = librarydomain.ShareIn
	for _, role := range []string{librarydomain.RoleOwner, "", "admin"} {
		p.Role = role
		must(t, st.SaveSharePerson(ctx, p))
		wants("role "+role, "")
	}
	p.Role = librarydomain.RoleView
	must(t, st.SaveSharePerson(ctx, p))
	wants("in again", librarydomain.RoleView)
	for _, who := range []kernel.OwnerID{owner, guest} {
		at := t0
		_, err := s.Account().SetSuspended(ctx, who, &at)
		must(t, err)
		wants(string(who)+" is suspended", "")
		_, err = s.Account().SetSuspended(ctx, who, nil)
		must(t, err)
		wants(string(who)+" is back", librarydomain.RoleView)
	}
	for _, b := range [][2]kernel.OwnerID{{owner, guest}, {guest, owner}} {
		must(t, st.AddBlock(ctx, b[0], b[1], t0))
		wants(string(b[0])+" blocks "+string(b[1]), "")
		must(t, st.RemoveBlock(ctx, b[0], b[1]))
		wants("unblocked", librarydomain.RoleView)
	}
	must(t, st.AddBlock(ctx, "o_third", guest, t0))
	wants("somebody else blocks them", librarydomain.RoleView)
	if _, in := reach(t, s, "o_third", id); in {
		t.Error("another account gets in with their row")
	}
	lib := libraryOver(s.Library())
	must(t, lib.Delete(ctx, owner, id))
	wants("deleted", "")
	must(t, lib.Restore(ctx, owner, id))
	wants("deleted and back", "")
	must(t, st.SaveSharePerson(ctx, p))
	wants("let in again", librarydomain.RoleView)
	takeDown(t, s, owner, id)
	wants("taken down", "")
	if x, in := reach(t, s, owner, id); !in || !x.Owned() {
		t.Error("its owner still opens it")
	}
}

// rowOf is where a person stands with an artifact of the owner's.
func rowOf(t *testing.T, s Store, id string, who kernel.OwnerID) sharing.SharePerson {
	t.Helper()
	people, err := s.Sharing().ListSharePeople(ctx, owner, id)
	must(t, err)
	for _, p := range people {
		if p.Person == who {
			return p
		}
	}
	return sharing.SharePerson{}
}

// Only an invitation that still waits is accepted, and a link brings nobody
// back who was removed.
func testOriginalInvite(t *testing.T, s Store) {
	withAccounts(t, s)
	id := newAgentWork(t, s, "Plan", false).thread
	st := s.Sharing()
	accept := func(when string, want bool) {
		t.Helper()
		ok, err := st.AcceptShareInvite(ctx, owner, id, guest, t0)
		must(t, err)
		if _, in := reach(t, s, guest, id); ok != want || in != want {
			t.Errorf("%s: accepted %v and in %v, want %v", when, ok, in, want)
		}
	}
	accept("nobody invited them", false)
	p := opened(owner, id, guest)
	p.State, p.AcceptedAt = librarydomain.ShareInvited, time.Time{}
	for _, state := range []string{librarydomain.ShareDeclined, librarydomain.ShareRemoved, librarydomain.ShareLeft} {
		p.State = state
		must(t, st.SaveSharePerson(ctx, p))
		accept(state, false)
	}
	p.State, p.EndsAt = librarydomain.ShareInvited, t0
	must(t, st.SaveSharePerson(ctx, p))
	accept("the invitation has ended", false)
	p.EndsAt = t0.Add(time.Millisecond)
	must(t, st.SaveSharePerson(ctx, p))
	accept("invited", true)
	if at := rowOf(t, s, id, guest).AcceptedAt; !at.Equal(t0) {
		t.Errorf("accepted at %v", at)
	}

	lib := libraryOver(s.Library())
	must(t, st.SaveSharePerson(ctx, p))
	must(t, lib.Delete(ctx, owner, id))
	if ok, err := st.AcceptShareInvite(ctx, owner, id, guest, t0); err != nil || ok {
		t.Errorf("an invitation to a deleted artifact is accepted: %v %v", ok, err)
	}
	must(t, lib.Restore(ctx, owner, id))
	if _, in := reach(t, s, guest, id); in {
		t.Error("bringing the artifact back lets them in")
	}

	link := opened(owner, id, guest)
	link.CameBy, link.Role = sharing.CameByLink, librarydomain.RoleEdit
	must(t, st.SaveSharePerson(ctx, link))
	if got := rowOf(t, s, id, guest); got.State != librarydomain.ShareRemoved || got.Role != librarydomain.RoleView {
		t.Errorf("a link changed the row of somebody removed: %+v", got)
	}
	must(t, st.SaveSharePerson(ctx, opened(owner, id, guest)))
	if _, in := reach(t, s, guest, id); !in {
		t.Error("the owner gave it again, by name, and they are not in")
	}
}

// A call's least role is asked when it starts and again when it stores: who
// was let in to edit and may only view meanwhile changes nothing.
func testOriginalLeastRole(t *testing.T, s Store) {
	withAccounts(t, s)
	id := newAgentWork(t, s, "Plan", false).thread
	p := opened(owner, id, guest)
	lib := libraryOver(s.Library())
	for _, c := range []struct {
		role, least string
		in          bool
	}{{librarydomain.RoleView, librarydomain.RoleView, true}, {librarydomain.RoleView, librarydomain.RoleEdit, false},
		{librarydomain.RoleView, librarydomain.RoleOwner, false}, {librarydomain.RoleView, "", false}, {librarydomain.RoleEdit, librarydomain.RoleView, true},
		{librarydomain.RoleEdit, librarydomain.RoleEdit, true}, {librarydomain.RoleEdit, librarydomain.RoleOwner, false}} {
		p.Role = c.role
		must(t, s.Sharing().SaveSharePerson(ctx, p))
		if _, err := lib.Resolve(ctx, library.Caller{Account: guest}, id, c.least); (err == nil) != c.in {
			t.Errorf("a call for %q by somebody with %q: %v", c.least, c.role, err)
		} else if !c.in {
			wantNotFound(t, err)
		}
	}
	x, err := lib.Resolve(ctx, library.Caller{Account: guest}, id, librarydomain.RoleEdit)
	must(t, err)
	must(t, lib.StarShared(ctx, x, true))
	p.Role = librarydomain.RoleView
	must(t, s.Sharing().SaveSharePerson(ctx, p))
	wantNotFound(t, lib.StarShared(ctx, x, false))
	if _, err := lib.Resolve(ctx, library.Caller{Account: owner}, id, librarydomain.RoleOwner); err != nil {
		t.Errorf("the owner: %v", err)
	}
}

// The list says who can't open the artifact though their row says in, and one
// person's rows with one owner are found from either side.
func testOriginalClosed(t *testing.T, s Store) {
	withAccounts(t, s)
	id := newAgentWork(t, s, "Plan", false).thread
	st := s.Sharing()
	must(t, st.SaveSharePerson(ctx, opened(owner, id, guest)))
	must(t, st.SaveSharePerson(ctx, opened(owner, id, "o_third")))
	closed := func(when string, want bool) {
		t.Helper()
		_, in := reach(t, s, guest, id)
		if got := rowOf(t, s, id, guest); got.Closed != want || in == want || got.State != librarydomain.ShareIn {
			t.Errorf("%s: %+v, and in %v; want closed %v", when, got, in, want)
		}
		if rowOf(t, s, id, "o_third").Closed {
			t.Errorf("%s: closed for somebody else too", when)
		}
	}
	closed("in", false)
	at := t0
	_, err := s.Account().SetSuspended(ctx, guest, &at)
	must(t, err)
	closed("suspended", true)
	_, err = s.Account().SetSuspended(ctx, guest, nil)
	must(t, err)
	for _, b := range [][2]kernel.OwnerID{{owner, guest}, {guest, owner}} {
		must(t, st.AddBlock(ctx, b[0], b[1], t0))
		closed(string(b[0])+" blocks "+string(b[1]), true)
		must(t, st.RemoveBlock(ctx, b[0], b[1]))
	}
	rows, err := st.ListSharedWith(ctx, owner, guest)
	must(t, err)
	if len(rows) == 0 {
		t.Fatal("no row shared with them")
	}
	if len(rows) != 1 || rows[0].ArtifactID != id || rows[0].Person != guest || rows[0].Owner != owner {
		t.Errorf("shared with them: %+v", rows)
	}
	if back, err := st.ListSharedWith(ctx, guest, owner); err != nil || len(back) != 0 {
		t.Errorf("shared the other way: %+v %v", back, err)
	}
	must(t, st.SetShareState(ctx, rows[0], librarydomain.ShareLeft))
	if a, b := rowOf(t, s, id, guest).State, rowOf(t, s, id, "o_third").State; a != librarydomain.ShareLeft || b != librarydomain.ShareIn {
		t.Errorf("they left: %q, and the other one: %q", a, b)
	}
}

// Everything a line of the trace holds is read back, and a line with anything
// but ids and known words is refused.
func testOriginalTraceWords(t *testing.T, s Store) {
	id := newAgentWork(t, s, "Plan", false).thread
	l := library.TraceLine{Owner: owner, ArtifactID: id, By: librarydomain.ByAgent("s_1", owner), Action: librarydomain.TracePersonOut,
		SubjectKind: librarydomain.SubjectPerson, SubjectID: string(guest), LinkID: "sl_1", Version: 2, QuestionNo: 3,
		RoleFrom: librarydomain.RoleView, RoleTo: librarydomain.RoleEdit, At: t0}
	must(t, library.WriteTrace(ctx, s.Library(), l))
	before := traceOf(t, s, id)
	got := before[0]
	got.Seq, got.Agent, got.At = 0, "", l.At
	if got != l {
		t.Errorf("read back %+v, want %+v", got, l)
	}
	bad := l
	bad.SubjectID = "eve@example.com"
	if err := library.WriteTrace(ctx, s.Library(), bad); err == nil {
		t.Error("an address is written into the trace")
	}
	if n := len(traceOf(t, s, id)); n != len(before) {
		t.Errorf("%d lines, want %d", n, len(before))
	}
}

// A row somebody writes about an artifact that isn't theirs opens nothing, and
// takes nobody's row over.
func testOriginalOneOwner(t *testing.T, s Store) {
	withAccounts(t, s)
	id := newAgentWork(t, s, "Plan", false).thread
	forged := opened("o_third", id, guest)
	forged.Role = librarydomain.RoleEdit
	must(t, s.Sharing().SaveSharePerson(ctx, forged))
	if _, in := reach(t, s, guest, id); in {
		t.Fatal("a stranger let somebody into the owner's artifact")
	}
	theirs := newAgentWork(t, s, "Other", false).thread
	must(t, s.Sharing().SaveSharePerson(ctx, opened(owner, theirs, guest)))
	forged.ArtifactID, forged.State = theirs, librarydomain.ShareRemoved
	must(t, s.Sharing().SaveSharePerson(ctx, forged))
	if x, in := reach(t, s, guest, theirs); !in || x.Role() != librarydomain.RoleView {
		t.Error("a stranger changed the owner's row")
	}
	must(t, s.Library().EndSharing(ctx, "o_third", theirs, t0))
	if _, in := reach(t, s, guest, theirs); !in {
		t.Error("a stranger ended the owner's sharing")
	}
}

// Marks are each person's, and a mark after a removal is refused.
func testOriginalMarks(t *testing.T, s Store) {
	withAccounts(t, s)
	id := newAgentWork(t, s, "Plan", false).thread
	must(t, s.Sharing().SaveSharePerson(ctx, opened(owner, id, guest)))
	must(t, s.Sharing().SaveSharePerson(ctx, opened(owner, id, "o_third")))
	lib := libraryOver(s.Library())
	x, _ := reach(t, s, guest, id)
	third, _ := reach(t, s, "o_third", id)
	marks := func(x library.Reach) library.Marks {
		t.Helper()
		m, err := s.Library().MemberMarks(ctx, x)
		must(t, err)
		return m
	}
	if marks(x) != (library.Marks{}) {
		t.Fatalf("before any mark: %+v", marks(x))
	}
	must(t, lib.StarShared(ctx, x, true))
	must(t, lib.ReadShared(ctx, x))
	if m := marks(x); !m.ReadAt.Equal(t0) || !m.StarredAt.Equal(t0) || marks(third) != (library.Marks{}) {
		t.Fatalf("read and starred: %+v; the other one: %+v", m, marks(third))
	}
	must(t, lib.StarShared(ctx, x, false))
	if m := marks(x); !m.ReadAt.Equal(t0) || !m.StarredAt.IsZero() {
		t.Fatalf("without the star: %+v", m)
	}
	gone := opened(owner, id, guest)
	gone.State = librarydomain.ShareRemoved
	must(t, s.Sharing().SaveSharePerson(ctx, gone))
	wantNotFound(t, lib.StarShared(ctx, x, true))
	wantNotFound(t, lib.ReadShared(ctx, x))
	if m := marks(x); !m.StarredAt.IsZero() {
		t.Fatal("somebody removed starred it")
	}
}

func traceOf(t *testing.T, s Store, id string) []library.TraceLine {
	t.Helper()
	lines, err := s.Sharing().ListTrace(ctx, owner, id, math.MaxInt64, 100)
	must(t, err)
	return lines
}

// How a page or link changed is stored with the line and read back, for the
// owner and for agents, beside a line from before it was kept.
func testOriginalTraceHow(t *testing.T, s Store) {
	id := newAgentWork(t, s, "Plan", false).thread
	want := []string{librarydomain.TracePageChanged, librarydomain.Traced(librarydomain.TracePageChanged, librarydomain.HowOff),
		librarydomain.Traced(librarydomain.TraceLinkChanged, librarydomain.HowReset), librarydomain.Traced(librarydomain.TracePageTold, librarydomain.HowEmail)}
	for _, word := range want {
		l := library.TraceLine{Owner: owner, ArtifactID: id, By: library.ByPerson(owner), Action: word, At: t0}
		must(t, library.WriteTrace(ctx, s.Sharing(), l.About(librarydomain.SubjectCopy, "sc_1")))
	}
	agents, err := s.Sharing().ListAgentTrace(ctx, owner, id, math.MaxInt64, len(want))
	must(t, err)
	for i, word := range slices.Backward(want) {
		at := len(want) - 1 - i
		if got := traceOf(t, s, id)[at].Action; got != word || agents[at].Action != word {
			t.Errorf("line %d: %q and for agents %q, want %q", at, got, agents[at].Action, word)
		}
	}
}

func testOriginalAgent(t *testing.T, s Store) {
	withAccounts(t, s)
	w := newAgentWork(t, s, "Trip", false)
	must(t, s.Sharing().SaveProfile(ctx, handled(owner, "ana")))
	must(t, s.Sharing().SaveSharePerson(ctx, opened(owner, w.thread, guest)))
	x, ok := reach(t, s, guest, w.thread)
	if !ok {
		t.Fatal("no membership")
	}
	for _, on := range []bool{true, false, true} {
		must(t, s.Library().SetMemberAgents(ctx, x, on))
		for _, id := range []string{"", w.thread} {
			rows, err := s.Library().AgentOriginals(ctx, guest, id, 1)
			must(t, err)
			if (len(rows) == 1) != on || on && (rows[0].Handle != "ana" || rows[0].ID != w.thread) {
				t.Fatalf("on %v: %+v", on, rows)
			}
		}
		wantOriginalOrOwn(t, s, w.thread, on)
	}
	for _, kind := range []string{permissiondomain.RuleOwnerOnly, permissiondomain.RuleMachine, permissiondomain.RuleAllAgents} {
		rule, err := permissiondomain.NewRule(kind, "home")
		must(t, err)
		must(t, s.Permission().SaveArtifactSetting(ctx, guest, permissiondomain.Setting{ArtifactID: w.thread, Rule: rule, UpdatedAt: t0}))
		rows, err := s.Library().AgentOriginals(ctx, guest, w.thread, 1)
		must(t, err)
		if (len(rows) == 1) != (kind == permissiondomain.RuleAllAgents) {
			t.Errorf("rule %s: %+v", kind, rows)
		}
	}
}

func testOriginalRequests(t *testing.T, s Store) {
	withAccounts(t, s)
	id := newAgentWork(t, s, "Trip", false).thread
	must(t, s.Sharing().SaveProfile(ctx, handled(owner, "ana")))
	for _, who := range []kernel.OwnerID{owner, guest, "o_third"} {
		if who != owner {
			must(t, s.Sharing().SaveSharePerson(ctx, opened(owner, id, who)))
		}
		a, err := s.Permission().LockRequestArtifact(ctx, who, id)
		must(t, err)
		if a.Shared != (who != owner) || a.Owner != who || a.ID != id || a.Shared && a.Editable {
			t.Fatalf("target for %s: %+v", who, a)
		}
		v := pv1
		v.Owner = who
		req, err := permission.NewRequest(v, id, "read", false, t0)
		must(t, err)
		must(t, s.Permission().CreateRequest(ctx, req))
	}
	must(t, s.Sharing().SetShareState(ctx, opened(owner, id, guest), librarydomain.ShareLeft))
	if _, err := s.Permission().LockRequestArtifact(ctx, guest, id); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("left: %v", err)
	}
	for _, c := range []struct{ person, want kernel.OwnerID }{{guest, guest}, {"", "o_third"}} {
		closed, err := s.Library().ExpireMemberRequests(ctx, owner, id, c.person)
		must(t, err)
		if len(closed) != 1 || closed[0].Person != c.want || closed[0].SessionID != pv1.SessionID {
			t.Fatalf("closed: %+v", closed)
		}
	}
	if _, err := s.Permission().OpenRequest(ctx, owner, pv1.SessionID, id); err != nil {
		t.Fatal(err)
	}
}

func testOriginalTraceOpens(t *testing.T, s Store) {
	id := newAgentWork(t, s, "Plan", false).thread
	before := len(traceOf(t, s, id))
	for _, session := range []string{"s_first", "s_second"} {
		for _, version := range []int{1, 1, 2, 2} {
			line := library.TraceLine{Owner: owner, ArtifactID: id, By: librarydomain.ByAgent(session, guest), Action: librarydomain.TraceOpened, Version: version, At: t0}
			must(t, library.WriteTrace(ctx, s.Library(), line))
		}
	}
	if n := len(traceOf(t, s, id)) - before; n != 4 {
		t.Fatalf("got %d opens for two sessions and two versions", n)
	}
}
