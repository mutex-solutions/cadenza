package storetest

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// refThread is what the library page tests expect of one artifact, worked
// out in Go independently of the SQL.
type refThread struct {
	id, title, blocks         string
	machineID, machine, agent string
	repo, status, sessionID   string
	author                    string
	updated                   time.Time
	open                      int
	starred                   bool
	// request is when the thread's open access request runs out; zero
	// without one.
	request  time.Time
	readable bool // a grant or a rule that lets agents in
	public   bool // a public copy on a share host, not removed
	onlyYou  bool // nobody else can open it
	posts    int
}

// needsYou is the Needs you filter at now (unix milliseconds).
func (r refThread) needsYou(now int64) bool {
	return r.open > 0 || (!r.request.IsZero() && kernel.Millis(r.request) > now)
}

// libraryFixture is a small library with every case the filters tell apart:
// two machines paired in order, three sessions, statuses, open questions,
// stars, block names, ties in updated_at, and another owner's artifacts.
type libraryFixture struct {
	machines []string // in pairing order
	sessions []string
	threads  []refThread
	// now is a time some access requests have run out by and others not;
	// later is past them all.
	now, later int64
}

var fixtureTitles = []string{"Fix checkout flow", "Login page redesign", "Speed up search index", "Billing export",
	"Checkout copy rules", "Nightly report", "Dark mode", "Audit log cleanup"}

func buildLibraryFixture(t *testing.T, s Store) *libraryFixture {
	t.Helper()
	f := &libraryFixture{}
	type sess struct{ machine, agent, repo string }
	machines := []string{"vm0", "macbook"}
	sessions := []sess{{"vm0", "claude-code", "acme/shop"}, {"vm0", "codex", "acme/api"}, {"macbook", "hermes", "infra-tools"}}
	ids := map[string]string{}
	for i, name := range machines {
		m := &accessdomain.Machine{ID: kernel.NewID("m"), Owner: owner, Name: name, KeyHash: kernel.NewID("k"),
			CreatedAt: t0.Add(time.Duration(i) * time.Hour), LastSeenAt: t0}
		must(t, s.Access().CreateMachine(ctx, m))
		ids[name] = m.ID
		f.machines = append(f.machines, m.ID)
	}
	var actors []library.Actor
	for _, se := range sessions {
		as := &accessdomain.AgentSession{ID: kernel.NewID("s"), Owner: owner, MachineID: ids[se.machine], Agent: se.agent,
			ExternalID: kernel.NewID("x"), Repo: se.repo, KeyHash: kernel.NewID("k"), CreatedAt: t0, LastUsedAt: t0}
		must(t, s.Access().CreateAgentSession(ctx, as))
		f.sessions = append(f.sessions, as.ID)
		actors = append(actors, library.Actor{Owner: owner, SessionID: as.ID, MachineID: as.MachineID, Agent: se.agent})
	}
	statuses := []string{librarydomain.ThreadActive, librarydomain.ThreadApproved, librarydomain.ThreadReady, librarydomain.ThreadArchived, librarydomain.ThreadActive}
	for i := range 24 {
		se := sessions[i%len(sessions)]
		// Every fourth pair shares a millisecond, so pages break ties by id.
		at := t0.Add(time.Duration(i-i%4/2) * time.Minute)
		th := library.NewThread(actors[i%len(actors)], fmt.Sprintf("%s %d", fixtureTitles[i%len(fixtureTitles)], i), at)
		th.Status = statuses[i%len(statuses)]
		if i%6 == 5 {
			th.Author = permissiondomain.AuthorOwner
		}
		must(t, s.Library().CreateThread(ctx, th))
		ref := refThread{id: th.ID, title: th.Title, machineID: th.MachineID, machine: se.machine, agent: se.agent, repo: se.repo,
			status: th.Status, sessionID: th.SessionID, author: th.Author, updated: at}
		ref.request = addFixtureRequest(t, s, th, i)
		ref.readable = addFixtureAccess(t, s, th, i)
		ref.blocks = addFixturePosts(t, s, th, i)
		ref.public = addFixtureCopies(t, s, th, i)
		ref.onlyYou = slices.Contains([]int{4, 7}, i)
		if ref.blocks != "" {
			ref.posts = 2
		} else if th.Author == permissiondomain.AuthorOwner { // yours always has a version
			must(t, s.Library().CreatePost(ctx, &library.Post{ID: kernel.NewID("p"), Owner: owner, ThreadID: th.ID, Seq: 1, SessionID: th.SessionID,
				RetryID: kernel.NewID("r"), CreatedAt: at}))
			ref.posts = 1
		}
		if i%3 == 0 {
			must(t, s.Library().CreateQuestion(ctx, &library.Question{ID: kernel.NewID("q"), Owner: owner, ThreadID: th.ID,
				SessionID: th.SessionID, Text: "which?", Status: librarydomain.QuestionOpen, RetryID: kernel.NewID("r"), CreatedAt: at}))
			ref.open = 1
		}
		if i%4 == 1 {
			_, err := s.Library().AddStar(ctx, owner, th.ID, at)
			must(t, err)
			ref.starred = true
		}
		f.threads = append(f.threads, ref)
	}
	addOtherOwner(t, s)
	f.now, f.later = kernel.Millis(fixtureNow), kernel.Millis(fixtureNow.Add(48*time.Hour))
	return f
}

