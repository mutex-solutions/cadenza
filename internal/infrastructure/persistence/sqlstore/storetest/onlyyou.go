package storetest

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// signedOnlyYou is whether a row's sign is one person, as the apps draw it from
// what the server says of the row (seeOf in client/packages/app-state).
func signedOnlyYou(it library.Item) bool {
	if it.Author == permissiondomain.AuthorShared || it.Public || it.SharedWith > 0 || it.Sent > 0 {
		return false
	}
	return it.Unpublished || it.Access.Mode == library.AccessOnlyYou && it.Access.Grants == 0 &&
		(it.Access.TitleOnly == nil || !*it.Access.TitleOnly)
}

// circles are the people and pages an artifact may be open to. Those that no
// longer are, or not yet, leave it as it was.
func circles(t *testing.T, s Store) map[string]func(id string) {
	person := func(who kernel.OwnerID, state string) func(string) {
		return func(id string) {
			p := opened(owner, id, who)
			p.State = state
			must(t, s.Sharing().PutSharePerson(ctx, p))
		}
	}
	sent := func(audience string, change func(*sharingdomain.Sent)) func(string) {
		return func(id string) {
			c := sharingdomain.NewSent(sharingdomain.Original{Owner: owner, ArtifactID: id, Title: "x", Version: 1}, audience, false, t0)
			c.HostID, c.RemoteID = "h_1", kernel.NewID("c")
			change(c)
			must(t, s.Sharing().CreateSent(ctx, c))
			if c.Page != (sharingdomain.Page{}) {
				must(t, s.Sharing().SetSentPage(ctx, c))
			}
			if c.TakenDown {
				must(t, s.Sharing().SetSentTakenDown(ctx, owner, c.ID, true))
			}
		}
	}
	as := func(*sharingdomain.Sent) {}
	removed := func(c *sharingdomain.Sent) { c.Remove(t0) }
	down := func(c *sharingdomain.Sent) { c.TakenDown = true }
	return map[string]func(string){
		"nobody":               func(string) {},
		"a person":             person(guest, librarydomain.ShareIn),
		"somebody suspended":   person("o_out", librarydomain.ShareIn),
		"somebody blocked":     person("o_blocked", librarydomain.ShareIn),
		"somebody who blocked": person("o_blocks", librarydomain.ShareIn),
		"an invitation":        person(guest, librarydomain.ShareInvited),
		"somebody removed":     person(guest, librarydomain.ShareRemoved),
		"a copy":               sent(sharingdomain.AudiencePerson, as),
		"a copy by link":       sent(sharingdomain.AudienceLink, as),
		"a copy removed":       sent(sharingdomain.AudiencePerson, removed),
		"a copy taken down":    sent(sharingdomain.AudiencePerson, down),
		"a public page":        sent(sharingdomain.AudiencePublic, as),
		"a page removed":       sent(sharingdomain.AudiencePublic, removed),
		"a page taken down":    sent(sharingdomain.AudiencePublic, down),
		"a page that ended":    sent(sharingdomain.AudiencePublic, func(c *sharingdomain.Sent) { c.Page.EndsAt = t0 }),
		"a page switched off":  sent(sharingdomain.AudiencePublic, func(c *sharingdomain.Sent) { c.Page.OffAt = t0 }),
	}
}

// addAccessMatrix adds an artifact for every way it can be kept or opened, and
// a copy and an original of somebody else's.
func addAccessMatrix(t *testing.T, s Store) {
	t.Helper()
	withAccounts(t, s)
	for _, id := range []kernel.OwnerID{"o_out", "o_blocked", "o_blocks"} {
		must(t, s.Account().CreateAccount(ctx, &account.Account{ID: id, Email: string(id) + "@example.com", Role: account.RoleMember, CreatedAt: t0}))
	}
	at := t0
	_, err := s.Account().SetSuspended(ctx, "o_out", &at)
	must(t, err)
	must(t, s.Sharing().AddBlock(ctx, owner, "o_blocked", t0))
	must(t, s.Sharing().AddBlock(ctx, "o_blocks", owner, t0))
	machine, session := seed(t, s)
	agent := library.Actor{Owner: owner, SessionID: session, MachineID: machine}
	rules := []string{permissiondomain.RuleFollow, permissiondomain.RuleOwnerOnly, permissiondomain.RuleMachine, permissiondomain.RuleAllAgents}
	add := func(open func(string), author, rule string, hidden, granted, unpublished bool) {
		th := library.NewThread(agent, "x", t0)
		if author == permissiondomain.AuthorOwner {
			th = library.NewThread(library.Actor{Owner: owner}, "x", t0)
			th.Author, th.Kind = author, librarydomain.KindCanvas
		}
		th.NextSeq, th.Unpublished = 2, unpublished
		must(t, s.Library().CreateThread(ctx, th))
		must(t, s.Library().CreatePost(ctx, &library.Post{ID: kernel.NewID("p"), Owner: owner, ThreadID: th.ID, Seq: 1, SessionID: th.SessionID,
			RetryID: kernel.NewID("r"), CreatedAt: t0}))
		if rule != permissiondomain.RuleFollow || hidden {
			r, err := permissiondomain.NewRule(rule, machine)
			must(t, err)
			must(t, s.Permission().SaveArtifactSetting(ctx, owner, permissiondomain.Setting{ArtifactID: th.ID, Rule: r, Hidden: hidden, UpdatedAt: t0}))
		}
		if granted {
			must(t, s.Permission().CreateGrant(ctx, &permissiondomain.Grant{ID: kernel.NewID("g"), Owner: owner, ArtifactID: th.ID,
				Scope: permissiondomain.ScopeSession, SubjectID: session, Origin: permissiondomain.OriginDirect, CreatedAt: t0}))
		}
		open(th.ID)
	}
	no := []bool{false, true}
	for _, open := range circles(t, s) {
		add(open, permissiondomain.AuthorAgent, permissiondomain.RuleOwnerOnly, false, false, false)
		add(open, permissiondomain.AuthorOwner, permissiondomain.RuleFollow, true, false, false)
		add(open, permissiondomain.AuthorOwner, permissiondomain.RuleFollow, false, false, true)
	}
	for _, author := range []string{permissiondomain.AuthorAgent, permissiondomain.AuthorOwner} {
		for _, rule := range rules {
			for _, hidden := range no {
				for _, granted := range no {
					add(func(string) {}, author, rule, hidden, granted, false)
					add(func(string) {}, author, rule, hidden, granted, author == permissiondomain.AuthorOwner)
				}
			}
		}
	}
	addSharedCopy(t, s, sharedCopySpec{id: "c_x", title: "Copy", delivery: sharingdomain.Accept, at: t0})
	openedTo(t, s, original{guest, "t_theirs", "Opened", "text", librarydomain.RoleView, t0})
}

