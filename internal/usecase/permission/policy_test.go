package permission

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
)

const owner = "o_1"

var (
	t0 = time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	// s1 made the artifacts; s2 is another session on its machine (vm0);
	// s3 runs on another machine (macbook).
	s1 = Viewer{Owner: owner, MachineID: "m_vm0", SessionID: "s_1"}
	s2 = Viewer{Owner: owner, MachineID: "m_vm0", SessionID: "s_2"}
	s3 = Viewer{Owner: owner, MachineID: "m_mac", SessionID: "s_3"}

	post   = Artifact{ID: "t_post", Owner: owner, Author: AuthorAgent, MachineID: "m_vm0", SessionID: "s_1"}
	canvas = Artifact{ID: "t_canvas", Owner: owner, Author: AuthorOwner}
)

// One row per level, viewer and artifact: what the level alone allows (R6).
func TestLevels(t *testing.T) {
	cases := []struct {
		level  Level
		viewer Viewer
		art    Artifact
		want   Decision
	}{
		{LevelOwnWork, s1, post, Read}, // a session always reads its own work
		{LevelOwnWork, s2, post, Ask},  // level 1: not another session's, even on the same machine
		{LevelOwnWork, s3, post, Ask},
		{LevelOwnWork, s1, canvas, Ask},
		{LevelSameMachine, s2, post, Read}, // level 2: the same machine
		{LevelSameMachine, s3, post, Ask},  // not macbook reading vm0's
		{LevelSameMachine, s2, canvas, Ask},
		{LevelAllAgents, s3, post, Read},  // level 3: any agent's work
		{LevelAllAgents, s3, canvas, Ask}, // never the owner's
		{LevelEverything, s3, post, Read},
		{LevelEverything, s3, canvas, Read}, // level 4: the owner's too
	}
	for _, c := range cases {
		got := NewPolicy(c.viewer, c.level, nil, nil).Decide(c.art)
		if got != c.want {
			t.Errorf("level %d, %s reading %s: %s, want %s", c.level, c.viewer.SessionID, c.art.ID, got, c.want)
		}
	}
}

// Anything the check doesn't positively allow is denied.
func TestDefaultDeny(t *testing.T) {
	var nilPolicy *Policy
	other := post
	other.Owner = "o_2"
	unknownAuthor := post
	unknownAuthor.Author = ""
	unknownAuthor.SessionID = "s_9"
	for name, d := range map[string]Decision{
		"nil policy":                 nilPolicy.Decide(post),
		"another owner's artifact":   NewPolicy(s1, LevelEverything, nil, nil).Decide(other),
		"an empty viewer":            NewPolicy(Viewer{}, LevelEverything, nil, nil).Decide(post),
		"a viewer with no session":   NewPolicy(Viewer{Owner: owner, MachineID: "m_vm0"}, LevelEverything, nil, nil).Decide(canvas),
		"an artifact with no id":     NewPolicy(s1, LevelEverything, nil, nil).Decide(Artifact{Owner: owner, Author: AuthorAgent}),
		"an unknown author, level 3": NewPolicy(s3, LevelAllAgents, nil, nil).Decide(unknownAuthor),
		"no level":                   NewPolicy(s2, 0, nil, nil).Decide(post),
	} {
		if d == Read {
			t.Errorf("%s: read", name)
		}
	}
}

// Hidden means hidden at every level: not listed, not covered by the level,
// only a grant opens it (R24a).
func TestHiddenOpensOnlyWithAGrant(t *testing.T) {
	hidden := []Setting{{ArtifactID: post.ID, Hidden: true}}
	for _, l := range []Level{LevelOwnWork, LevelSameMachine, LevelAllAgents, LevelEverything} {
		if d := NewPolicy(s2, l, hidden, nil).Decide(post); d != Unseen {
			t.Errorf("level %d: hidden is %s, want unseen", l, d)
		}
	}
	g := mustGrant(t, permissiondomain.ScopeSession, "s_2", post.ID)
	if d := NewPolicy(s2, LevelOwnWork, hidden, []Grant{*g}).Decide(post); d != Read {
		t.Fatalf("a grant must open a hidden artifact, got %s", d)
	}
	if d := NewPolicy(s3, LevelEverything, hidden, []Grant{*g}).Decide(post); d != Unseen {
		t.Fatalf("a grant for s2 must not open it for s3, got %s", d)
	}
}