// addFixtureCopies sends copies of some threads: a public one, a public one
// removed since, one to a person, or one by link on a host. Only the first makes it public.
func addFixtureCopies(t *testing.T, s Store, th *library.Thread, i int) bool {
	t.Helper()
	send := func(audience string, removed bool) {
		sent := sharingdomain.NewSent(sharingdomain.Original{Owner: th.Owner, ArtifactID: th.ID, Title: th.Title, Version: 1}, audience, false, t0)
		if removed {
			sent.Remove(t0)
		}
		must(t, s.Sharing().CreateSent(ctx, sent))
	}
	if i%7 == 6 {
		sent := sharingdomain.NewSent(sharingdomain.Original{Owner: th.Owner, ArtifactID: th.ID, Title: th.Title, Version: 1}, sharingdomain.AudienceLink, false, t0)
		sent.HostID, sent.RemoteID = "sh_1", "c_there"
		must(t, s.Sharing().CreateSent(ctx, sent))
	}
	switch i % 7 {
	case 1:
		send(sharingdomain.AudiencePublic, false)
		return true
	case 3:
		send(sharingdomain.AudiencePublic, true)
	case 5:
		send(sharingdomain.AudiencePerson, false)
	}
	return false
}

// fixtureNow is between the fixture's access requests running out: the
// fixture's first open ones have, the later ones have not.
var fixtureNow = t0.Add(24*time.Hour + 10*time.Minute)

// addFixtureRequest gives some threads an agent's access request: open, open
// but run out by fixtureNow (requests expire lazily), or answered. It
// returns when the open one runs out, or zero.
func addFixtureRequest(t *testing.T, s Store, th *library.Thread, i int) time.Time {
	t.Helper()
	status := map[int]string{1: permissiondomain.RequestOpen, 3: permissiondomain.RequestOpen, 4: permissiondomain.RequestDenied}[i%5]
	if status == "" {
		return time.Time{}
	}
	made := th.UpdatedAt
	if i%5 == 3 {
		made = made.Add(-time.Hour) // runs out before fixtureNow
	}
	r := &permission.Request{ID: kernel.NewID("ar"), Owner: th.Owner, ArtifactID: th.ID, SessionID: kernel.NewID("s"),
		MachineID: th.MachineID, Status: status, CreatedAt: made, ExpiresAt: made.Add(permission.RequestTTL)}
	must(t, s.Permission().CreateRequest(ctx, r))
	if status != permissiondomain.RequestOpen {
		return time.Time{}
	}
	return r.ExpiresAt
}