// The filter Only you keeps exactly the rows whose sign is one person, at
// every access level.
func testOnlyYouIsTheSign(t *testing.T, s Store) {
	buildLibraryFixture(t, s)
	addAccessMatrix(t, s)
	lib := libraryAt(s.Library(), kernel.NewFakeClock(t0.Add(time.Hour)))
	read := func(q library.Query) (items []library.Item, matching int) {
		t.Helper()
		q.Archived, q.Originals, q.Limit = true, true, 40
		for {
			page, err := lib.Library(ctx, owner, q)
			must(t, err)
			if page.Counts != nil {
				matching = page.Counts.Matching
			}
			items = append(items, page.Items...)
			if q.Cursor = page.Next; q.Cursor == "" {
				return items, matching
			}
		}
	}
	for _, level := range []permissiondomain.Level{permissiondomain.LevelOwnWork, permissiondomain.LevelSameMachine, permissiondomain.LevelAllAgents, permissiondomain.LevelEverything} {
		must(t, s.Permission().SetLevel(ctx, owner, level, t0))
		all, _ := read(library.Query{})
		for _, agent := range []string{"", "claude-code"} {
			kept, matching := read(library.Query{Also: librarydomain.AlsoOnlyYou, Agent: agent})
			signed := 0
			for _, it := range all {
				of := agent == "" || it.Author == permissiondomain.AuthorAgent && it.Agent == agent
				sign := of && signedOnlyYou(it)
				signed += b2i(sign)
				if in := slices.ContainsFunc(kept, func(x library.Item) bool { return x.ID == it.ID }); in != sign {
					t.Errorf("level %d, agent %q: the sign says only you %v, the filter %v: %s", level, agent, sign, in, said(it))
				}
			}
			if signed == 0 || signed == len(all) || len(kept) != signed || matching != signed {
				t.Errorf("level %d, agent %q: %d of %d rows have the sign, %d kept, %d counted", level, agent, signed, len(all), len(kept), matching)
			}
		}
	}
}

func said(it library.Item) string {
	return fmt.Sprintf("%s by %s, unpublished %v, access %+v, public %v, with %d, sent %d", it.ID, it.Author, it.Unpublished, it.Access, it.Public, it.SharedWith, it.Sent)
}

// The names under From agents: each agent once, only with work of its own that
// isn't archived, and never somebody else's.
func testLibraryAgents(t *testing.T, s Store) {
	want := func(why string, names ...string) {
		t.Helper()
		got, err := s.Library().LibraryAgents(ctx, owner)
		must(t, err)
		if got == nil || !slices.Equal(got, names) {
			t.Errorf("%s: %#v, want %q", why, got, names)
		}
	}
	want("nothing yet")
	machine, session := seed(t, s)
	want("a session without work")
	yours := library.NewThread(library.Actor{Owner: owner, SessionID: session, MachineID: machine}, "x", t0)
	yours.Author = permissiondomain.AuthorOwner
	must(t, s.Library().CreateThread(ctx, yours))
	want("only your own work")
	fx := buildLibraryFixture(t, s)
	want("three agents", "claude-code", "codex", "hermes")
	for _, r := range fx.threads {
		if r.agent == "codex" {
			th, err := s.Library().GetThread(ctx, owner, r.id)
			must(t, err)
			th.Status = librarydomain.ThreadArchived
			must(t, s.Library().UpdateThread(ctx, th))
		}
	}
	want("all of one archived", "claude-code", "hermes")
}
