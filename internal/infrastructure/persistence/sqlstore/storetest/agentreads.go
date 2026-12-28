package storetest

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func threadIDs(rows []library.ThreadRow) []string {
	ids := make([]string, len(rows))
	for i := range rows {
		ids[i] = rows[i].ID
	}
	return ids
}

// agentWorld are artifacts with every mix of what decides an agent's reads.
type agentWorld struct {
	t       *testing.T
	s       Store
	rnd     *rand.Rand
	threads []library.Thread // newest change first
	set     map[string]permissiondomain.Setting
	grants  []permissiondomain.Grant
	file    string
	behind  map[string]bool // by session and artifact: it knows version 1 of 2
}

func pick[T any](w *agentWorld, from ...T) T { return from[w.rnd.IntN(len(from))] }

func (w *agentWorld) add(i int) {
	w.t.Helper()
	at := t0.Add(time.Duration(i) * time.Minute)
	th := library.Thread{ID: fmt.Sprintf("t_%03d", w.rnd.IntN(1000)*1000+i), Owner: owner, Title: "x", NextSeq: 3, CreatedAt: at, UpdatedAt: at,
		Status: pick(w, librarydomain.ThreadActive, librarydomain.ThreadActive, librarydomain.ThreadArchived), Author: permissiondomain.AuthorOwner,
		Kind: librarydomain.KindCanvas, Unpublished: w.rnd.IntN(8) == 0}
	if w.rnd.IntN(3) > 0 {
		th.Author, th.Kind = permissiondomain.AuthorAgent, ""
		th.MachineID, th.SessionID = pick(w, pv1.MachineID, "m_far"), pick(w, pv1.SessionID, pv2.SessionID, "s_far")
	}
	must(w.t, w.s.Library().CreateThread(ctx, &th))
	must(w.t, w.s.Library().CreatePost(ctx, &library.Post{ID: "p_" + th.ID, Owner: owner, ThreadID: th.ID, Seq: 2, Title: "x", RetryID: th.ID,
		SessionID: th.SessionID, CreatedAt: at, Files: []string{w.file}}))
	for _, v := range []permissiondomain.Viewer{pv1, pv2} {
		version := 1 + w.rnd.IntN(2)
		w.behind[v.SessionID+th.ID] = version == 1
		must(w.t, w.s.Library().RecordRead(ctx, owner, v.SessionID, library.ReadVersion{ArtifactID: th.ID, Version: version}, at))
	}
	for range w.rnd.IntN(3) { // changed more than once
		w.setting(th.ID, at)
	}
	if w.rnd.IntN(4) == 0 {
		g := newGrant(w.t, th.ID, permissiondomain.ScopeSession, pick(w, pv1.SessionID, "s_far"))
		if w.rnd.IntN(2) == 0 {
			g.Scope, g.SubjectID = permissiondomain.ScopeMachine, pick(w, pv1.MachineID, "m_far")
		}
		g.CanEdit = g.Scope == permissiondomain.ScopeSession && w.rnd.IntN(2) == 0
		must(w.t, w.s.Permission().CreateGrant(ctx, g))
		w.grants = append(w.grants, *g)
	}
	w.threads = append([]library.Thread{th}, w.threads...)
}

func (w *agentWorld) setting(id string, at time.Time) {
	w.t.Helper()
	kind := pick(w, permissiondomain.RuleFollow, permissiondomain.RuleOwnerOnly, permissiondomain.RuleMachine, permissiondomain.RuleAllAgents)
	machine := ""
	if kind == permissiondomain.RuleMachine {
		machine = pick(w, pv1.MachineID, "m_far")
	}
	rule, err := permissiondomain.NewRule(kind, machine)
	must(w.t, err)
	set := permissiondomain.Setting{ArtifactID: id, Rule: rule, Hidden: w.rnd.IntN(3) > 0, UpdatedAt: at}
	must(w.t, w.s.Permission().SaveArtifactSetting(ctx, owner, set))
	w.set[id] = set
}