// Rules other than Follow the level replace the level for one artifact,
// widening or narrowing it (R15, R17).
func TestRules(t *testing.T) {
	rule := func(kind, machine string) []Setting {
		r, err := NewRule(kind, machine)
		if err != nil {
			t.Fatal(err)
		}
		return []Setting{{ArtifactID: post.ID, Rule: r}}
	}
	cases := []struct {
		name     string
		settings []Setting
		level    Level
		viewer   Viewer
		want     Decision
	}{
		{"only you narrows level 4", rule(permissiondomain.RuleOwnerOnly, ""), LevelEverything, s2, Ask},
		{"only you still lets the author read", rule(permissiondomain.RuleOwnerOnly, ""), LevelEverything, s1, Read},
		{"one machine widens level 1", rule(permissiondomain.RuleMachine, "m_mac"), LevelOwnWork, s3, Read},
		{"one machine narrows level 3", rule(permissiondomain.RuleMachine, "m_mac"), LevelAllAgents, s2, Ask},
		{"all agents widens level 1", rule(permissiondomain.RuleAllAgents, ""), LevelOwnWork, s3, Read},
		{"follow is the level", rule(permissiondomain.RuleFollow, ""), LevelSameMachine, s3, Ask},
	}
	for _, c := range cases {
		if got := NewPolicy(c.viewer, c.level, c.settings, nil).Decide(post); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	all := rule(permissiondomain.RuleAllAgents, "")
	if d := NewPolicy(s3, LevelOwnWork, all, nil).Decide(canvas); d != Ask {
		t.Errorf("a rule on one artifact must not open another: %s", d)
	}
}

// Grants open what the level doesn't, for the session or machine they name.
func TestGrants(t *testing.T) {
	session := mustGrant(t, permissiondomain.ScopeSession, "s_3", canvas.ID)
	machine := mustGrant(t, permissiondomain.ScopeMachine, "m_mac", canvas.ID)
	if d := NewPolicy(s3, LevelOwnWork, nil, []Grant{*session}).Decide(canvas); d != Read {
		t.Errorf("session grant: %s", d)
	}
	if d := NewPolicy(s3, LevelOwnWork, nil, []Grant{*machine}).Decide(canvas); d != Read {
		t.Errorf("machine grant: %s", d)
	}
	if d := NewPolicy(s2, LevelOwnWork, nil, []Grant{*session, *machine}).Decide(canvas); d != Ask {
		t.Errorf("grants for macbook must not open it on vm0: %s", d)
	}
	foreign := *machine
	foreign.Owner = "o_2"
	if d := NewPolicy(s3, LevelOwnWork, nil, []Grant{foreign}).Decide(canvas); d != Ask {
		t.Errorf("another owner's grant must be ignored: %s", d)
	}
	if d := NewPolicy(s3, LevelOwnWork, nil, []Grant{*session}).Decide(post); d != Ask {
		t.Errorf("a grant opens only its own artifact: %s", d)
	}
}

// Changing the level never removes a grant (R69): narrowing to level 1
// leaves what was granted readable.
// Taking over another session's thread needs it seen, not hidden and not
// "Only you", whatever the level or grants say.
func TestAdoptable(t *testing.T) {
	ownerOnly, _ := NewRule(permissiondomain.RuleOwnerOnly, "")
	grant := mustGrant(t, permissiondomain.ScopeSession, s2.SessionID, post.ID)
	cases := []struct {
		name     string
		level    Level
		settings []Setting
		grants   []Grant
		want     bool
	}{
		{"listed at level 1", LevelOwnWork, nil, nil, true},
		{"readable at level 2", LevelSameMachine, nil, nil, true},
		{"hidden", LevelEverything, []Setting{{ArtifactID: post.ID, Hidden: true}}, nil, false},
		{"hidden even with a grant", LevelEverything, []Setting{{ArtifactID: post.ID, Hidden: true}}, []Grant{*grant}, false},
		{"only you", LevelEverything, []Setting{{ArtifactID: post.ID, Rule: ownerOnly}}, []Grant{*grant}, false},
	}
	for _, c := range cases {
		if got := NewPolicy(s2, c.level, c.settings, c.grants).Adoptable(post); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestNarrowingKeepsGrants(t *testing.T) {
	g := mustGrant(t, permissiondomain.ScopeMachine, "m_mac", post.ID)
	for _, l := range []Level{LevelEverything, LevelAllAgents, LevelSameMachine, LevelOwnWork} {
		if d := NewPolicy(s3, l, nil, []Grant{*g}).Decide(post); d != Read {
			t.Errorf("level %d: granted artifact is %s", l, d)
		}
	}
}

func TestParseLevel(t *testing.T) {
	for n := 1; n <= 4; n++ {
		if l, err := ParseLevel(n); err != nil || int(l) != n {
			t.Errorf("ParseLevel(%d) = %d, %v", n, l, err)
		}
	}
	for _, n := range []int{0, 5, -1} {
		if _, err := ParseLevel(n); err == nil {
			t.Errorf("ParseLevel(%d) accepted", n)
		}
	}
	if DefaultLevel != LevelSameMachine {
		t.Error("the default level must be same machine, as v0.1 behaves")
	}
}

func TestNewRule(t *testing.T) {
	if _, err := NewRule(permissiondomain.RuleMachine, ""); err == nil {
		t.Error("a machine rule needs a machine")
	}
	if _, err := NewRule("everyone", ""); err == nil {
		t.Error("unknown rule accepted")
	}
	r, err := NewRule(permissiondomain.RuleMachine, "m_1")
	if err != nil || r.Kind() != permissiondomain.RuleMachine || r.MachineID() != "m_1" || r.Follows() {
		t.Fatalf("machine rule = %+v, %v", r, err)
	}
	if FollowLevel.Kind() != permissiondomain.RuleFollow || !(Setting{}).IsDefault() || (Setting{Hidden: true}).IsDefault() {
		t.Error("the zero setting must follow the level and be listed")
	}
}

func mustGrant(t *testing.T, scope, subject, artifactID string) *Grant {
	t.Helper()
	g, err := NewGrant(GrantSpec{Owner: owner, ArtifactID: artifactID, Scope: scope, SubjectID: subject, Origin: permissiondomain.OriginDirect}, t0)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestNewGrantChecks(t *testing.T) {
	bad := []GrantSpec{
		{Owner: owner, Scope: permissiondomain.ScopeSession, SubjectID: "s", Origin: permissiondomain.OriginDirect},
		{Owner: owner, ArtifactID: "t", Scope: "everyone", SubjectID: "s", Origin: permissiondomain.OriginDirect},
		{Owner: owner, ArtifactID: "t", Scope: permissiondomain.ScopeMachine, Origin: permissiondomain.OriginDirect},
		{Owner: owner, ArtifactID: "t", Scope: permissiondomain.ScopeMachine, SubjectID: "m", Origin: "magic"},
		{Owner: owner, ArtifactID: "t", Scope: permissiondomain.ScopeMachine, SubjectID: "m", Origin: permissiondomain.OriginReply}, // which reply?
	}
	for _, g := range bad {
		if _, err := NewGrant(g, t0); err == nil {
			t.Errorf("NewGrant(%+v) accepted", g)
		}
	}
	g, err := NewGrant(GrantSpec{Owner: owner, ArtifactID: "t", Scope: permissiondomain.ScopeMachine, SubjectID: "m", Origin: permissiondomain.OriginReply,
		ReplyID: "r_1"}, t0)
	if err != nil || g.Wire().ReplyID != "r_1" || g.Wire().Origin != permissiondomain.OriginReply {
		t.Fatalf("a grant from a reply names it: %+v %v", g, err)
	}
}

// An unpublished artifact is unseen by every agent: no level, rule or
// grant opens it until the owner publishes it again (R3, R5).
func TestUnpublishedIsUnseen(t *testing.T) {
	taken := canvas
	taken.Unpublished = true
	rules := []Setting{{ArtifactID: canvas.ID, Rule: Rule{kind: permissiondomain.RuleAllAgents}}}
	grants := []Grant{{Owner: owner, ArtifactID: canvas.ID, Scope: permissiondomain.ScopeSession, SubjectID: s1.SessionID}}
	for _, p := range []*Policy{
		NewPolicy(s1, LevelEverything, nil, nil),
		NewPolicy(s1, LevelOwnWork, rules, nil),
		NewPolicy(s1, LevelOwnWork, nil, grants),
	} {
		if d := p.Decide(taken); d != Unseen {
			t.Fatalf("unpublished: %s", d)
		}
		if d := p.Decide(canvas); d != Read {
			t.Fatalf("published again: %s", d)
		}
	}
}
