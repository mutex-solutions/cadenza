package permissiondomain

import (
	"testing"
	"time"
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

// pol is the policy of the default setting: agents edit only their own work.
func pol(v Viewer, level Level, settings []Setting, grants []Grant) *Policy {
	return NewPolicy(v, PolicyData{Level: level, Settings: settings, Grants: grants})
}

// One row per level, viewer and artifact: what the level alone allows.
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
		got := pol(c.viewer, c.level, nil, nil).Decide(c.art)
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
		"another owner's artifact":   pol(s1, LevelEverything, nil, nil).Decide(other),
		"an empty viewer":            pol(Viewer{}, LevelEverything, nil, nil).Decide(post),
		"a viewer with no session":   pol(Viewer{Owner: owner, MachineID: "m_vm0"}, LevelEverything, nil, nil).Decide(canvas),
		"an artifact with no id":     pol(s1, LevelEverything, nil, nil).Decide(Artifact{Owner: owner, Author: AuthorAgent}),
		"an unknown author, level 3": pol(s3, LevelAllAgents, nil, nil).Decide(unknownAuthor),
		"no level":                   pol(s2, 0, nil, nil).Decide(post),
	} {
		if d == Read {
			t.Errorf("%s: read", name)
		}
	}
}

// Hidden means hidden at every level: not listed, not covered by the level,
// only a grant opens it.
func TestHiddenOpensOnlyWithAGrant(t *testing.T) {
	hidden := []Setting{{ArtifactID: post.ID, Hidden: true}}
	for _, l := range []Level{LevelOwnWork, LevelSameMachine, LevelAllAgents, LevelEverything} {
		if d := pol(s2, l, hidden, nil).Decide(post); d != Unseen {
			t.Errorf("level %d: hidden is %s, want unseen", l, d)
		}
	}
	g := mustGrant(t, ScopeSession, "s_2", post.ID)
	if d := pol(s2, LevelOwnWork, hidden, []Grant{*g}).Decide(post); d != Read {
		t.Fatalf("a grant must open a hidden artifact, got %s", d)
	}
	if d := pol(s3, LevelEverything, hidden, []Grant{*g}).Decide(post); d != Unseen {
		t.Fatalf("a grant for s2 must not open it for s3, got %s", d)
	}
}

// Rules other than Follow the level replace the level for one artifact,
// widening or narrowing it.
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
		{"only you narrows level 4", rule(RuleOwnerOnly, ""), LevelEverything, s2, Ask},
		{"only you still lets the author read", rule(RuleOwnerOnly, ""), LevelEverything, s1, Read},
		{"one machine widens level 1", rule(RuleMachine, "m_mac"), LevelOwnWork, s3, Read},
		{"one machine narrows level 3", rule(RuleMachine, "m_mac"), LevelAllAgents, s2, Ask},
		{"all agents widens level 1", rule(RuleAllAgents, ""), LevelOwnWork, s3, Read},
		{"follow is the level", rule(RuleFollow, ""), LevelSameMachine, s3, Ask},
	}
	for _, c := range cases {
		if got := pol(c.viewer, c.level, c.settings, nil).Decide(post); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	all := rule(RuleAllAgents, "")
	if d := pol(s3, LevelOwnWork, all, nil).Decide(canvas); d != Ask {
		t.Errorf("a rule on one artifact must not open another: %s", d)
	}
}

// Grants open what the level doesn't, for the session or machine they name.
func TestGrants(t *testing.T) {
	session := mustGrant(t, ScopeSession, "s_3", canvas.ID)
	machine := mustGrant(t, ScopeMachine, "m_mac", canvas.ID)
	if d := pol(s3, LevelOwnWork, nil, []Grant{*session}).Decide(canvas); d != Read {
		t.Errorf("session grant: %s", d)
	}
	if d := pol(s3, LevelOwnWork, nil, []Grant{*machine}).Decide(canvas); d != Read {
		t.Errorf("machine grant: %s", d)
	}
	if d := pol(s2, LevelOwnWork, nil, []Grant{*session, *machine}).Decide(canvas); d != Ask {
		t.Errorf("grants for macbook must not open it on vm0: %s", d)
	}
	foreign := *machine
	foreign.Owner = "o_2"
	if d := pol(s3, LevelOwnWork, nil, []Grant{foreign}).Decide(canvas); d != Ask {
		t.Errorf("another owner's grant must be ignored: %s", d)
	}
	if d := pol(s3, LevelOwnWork, nil, []Grant{*session}).Decide(post); d != Ask {
		t.Errorf("a grant opens only its own artifact: %s", d)
	}
}