// want are the ids, in order, of the artifacts keep says yes to.
func (w *agentWorld) want(v permissiondomain.Viewer, level permissiondomain.Level, keep func(*permissiondomain.Policy, *library.Thread) bool) []string {
	d := permissiondomain.PolicyData{Level: level, Grants: w.grants}
	for _, set := range w.set {
		d.Settings = append(d.Settings, set)
	}
	p := permissiondomain.NewPolicy(v, d)
	ids := []string{}
	for i := range w.threads {
		if keep(p, &w.threads[i]) {
			ids = append(ids, w.threads[i].ID)
		}
	}
	return ids
}

func (w *agentWorld) same(what string, got, want []string) {
	w.t.Helper()
	if !slices.Equal(got, want) {
		w.t.Fatalf("%s:\n got %s\nwant %s", what, strings.Join(got, " "), strings.Join(want, " "))
	}
}

// What storage finds for an agent is exactly what the policy would let it
// see, read, continue or hear of, whatever the owner chose, at every level.
func testAgentReadsFollowThePolicy(t *testing.T, s Store) {
	w := &agentWorld{t: t, s: s, rnd: rand.New(rand.NewPCG(1, 2)), set: map[string]permissiondomain.Setting{}, behind: map[string]bool{}, file: sha('e')} //nolint:gosec // a fixed mix
	for i := range 300 {
		w.add(i)
	}
	r := s.Library()
	for level := permissiondomain.Level(permissiondomain.LevelOwnWork); level <= permissiondomain.LevelEverything; level++ {
		must(t, s.Permission().SetLevel(ctx, owner, level, t0))
		for _, v := range []permissiondomain.Viewer{pv1, pv2, {Owner: owner, MachineID: "m_new", SessionID: "s_new"}, {Owner: "o_2", MachineID: pv1.MachineID, SessionID: pv1.SessionID}} {
			w.checkAgentReads(r, v, level)
		}
	}
}

func (w *agentWorld) checkAgentReads(r library.Store, v permissiondomain.Viewer, level permissiondomain.Level) {
	w.t.Helper()
	who := fmt.Sprintf("%s of %s at level %d", v.SessionID, v.Owner, level)
	own := func(th *library.Thread) bool {
		return v.Owner == owner && th.Author == permissiondomain.AuthorAgent && th.SessionID == v.SessionID
	}
	seen := w.want(v, level, func(p *permissiondomain.Policy, th *library.Thread) bool {
		return p.Decide(th.Artifact()) != permissiondomain.Unseen
	})
	list, err := r.AgentList(ctx, v, 1000)
	must(w.t, err)
	w.same("listed for "+who, threadIDs(list), seen)
	list, err = r.AgentList(ctx, v, 7)
	must(w.t, err)
	w.same("the latest seven for "+who, threadIDs(list), seen[:min(7, len(seen))])

	can, err := r.Continuable(ctx, v, 1000)
	must(w.t, err)
	w.same("continuable by "+who, threadIDs(can), w.want(v, level, func(p *permissiondomain.Policy, th *library.Thread) bool {
		granted := slices.ContainsFunc(w.grants, func(g permissiondomain.Grant) bool { return g.CanEdit && g.Covers(v, th.ID) })
		return th.Status != librarydomain.ThreadArchived && (own(th) || granted)
	}))

	files, err := r.FileThreads(ctx, v, w.file, "", 1000)
	must(w.t, err)
	var holding []string
	for _, th := range files {
		holding = append(holding, th.ID)
	}
	slices.Sort(seen)
	if len(seen) > 0 || len(holding) > 0 {
		w.same("the file's artifacts for "+who, holding, seen)
	}
	w.checkNews(r, v, w.want(v, level, func(p *permissiondomain.Policy, th *library.Thread) bool {
		return !own(th) && p.Decide(th.Artifact()) == permissiondomain.Read
	}), who)
}