// addFixtureAccess gives some threads the owner's explicit choices: a grant,
// a rule for all agents or one machine (readable beyond the level), or ones
// that are not (Only you, Hidden alone). It returns whether agents can read
// the thread beyond the level.
func addFixtureAccess(t *testing.T, s Store, th *library.Thread, i int) bool {
	t.Helper()
	switch i % 8 {
	case 2:
		must(t, s.Permission().CreateGrant(ctx, &permissiondomain.Grant{ID: kernel.NewID("g"), Owner: th.Owner, ArtifactID: th.ID,
			Scope: permissiondomain.ScopeSession, SubjectID: th.SessionID, Origin: permissiondomain.OriginDirect, CreatedAt: th.UpdatedAt}))
		return true
	case 5, 6, 7:
		rule := map[int]string{5: permissiondomain.RuleAllAgents, 6: permissiondomain.RuleMachine, 7: permissiondomain.RuleOwnerOnly}[i%8]
		r, err := permissiondomain.NewRule(rule, th.MachineID)
		must(t, err)
		must(t, s.Permission().SaveArtifactSetting(ctx, th.Owner, permissiondomain.Setting{ArtifactID: th.ID, Rule: r, UpdatedAt: th.UpdatedAt}))
		return rule != permissiondomain.RuleOwnerOnly
	case 4:
		must(t, s.Permission().SaveArtifactSetting(ctx, th.Owner, permissiondomain.Setting{ArtifactID: th.ID, Hidden: true, UpdatedAt: th.UpdatedAt}))
	}
	return false
}

// addFixturePosts gives some threads posts whose blocks have names to find:
// a template with its slot names, and a file.
func addFixturePosts(t *testing.T, s Store, th *library.Thread, i int) string {
	t.Helper()
	var atts []library.Attachment
	var names []string
	switch i % 4 {
	case 0:
		atts = []library.Attachment{{Index: 0, Template: "bug-fix", Version: 1, Data: json.RawMessage(`{"root_cause":"x","fix":"y"}`),
			View: json.RawMessage(`{}`)}}
		// Its slot names, and the text in them, which search reads too.
		names = []string{"bug-fix root_cause fix", "x y"}
	case 2:
		atts = []library.Attachment{{Index: 0, File: &media.FileRef{SHA256: strings.Repeat("a", 64), Size: 1, Type: media.TypePNG,
			Name: "screenshot-login.png"}}}
		names = []string{"screenshot-login.png"}
	default:
		return ""
	}
	// Two posts with the same blocks: the names are kept once.
	for seq := 1; seq <= 2; seq++ {
		p := &library.Post{ID: kernel.NewID("p"), Owner: owner, ThreadID: th.ID, Seq: seq, SessionID: th.SessionID,
			RetryID: kernel.NewID("r"), CreatedAt: th.UpdatedAt, Attachments: atts}
		must(t, s.Library().CreatePost(ctx, p))
	}
	return strings.Join(names, " ")
}

// addOtherOwner adds another owner's machine and artifact, which match
// everything the tests search for and must never show.
func addOtherOwner(t *testing.T, s Store) {
	t.Helper()
	const other = kernel.OwnerID("o_2")
	m := &accessdomain.Machine{ID: kernel.NewID("m"), Owner: other, Name: "vm0", KeyHash: kernel.NewID("k"), CreatedAt: t0, LastSeenAt: t0}
	must(t, s.Access().CreateMachine(ctx, m))
	as := &accessdomain.AgentSession{ID: kernel.NewID("s"), Owner: other, MachineID: m.ID, Agent: "codex", ExternalID: kernel.NewID("x"),
		Repo: "acme/shop", KeyHash: kernel.NewID("k"), CreatedAt: t0, LastUsedAt: t0}
	must(t, s.Access().CreateAgentSession(ctx, as))
	th := library.NewThread(library.Actor{Owner: other, SessionID: as.ID, MachineID: m.ID}, "Fix checkout flow login", t0.Add(time.Hour))
	must(t, s.Library().CreateThread(ctx, th))
	_, err := s.Library().AddStar(ctx, other, th.ID, t0)
	must(t, err)
	must(t, s.Permission().CreateRequest(ctx, &permission.Request{ID: kernel.NewID("ar"), Owner: other, ArtifactID: th.ID,
		SessionID: as.ID, MachineID: m.ID, Status: permissiondomain.RequestOpen, CreatedAt: fixtureNow, ExpiresAt: fixtureNow.Add(permission.RequestTTL)}))
	must(t, s.Permission().CreateGrant(ctx, &permissiondomain.Grant{ID: kernel.NewID("g"), Owner: other, ArtifactID: th.ID,
		Scope: permissiondomain.ScopeSession, SubjectID: as.ID, Origin: permissiondomain.OriginDirect, CreatedAt: t0}))
}

