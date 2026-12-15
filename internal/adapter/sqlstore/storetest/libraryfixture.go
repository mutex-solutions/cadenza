package storetest

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/mutex-solutions/cadenza/internal/access"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/library"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// refThread is what the library page tests expect of one artifact, worked
// out in Go independently of the SQL.
type refThread struct {
	id, title, blocks         string
	machineID, machine, agent string
	repo, status, sessionID   string
	updated                   time.Time
	open                      int
	starred                   bool
}

// libraryFixture is a small library with every case the filters tell apart:
// two machines paired in order, three sessions, statuses, open questions,
// stars, block names, ties in updated_at, and another owner's artifacts.
type libraryFixture struct {
	machines []string // in pairing order
	sessions []string
	threads  []refThread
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
		m := &access.Machine{ID: kernel.NewID("m"), Owner: owner, Name: name, KeyHash: kernel.NewID("k"),
			CreatedAt: t0.Add(time.Duration(i) * time.Hour), LastSeenAt: t0}
		must(t, s.Access().CreateMachine(ctx, m))
		ids[name] = m.ID
		f.machines = append(f.machines, m.ID)
	}
	var actors []library.Actor
	for _, se := range sessions {
		as := &access.AgentSession{ID: kernel.NewID("s"), Owner: owner, MachineID: ids[se.machine], Agent: se.agent,
			ExternalID: kernel.NewID("x"), Repo: se.repo, KeyHash: kernel.NewID("k"), CreatedAt: t0, LastUsedAt: t0}
		must(t, s.Access().CreateAgentSession(ctx, as))
		f.sessions = append(f.sessions, as.ID)
		actors = append(actors, library.Actor{Owner: owner, SessionID: as.ID, MachineID: as.MachineID, Agent: se.agent})
	}
	statuses := []string{spec.ThreadActive, spec.ThreadApproved, spec.ThreadReady, spec.ThreadArchived, spec.ThreadActive}
	for i := range 24 {
		se := sessions[i%len(sessions)]
		// Every fourth pair shares a millisecond, so pages break ties by id.
		at := t0.Add(time.Duration(i-i%4/2) * time.Minute)
		th := library.NewThread(actors[i%len(actors)], fmt.Sprintf("%s %d", fixtureTitles[i%len(fixtureTitles)], i), at)
		th.Status = statuses[i%len(statuses)]
		must(t, s.Library().CreateThread(ctx, th))
		ref := refThread{id: th.ID, title: th.Title, machineID: th.MachineID, machine: se.machine, agent: se.agent, repo: se.repo,
			status: th.Status, sessionID: th.SessionID, updated: at}
		ref.blocks = addFixturePosts(t, s, th, i)
		if i%3 == 0 {
			must(t, s.Library().CreateQuestion(ctx, &library.Question{ID: kernel.NewID("q"), Owner: owner, ThreadID: th.ID,
				SessionID: th.SessionID, Text: "which?", Status: spec.QuestionOpen, RetryID: kernel.NewID("r"), CreatedAt: at}))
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
	return f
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
		names = []string{"bug-fix root_cause fix"}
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
	m := &access.Machine{ID: kernel.NewID("m"), Owner: other, Name: "vm0", KeyHash: kernel.NewID("k"), CreatedAt: t0, LastSeenAt: t0}
	must(t, s.Access().CreateMachine(ctx, m))
	as := &access.AgentSession{ID: kernel.NewID("s"), Owner: other, MachineID: m.ID, Agent: "codex", ExternalID: kernel.NewID("x"),
		Repo: "acme/shop", KeyHash: kernel.NewID("k"), CreatedAt: t0, LastUsedAt: t0}
	must(t, s.Access().CreateAgentSession(ctx, as))
	th := library.NewThread(library.Actor{Owner: other, SessionID: as.ID, MachineID: m.ID}, "Fix checkout flow login", t0.Add(time.Hour))
	must(t, s.Library().CreateThread(ctx, th))
	_, err := s.Library().AddStar(ctx, other, th.ID, t0)
	must(t, err)
}

// expect is what a page walk and the counts should return for f.
func (fx *libraryFixture) expect(f library.Filter) (ids []string, counts spec.LibraryCounts) {
	var rows []library.CountRow
	var keep []refThread
	for _, r := range fx.threads {
		if !f.Archived && r.status == spec.ThreadArchived {
			continue
		}
		match := r.matches(f)
		rows = append(rows, library.CountRow{MachineID: r.machineID, MachineName: r.machine, PairedAt: fx.pairedAt(r.machineID),
			Author: spec.AuthorAgent, Total: 1, NeedsYou: b2i(r.open > 0), Starred: b2i(r.starred), Matching: b2i(match),
			MatchingNeedsYou: b2i(match && r.open > 0)})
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

// matches is the filter line and search as the plan describes them.
func (r refThread) matches(f library.Filter) bool {
	ok := (!f.NeedsYou || r.open > 0) && (!f.Starred || r.starred) &&
		(f.Who == "" || f.Who == spec.WhoAgents) &&
		(f.MachineID == "" || f.MachineID == r.machineID) && (f.SessionID == "" || f.SessionID == r.sessionID)
	for _, a := range f.Also {
		ok = ok && a == spec.AlsoApproved && r.status == spec.ThreadApproved
	}
	for _, w := range f.Words {
		ok = ok && r.matchesWord(w)
	}
	return ok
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