// checkNews: of what the session may read, those it knows an older version of.
func (w *agentWorld) checkNews(r library.Store, v permissiondomain.Viewer, readable []string, who string) {
	w.t.Helper()
	ups, err := r.ArtifactUpdates(ctx, v, 1000)
	must(w.t, err)
	var got []string
	for _, u := range ups {
		if u.Known != 1 || u.LatestVersion != 2 {
			w.t.Fatalf("%s hears of %+v", who, u)
		}
		got = append(got, u.ID)
	}
	var want []string
	for _, id := range readable {
		if w.behind[v.SessionID+id] {
			want = append(want, id)
		}
	}
	w.same("news for "+who, got, want)
	if _, news, err := r.InboxState(ctx, v); err != nil || news != (len(got) > 0) {
		w.t.Fatalf("%s: something new %v %v, but %d updates", who, news, err, len(got))
	}
}

// Whatever changes the setting, the artifact's own mark follows it, also when
// the artifact is deleted and brought back.
func testHiddenMarkFollowsTheSetting(t *testing.T, s Store) {
	r := s.Library()
	c := ownerCanvas(t, s, "Copy rules")
	must(t, s.Permission().SetLevel(ctx, owner, permissiondomain.LevelEverything, t0))
	owns, err := permissiondomain.NewRule(permissiondomain.RuleOwnerOnly, "")
	must(t, err)
	all, err := permissiondomain.NewRule(permissiondomain.RuleAllAgents, "")
	must(t, err)
	lists := func(when string, want bool) {
		t.Helper()
		rows, err := r.AgentList(ctx, pv1, 10)
		must(t, err)
		if (len(rows) == 1) != want {
			t.Fatalf("%s: listed %v, want %v", when, len(rows) == 1, want)
		}
	}
	save := func(set permissiondomain.Setting) {
		t.Helper()
		set.ArtifactID, set.UpdatedAt = c.ID, t0
		must(t, s.Permission().SaveArtifactSetting(ctx, owner, set))
	}
	lists("new", true)
	save(permissiondomain.Setting{Rule: owns, Hidden: true})
	lists("only you", false)
	save(permissiondomain.Setting{Rule: all, Hidden: true})
	lists("a rule for all agents opens it", true)
	save(permissiondomain.Setting{Hidden: true})
	lists("hidden, by the level", false)
	save(permissiondomain.Setting{})
	lists("the setting is gone", true)
	save(permissiondomain.Setting{Rule: owns, Hidden: true})
	must(t, r.SaveArtifactSetting(ctx, "o_2", permissiondomain.Setting{ArtifactID: c.ID, UpdatedAt: t0}))
	lists("somebody else's setting", false)
	svc := library.NewService(library.Deps{Store: r, Publisher: eventlog.NewBus(0), Clock: kernel.NewFakeClock(t0)})
	must(t, svc.Delete(ctx, owner, c.ID))
	must(t, svc.Restore(ctx, owner, c.ID))
	lists("deleted and brought back", false)
}

// An agent's list has archived work too, newest first and never more than
// asked for; what it can continue is open and names its agent.
func testThreadPages(t *testing.T, s Store) {
	r := s.Library()
	mID, sID := seed(t, s)
	a := library.Actor{Owner: owner, SessionID: sID, MachineID: mID}
	var ids []string
	for i := range 3 {
		th := library.NewThread(a, "x", t0.Add(time.Duration(i)*time.Minute))
		if i == 0 {
			must(t, th.SetStatus(librarydomain.ThreadArchived, th.UpdatedAt))
		}
		must(t, r.CreateThread(ctx, th))
		ids = append([]string{th.ID}, ids...)
	}
	for limit := 1; limit <= 4; limit++ {
		rows, err := r.AgentList(ctx, pv1, limit)
		must(t, err)
		if want := ids[:min(limit, len(ids))]; !slices.Equal(threadIDs(rows), want) {
			t.Fatalf("the latest %d: %v, want %v", limit, threadIDs(rows), want)
		}
	}
	own, err := r.Continuable(ctx, permissiondomain.Viewer{Owner: owner, MachineID: mID, SessionID: sID}, 10)
	must(t, err)
	if !slices.Equal(threadIDs(own), ids[:2]) || own[0].Agent != "claude-code" {
		t.Fatalf("what the session can continue: %+v", own)
	}
}