// expect is what a page walk and the counts should return for f.
func (fx *libraryFixture) expect(f library.Filter) (ids []string, counts library.Counts) {
	var rows []library.CountRow
	var keep []refThread
	for _, r := range fx.threads {
		if !f.Archived && r.status == librarydomain.ThreadArchived {
			continue
		}
		match := r.matches(f)
		rows = append(rows, library.CountRow{MachineID: r.machineID, MachineName: r.machine, PairedAt: fx.pairedAt(r.machineID),
			Author: r.author, Total: 1, NeedsYou: b2i(r.needsYou(f.Now)), Starred: b2i(r.starred), Matching: b2i(match),
			MatchingNeedsYou: b2i(match && r.needsYou(f.Now))})
		if match {
			keep = append(keep, r)
		}
	}
	sort.Slice(keep, func(i, j int) bool {
		if !keep[i].updated.Equal(keep[j].updated) {
			return keep[i].updated.After(keep[j].updated)
		}
		return keep[i].id > keep[j].id
	})
	for _, r := range keep {
		ids = append(ids, r.id)
	}
	return ids, library.FoldCounts(rows)
}

func (fx *libraryFixture) pairedAt(machineID string) int64 {
	for i, m := range fx.machines {
		if m == machineID {
			return kernel.Millis(t0.Add(time.Duration(i) * time.Hour))
		}
	}
	return 0
}

// matches is the filter line and search, modelled in Go.
func (r refThread) matches(f library.Filter) bool {
	ok := (!f.NeedsYou || r.needsYou(f.Now)) && (!f.Starred || r.starred) && r.madeBy(f.Who, f.Agent) &&
		(f.MachineID == "" || f.MachineID == r.machineID) && (f.SessionID == "" || f.SessionID == r.sessionID)
	for _, a := range f.Also {
		ok = ok && r.also(a)
	}
	for _, w := range f.Words {
		ok = ok && r.matchesWord(w)
	}
	return ok
}

// madeBy is the Who filter and its one agent: nothing is shared with you yet.
func (r refThread) madeBy(who, agent string) bool {
	if agent != "" && (r.author != permissiondomain.AuthorAgent || r.agent != agent) {
		return false
	}
	switch who {
	case "":
		return true
	case librarydomain.WhoAgents:
		return r.author == permissiondomain.AuthorAgent
	case librarydomain.WhoYours:
		return r.author == permissiondomain.AuthorOwner
	}
	return false
}

// also is one Also choice.
func (r refThread) also(a string) bool {
	switch a {
	case librarydomain.AlsoOnlyYou:
		return r.onlyYou
	case librarydomain.AlsoPublic:
		return r.public
	case librarydomain.AlsoApproved:
		return r.status == librarydomain.ThreadApproved
	case librarydomain.AlsoReadable:
		return r.readable
	case librarydomain.AlsoArchived:
		return r.status == librarydomain.ThreadArchived
	}
	return false
}

func (r refThread) matchesWord(w string) bool {
	for _, tok := range strings.FieldsFunc(strings.ToLower(r.title+" "+r.blocks), func(c rune) bool {
		return !unicode.IsLetter(c) && !unicode.IsDigit(c)
	}) {
		if strings.HasPrefix(tok, w) {
			return true
		}
	}
	return containsFold(r.machine, w) || containsFold(r.agent, w) || containsFold(r.repo, w)
}

// containsFold is whether name holds w (lowercase) in any case.
func containsFold(name, w string) bool { return strings.Contains(strings.ToLower(name), w) }

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}
