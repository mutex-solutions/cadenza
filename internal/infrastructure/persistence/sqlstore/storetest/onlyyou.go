package storetest

import (
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// signedOnlyYou is whether a row's sign is one person, as the apps draw it from
// what the server says of the row (seeOf in client/packages/app-state).
func signedOnlyYou(it library.Item) bool {
	if it.Author == permissiondomain.AuthorShared || it.Public || it.SharedWith > 0 || it.Invited > 0 || it.Links > 0 || it.Sent > 0 {
		return false
	}
	return it.Unpublished || it.Access.Mode == library.AccessOnlyYou && it.Access.Grants == 0 &&
		(it.Access.TitleOnly == nil || !*it.Access.TitleOnly)
}

// circles are the people and pages an artifact may be open to, and the
// invitations and links that let somebody in. Those that no longer do leave it
// as it was.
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
	asked := func(state string, ends time.Duration) func(string) {
		return func(id string) {
			p := opened(owner, id, guest)
			p.State, p.EndsAt = state, t0.Add(ends)
			must(t, s.Sharing().PutSharePerson(ctx, p))
		}
	}
	as := func(*sharingdomain.Sent) {}
	removed := func(c *sharingdomain.Sent) { c.Remove(t0) }
	down := func(c *sharingdomain.Sent) { c.TakenDown = true }
	all := map[string]func(string){
		"nobody":               func(string) {},
		"a person":             person(guest, librarydomain.ShareIn),
		"somebody suspended":   person("o_out", librarydomain.ShareIn),
		"somebody blocked":     person("o_blocked", librarydomain.ShareIn),
		"somebody who blocked": person("o_blocks", librarydomain.ShareIn),
		"an invitation":        person(guest, librarydomain.ShareInvited),
		"an invitation's last": asked(librarydomain.ShareInvited, readAfter+time.Minute),
		"an invitation ended":  asked(librarydomain.ShareInvited, readAfter),
		"a decline":            asked(librarydomain.ShareDeclined, readAfter+time.Minute),
		"a decline that ended": asked(librarydomain.ShareDeclined, readAfter),
		"somebody who left":    person(guest, librarydomain.ShareLeft),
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
	maps.Copy(all, doors(t, s))
	return all
}

// readAfter is how long after t0 the library is read.
const readAfter = time.Hour

// doors are the share links of an artifact, and those in emailed invitations,
// as they are at readAfter.
func doors(t *testing.T, s Store) map[string]func(id string) {
	st := s.Sharing()
	link := func(change func(*sharingdomain.ShareLink)) func(string) {
		return func(id string) {
			l := &sharingdomain.ShareLink{ID: kernel.NewID("sl"), Owner: owner, ArtifactID: id, Role: librarydomain.RoleView, CreatedAt: t0}
			l.TokenHash = "hash-" + l.ID
			must(t, st.CreateShareLink(ctx, l))
			change(l)
			must(t, st.UpdateShareLink(ctx, l))
		}
	}
	reported := func(status string) func(string) {
		return link(func(l *sharingdomain.ShareLink) {
			r := &legal.Report{ID: kernel.NewID("rp"), Reason: legal.ReasonOther, Path: "/l/" + l.ID, Status: status, CreatedAt: t0}
			must(t, s.Legal().CreateReport(ctx, r))
		})
	}
	onePerson := func(used bool) func(string) {
		return func(id string) {
			l := &sharingdomain.ShareLink{ID: kernel.NewID("sl"), Owner: owner, ArtifactID: id, Role: librarydomain.RoleView, OnePerson: true, CreatedAt: t0}
			l.TokenHash = "hash-" + l.ID
			must(t, st.CreateShareLink(ctx, l))
			if used {
				l.UsedBy, l.UsedAt = guest, t0
				must(t, st.UpdateShareLink(ctx, l))
			}
		}
	}
	mail := func(ends time.Duration, then func(linkID string)) func(string) {
		return func(id string) {
			l := mailed(kernel.NewID("sl"), id, librarydomain.RoleView)
			l.EndsAt = t0.Add(ends)
			must(t, st.CreateMailedLink(ctx, l))
			then(l.ID)
		}
	}
	mailReported := func(status string) func(string) {
		return mail(readAfter+time.Minute, func(id string) {
			r := &legal.Report{ID: kernel.NewID("rp"), Reason: legal.ReasonOther, Path: "/l/" + id, Status: status, CreatedAt: t0}
			must(t, s.Legal().CreateReport(ctx, r))
		})
	}
	return map[string]func(string){
		"an address, taken down": mailReported(legal.ReportDisabled),
		"an address, restored":   mailReported(legal.ReportRestored),
		"an address, switched off": mail(readAfter+time.Minute, func(id string) {
			l, err := st.GetShareLink(ctx, id)
			must(t, err)
			l.Page.OffAt = t0
			must(t, st.UpdateShareLink(ctx, l))
		}),
		"a link":                 link(func(*sharingdomain.ShareLink) {}),
		"a link's last":          link(func(l *sharingdomain.ShareLink) { l.Page.EndsAt = t0.Add(readAfter + time.Minute) }),
		"a link that ended":      link(func(l *sharingdomain.ShareLink) { l.Page.EndsAt = t0.Add(readAfter) }),
		"a link switched off":    link(func(l *sharingdomain.ShareLink) { l.Page.OffAt = t0 }),
		"a link deleted":         link(func(l *sharingdomain.ShareLink) { l.DeletedAt = t0 }),
		"a link taken down":      reported(legal.ReportDisabled),
		"a link restored":        reported(legal.ReportRestored),
		"a link for one":         onePerson(false),
		"a link for one, used":   onePerson(true),
		"an address":             mail(readAfter+time.Minute, func(string) {}),
		"an address, ended":      mail(readAfter, func(string) {}),
		"an address, used":       mail(readAfter+time.Minute, func(id string) { must(t, st.UseMailedLink(ctx, id, guest, t0)) }),
		"an address, taken back": mail(readAfter+time.Minute, func(id string) { must(t, st.CloseMailedLink(ctx, id, t0)) }),
	}
}

// openCircles are those of circles that let somebody in, or did not yet.
var openCircles = []string{"a person", "an invitation", "an invitation's last", "a decline", "a copy", "a copy by link", "a public page",
	"a link", "a link's last", "a link restored", "a link for one", "an address", "an address, restored"}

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
	title := "x"
	add := func(open func(string), author, rule string, hidden, granted, unpublished bool) {
		th := library.NewThread(agent, title, t0)
		if author == permissiondomain.AuthorOwner {
			th = library.NewThread(library.Actor{Owner: owner}, title, t0)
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
	for name, open := range circles(t, s) {
		title = name
		add(open, permissiondomain.AuthorAgent, permissiondomain.RuleOwnerOnly, false, false, false)
		add(open, permissiondomain.AuthorOwner, permissiondomain.RuleFollow, true, false, false)
		add(open, permissiondomain.AuthorOwner, permissiondomain.RuleFollow, false, false, true)
	}
	title = "x"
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
	lib := libraryAt(s.Library(), kernel.NewFakeClock(t0.Add(readAfter)))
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
	circle := circles(t, s)
	for _, level := range []permissiondomain.Level{permissiondomain.LevelOwnWork, permissiondomain.LevelSameMachine, permissiondomain.LevelAllAgents, permissiondomain.LevelEverything} {
		must(t, s.Permission().SetLevel(ctx, owner, level, t0))
		all, _ := read(library.Query{})
		signsOfCircles(t, circle, all)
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

// signsOfCircles checks that the rows made with circles have the sign of one
// person exactly when nobody is in and nobody can let themselves in.
func signsOfCircles(t *testing.T, circle map[string]func(string), rows []library.Item) {
	t.Helper()
	seen := map[string]bool{}
	for _, it := range rows {
		if circle[it.Title] == nil {
			continue
		}
		seen[it.Title] = true
		if signedOnlyYou(it) == slices.Contains(openCircles, it.Title) {
			t.Errorf("%s: the sign says only you %v: %s", it.Title, signedOnlyYou(it), said(it))
		}
	}
	if len(seen) != len(circle) {
		t.Errorf("rows for %d of %d circles", len(seen), len(circle))
	}
}

func said(it library.Item) string {
	return fmt.Sprintf("%s by %s, unpublished %v, access %+v, public %v, with %d, invited %d, links %d, sent %d", it.ID, it.Author, it.Unpublished, it.Access, it.Public, it.SharedWith, it.Invited, it.Links, it.Sent)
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