func TestNarrowingKeepsGrants(t *testing.T) {
	g := mustGrant(t, ScopeMachine, "m_mac", post.ID)
	for _, l := range []Level{LevelEverything, LevelAllAgents, LevelSameMachine, LevelOwnWork} {
		if d := pol(s3, l, nil, []Grant{*g}).Decide(post); d != Read {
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
	if _, err := NewRule(RuleMachine, ""); err == nil {
		t.Error("a machine rule needs a machine")
	}
	if _, err := NewRule("everyone", ""); err == nil {
		t.Error("unknown rule accepted")
	}
	r, err := NewRule(RuleMachine, "m_1")
	if err != nil || r.Kind() != RuleMachine || r.MachineID() != "m_1" || r.Follows() {
		t.Fatalf("machine rule = %+v, %v", r, err)
	}
	if FollowLevel.Kind() != RuleFollow || !(Setting{}).IsDefault() || (Setting{Hidden: true}).IsDefault() {
		t.Error("the zero setting must follow the level and be listed")
	}
}

func mustGrant(t *testing.T, scope, subject, artifactID string) *Grant {
	t.Helper()
	g, err := NewGrant(GrantSpec{Owner: owner, ArtifactID: artifactID, Scope: scope, SubjectID: subject, Origin: OriginDirect}, t0)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestNewGrantChecks(t *testing.T) {
	bad := []GrantSpec{
		{Owner: owner, Scope: ScopeSession, SubjectID: "s", Origin: OriginDirect},
		{Owner: owner, ArtifactID: "t", Scope: "everyone", SubjectID: "s", Origin: OriginDirect},
		{Owner: owner, ArtifactID: "t", Scope: ScopeMachine, Origin: OriginDirect},
		{Owner: owner, ArtifactID: "t", Scope: ScopeMachine, SubjectID: "m", Origin: "magic"},
		{Owner: owner, ArtifactID: "t", Scope: ScopeMachine, SubjectID: "m", Origin: OriginReply}, // which reply?
	}
	for _, g := range bad {
		if _, err := NewGrant(g, t0); err == nil {
			t.Errorf("NewGrant(%+v) accepted", g)
		}
	}
	g, err := NewGrant(GrantSpec{Owner: owner, ArtifactID: "t", Scope: ScopeMachine, SubjectID: "m", Origin: OriginReply,
		ReplyID: "r_1"}, t0)
	if err != nil || g.ReplyID != "r_1" || g.Origin != OriginReply {
		t.Fatalf("a grant from a reply names it: %+v %v", g, err)
	}
}

// An unpublished artifact is unseen by every agent: no level, rule or
// grant opens it until the owner publishes it again.
func TestUnpublishedIsUnseen(t *testing.T) {
	taken := canvas
	taken.Unpublished = true
	rules := []Setting{{ArtifactID: canvas.ID, Rule: Rule{kind: RuleAllAgents}}}
	grants := []Grant{{Owner: owner, ArtifactID: canvas.ID, Scope: ScopeSession, SubjectID: s1.SessionID}}
	for _, p := range []*Policy{
		pol(s1, LevelEverything, nil, nil),
		pol(s1, LevelOwnWork, rules, nil),
		pol(s1, LevelOwnWork, nil, grants),
	} {
		if d := p.Decide(taken); d != Unseen {
			t.Fatalf("unpublished: %s", d)
		}
		if d := p.Decide(canvas); d != Read {
			t.Fatalf("published again: %s", d)
		}
	}
}

// With "Each other's work too", a session edits any agent's work it can
// read. The owner's canvas, a Can view grant and the owner's no stay as they
// are; with "Only their own work" reading never gives editing.
func TestAgentsEditEachOther(t *testing.T) {
	post, canvas := post, canvas
	post.Editable, canvas.Editable = true, true
	upload := Artifact{ID: "t_up", Owner: owner, Author: AuthorOwner}
	view := mustGrant(t, ScopeSession, s2.SessionID, post.ID)
	edit := *mustGrant(t, ScopeSession, s2.SessionID, post.ID)
	edit.CanEdit = true
	canvasEdit := *mustGrant(t, ScopeSession, s2.SessionID, canvas.ID)
	canvasEdit.CanEdit = true
	machine := mustGrant(t, ScopeMachine, s3.MachineID, post.ID)
	no := []Refusal{{ArtifactID: post.ID, SessionID: s2.SessionID}}
	cases := []struct {
		name   string
		viewer Viewer
		data   PolicyData
		art    Artifact
		want   string
	}{
		{"own work only: a reader", s2, PolicyData{Level: LevelSameMachine}, post, EditNo},
		{"own work only: a grant", s2, PolicyData{Level: LevelSameMachine, Grants: []Grant{edit}}, post, EditGrant},
		{"each other: a reader at its level", s2, PolicyData{Level: LevelSameMachine, AgentsEdit: AgentsEditEachOther}, post, EditSetting},
		{"each other: a reader by its computer's grant", s3, PolicyData{Level: LevelOwnWork, AgentsEdit: AgentsEditEachOther, Grants: []Grant{*machine}}, post, EditSetting},
		{"each other: it can't read", s3, PolicyData{Level: LevelSameMachine, AgentsEdit: AgentsEditEachOther}, post, EditNo},
		{"each other: Can view beats it", s2, PolicyData{Level: LevelSameMachine, AgentsEdit: AgentsEditEachOther, Grants: []Grant{*view}}, post, EditNo},
		{"each other: the owner's no beats it", s2, PolicyData{Level: LevelSameMachine, AgentsEdit: AgentsEditEachOther, Refused: no}, post, EditNo},
		{"each other: a no for another session", s2, PolicyData{Level: LevelSameMachine, AgentsEdit: AgentsEditEachOther,
			Refused: []Refusal{{ArtifactID: post.ID, SessionID: "s_9"}}}, post, EditSetting},
		{"each other: Can edit beats an older no", s2, PolicyData{Level: LevelSameMachine, AgentsEdit: AgentsEditEachOther, Grants: []Grant{edit}, Refused: no}, post, EditGrant},
		{"each other: the owner's canvas needs a grant", s2, PolicyData{Level: LevelEverything, AgentsEdit: AgentsEditEachOther}, canvas, EditNo},
		{"each other: the owner's canvas with a grant", s2, PolicyData{Level: LevelEverything, AgentsEdit: AgentsEditEachOther, Grants: []Grant{canvasEdit}}, canvas, EditGrant},
		{"each other: an upload", s2, PolicyData{Level: LevelEverything, AgentsEdit: AgentsEditEachOther}, upload, EditNo},
	}
	for _, c := range cases {
		p := NewPolicy(c.viewer, c.data)
		if got := p.EditBy(c.art); got != c.want || p.MayEdit(c.art) != (c.want != EditNo) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestParseAgentsEdit(t *testing.T) {
	for _, ok := range []string{"own", "each_other"} {
		if v, err := ParseAgentsEdit(ok); err != nil || string(v) != ok {
			t.Errorf("%s: %q, %v", ok, v, err)
		}
	}
	for _, bad := range []string{"", "all", "Own"} {
		if _, err := ParseAgentsEdit(bad); err == nil {
			t.Errorf("%q passed", bad)
		}
	}
}

func TestSharedOriginalHonorsNarrowerRulesEvenWithAGrant(t *testing.T) {
	a := Artifact{ID: "shared", Owner: owner, Shared: true, Author: AuthorOwner}
	grant := mustGrant(t, ScopeSession, s1.SessionID, a.ID)
	for _, rule := range []Rule{FollowLevel, {kind: RuleAllAgents}, {kind: RuleMachine, machineID: s1.MachineID}, {kind: RuleOwnerOnly}} {
		for _, hidden := range []bool{false, true} {
			set := []Setting{{ArtifactID: a.ID, Rule: rule, Hidden: hidden}}
			for level := Level(LevelOwnWork); level <= LevelEverything; level++ {
				for _, gs := range [][]Grant{nil, {*grant}} {
					want := Ask
					if level == LevelEverything || len(gs) > 0 {
						want = Read
					}
					if hidden || rule.kind == RuleMachine || rule.kind == RuleOwnerOnly {
						want = Unseen
					}
					if got := pol(s1, level, set, gs).Decide(a); got != want {
						t.Errorf("level %d, %v, hidden %v, grants %d: %s, want %s", level, rule, hidden, len(gs), got, want)
					}
				}
			}
		}
	}
}
