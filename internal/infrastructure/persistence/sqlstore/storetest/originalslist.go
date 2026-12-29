package storetest

// The lists of what other people opened to a person: the library with their
// artifacts among the person's own and the copies, and Shared with you.

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/searchtext"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func originalListTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"OriginalsPaged":    testOriginalsPaged,
		"OriginalsFiltered": testOriginalsFiltered,
		"OriginalsFound":    testOriginalsFound,
		"OriginalsUnread":   testOriginalsUnread,
		"OriginalsInvited":  testOriginalsInvited,
		"OriginalsTwice":    testOriginalsInvitedTwice,
	}
}

// listsName checks that each list names id for who exactly when in: the library
// with its counts, and Shared with you.
func listsName(t *testing.T, s Store, when string, who kernel.OwnerID, id string, in bool) {
	t.Helper()
	f := library.Filter{Originals: true, Archived: true, Who: librarydomain.WhoShared}
	rows, err := s.Library().LibraryPage(ctx, who, library.PageQuery{Filter: f, Limit: 50})
	must(t, err)
	if got := slices.ContainsFunc(rows, func(r library.PageRow) bool { return r.ID == id }); got != in {
		t.Errorf("%s: in the library %v, want %v", when, got, in)
	}
	counts, err := s.Library().LibraryCounts(ctx, who, f)
	must(t, err)
	if c := library.FoldCounts(counts); c.Total != len(rows) || c.Matching != len(rows) {
		t.Errorf("%s: %d rows, counted %d of %d", when, len(rows), c.Matching, c.Total)
	}
	agents, err := s.Library().SharedAgents(ctx, who)
	must(t, err)
	if (len(agents) > 0) != in {
		t.Errorf("%s: the agents a search knows: %v", when, agents)
	}
	shared, err := s.Sharing().ListSharedOriginals(ctx, who, "", t0, 50)
	must(t, err)
	if got := slices.ContainsFunc(shared, func(o sharing.SharedOriginal) bool { return o.ArtifactID == id && o.State == librarydomain.ShareIn }); got != in {
		t.Errorf("%s: in Shared with you %v, want %v", when, got, in)
	}
}

// original is an artifact of an agent of `of`, with one version that says
// text, last changed at.
type original struct {
	of                    kernel.OwnerID
	id, title, text, role string
	at                    time.Time
}

// openedTo makes o and opens it to owner.
func openedTo(t *testing.T, s Store, o original) {
	t.Helper()
	of, id, title, text, at := o.of, o.id, o.title, o.text, o.at
	m := &accessdomain.Machine{ID: kernel.NewID("m"), Owner: of, Name: "hidden-box", KeyHash: kernel.NewID("k"), CreatedAt: t0, LastSeenAt: t0}
	must(t, s.Access().CreateMachine(ctx, m))
	as := &accessdomain.AgentSession{ID: kernel.NewID("s"), Owner: of, MachineID: m.ID, Agent: "codex", Repo: "quiet-repo", ExternalID: kernel.NewID("x"),
		KeyHash: kernel.NewID("k"), CreatedAt: t0, LastUsedAt: t0}
	must(t, s.Access().CreateAgentSession(ctx, as))
	th := library.NewThread(library.Actor{Owner: of, SessionID: as.ID, MachineID: m.ID, Agent: "codex"}, title, at)
	th.ID = id
	seq, err := th.AddPost(at)
	must(t, err)
	must(t, s.Library().CreateThread(ctx, th))
	must(t, s.Library().CreatePost(ctx, &library.Post{ID: kernel.NewID("p"), Owner: of, ThreadID: id, Seq: seq, Title: title, Summary: text, SessionID: as.ID,
		RetryID: "r1", CreatedAt: at}))
	p := opened(of, id, owner)
	p.Role = o.role
	must(t, s.Sharing().SaveSharePerson(ctx, p))
}

// mixedLibrary is a library of owner's with own artifacts, copies and other
// people's artifacts, many of them changed in the same moment, and its ids in
// the order they are listed in.
func mixedLibrary(t *testing.T, s Store) []string {
	t.Helper()
	withAccounts(t, s)
	type row struct {
		id string
		at time.Time
	}
	var all []row
	for i := range 12 {
		at := t0.Add(time.Duration(i/5) * time.Minute) // five at a time tie
		id := fmt.Sprintf("%c_%02d", "tcTx"[i%4], i)
		switch i % 4 {
		case 0:
			th := library.NewThread(library.Actor{Owner: owner}, "Own", at)
			th.ID, th.Author = id, permissiondomain.AuthorOwner
			must(t, s.Library().CreateThread(ctx, th))
		case 1:
			addSharedCopy(t, s, sharedCopySpec{id: id, title: "Copy", delivery: sharingdomain.Accept, at: at})
		default:
			openedTo(t, s, original{[]kernel.OwnerID{guest, "o_third"}[i%2], id, "Opened", "text", librarydomain.RoleView, at})
		}
		all = append(all, row{id, at})
	}
	slices.SortFunc(all, func(a, b row) int {
		if c := b.at.Compare(a.at); c != 0 {
			return c
		}
		return -compareBytes(a.id, b.id)
	})
	ids := make([]string, len(all))
	for i, r := range all {
		ids[i] = r.id
	}
	return ids
}

func compareBytes(a, b string) int { return slices.Compare([]byte(a), []byte(b)) }

// Pages of any size hold the mixed list in one order, nothing twice and
// nothing missing; who doesn't ask for other people's artifacts gets none.
func testOriginalsPaged(t *testing.T, s Store) {
	want := mixedLibrary(t, s)
	f := library.Filter{Originals: true}
	for _, limit := range []int{1, 2, 3, 5, 50} {
		if got := walk(t, s, f, limit); !slices.Equal(got, want) {
			t.Errorf("pages of %d: %v\nwant %v", limit, got, want)
		}
	}
	count := func(f library.Filter) library.Counts {
		t.Helper()
		rows, err := s.Library().LibraryCounts(ctx, owner, f)
		must(t, err)
		return library.FoldCounts(rows)
	}
	c := count(f)
	if c.Total != 12 || c.Matching != 12 || len(c.Authors) != 2 || c.Authors[1] != (library.GroupCount{Key: librarydomain.GroupShared, Total: 9, Matching: 9}) {
		t.Errorf("counts: %+v", c)
	}
	if got := walk(t, s, library.Filter{}, 3); len(got) != 6 {
		t.Errorf("who doesn't ask gets %v", got)
	}
	if c := count(library.Filter{}); c.Total != 6 {
		t.Errorf("who doesn't ask counts %+v", c)
	}
	must(t, s.Sharing().AddBlock(ctx, guest, owner, t0))
	if got := walk(t, s, f, 2); len(got) != 9 {
		t.Errorf("one of the two owners blocked them: %v", got)
	}
}

// Every filter keeps the same rows as its count says, and what it may keep of
// somebody else's artifact.
func testOriginalsFiltered(t *testing.T, s Store) {
	withAccounts(t, s)
	openedTo(t, s, original{guest, "t_edit", "Edit", "", librarydomain.RoleEdit, t0})
	openedTo(t, s, original{guest, "t_view", "View", "", librarydomain.RoleView, t0.Add(time.Second)})
	openedTo(t, s, original{guest, "t_calm", "Calm", "", librarydomain.RoleEdit, t0.Add(2 * time.Second)})
	openedTo(t, s, original{guest, "t_done", "Done", "", librarydomain.RoleView, t0.Add(3 * time.Second)})
	openedTo(t, s, original{guest, "t_gone", "Gone", "", librarydomain.RoleView, t0.Add(4 * time.Second)})
	var machine, session string
	set := func(id, status string) {
		t.Helper()
		th, err := s.Library().GetThread(ctx, guest, id)
		must(t, err)
		machine, session = th.MachineID, th.SessionID
		th.Status = status
		must(t, s.Library().UpdateThread(ctx, th))
	}
	set("t_done", librarydomain.ThreadApproved)
	set("t_gone", librarydomain.ThreadArchived)
	for _, id := range []string{"t_edit", "t_view"} {
		posts, err := s.Library().ListPosts(ctx, guest, id)
		must(t, err)
		must(t, s.Library().CreateQuestion(ctx, &library.Question{ID: kernel.NewID("q"), Owner: guest, ThreadID: id, PostID: posts[0].ID, SessionID: posts[0].SessionID,
			Text: "ok?", Status: librarydomain.QuestionOpen, CreatedAt: t0}))
	}
	// The owner's own star is not theirs.
	_, err := s.Library().AddStar(ctx, guest, "t_done", t0)
	must(t, err)
	x, _ := reach(t, s, owner, "t_view")
	must(t, s.Library().StarForMember(ctx, x, t0))

	type also = []string
	for _, c := range []struct {
		name string
		f    library.Filter
		want []string
	}{
		{"all", library.Filter{}, also{"t_done", "t_calm", "t_view", "t_edit"}},
		{"with archived", library.Filter{Archived: true}, also{"t_gone", "t_done", "t_calm", "t_view", "t_edit"}},
		{"archived", library.Filter{Archived: true, Also: also{librarydomain.AlsoArchived}}, also{"t_gone"}},
		{"approved", library.Filter{Also: also{librarydomain.AlsoApproved}}, also{"t_done"}},
		{"needs you, which is for who may answer", library.Filter{NeedsYou: true}, also{"t_edit"}},
		{"starred", library.Filter{Starred: true}, also{"t_view"}},
		{"shared", library.Filter{Who: librarydomain.WhoShared}, also{"t_done", "t_calm", "t_view", "t_edit"}},
		{"yours", library.Filter{Who: librarydomain.WhoYours}, nil},
		{"agents", library.Filter{Who: librarydomain.WhoAgents}, nil},
		{"the owner's computer", library.Filter{MachineID: machine}, nil},
		{"the owner's session", library.Filter{SessionID: session}, nil},
		{"public, which is the owner's to know", library.Filter{Also: also{librarydomain.AlsoPublic}}, nil},
		{"readable, which is the owner's to know", library.Filter{Also: also{librarydomain.AlsoReadable}}, nil},
	} {
		c.f.Originals = true
		if got := walk(t, s, c.f, 2); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
		rows, err := s.Library().LibraryCounts(ctx, owner, c.f)
		must(t, err)
		n := library.FoldCounts(rows)
		total := 4
		if c.f.Archived {
			total = 5
		}
		if n.Matching != len(c.want) || n.Total != total || n.NeedsYou != 1 || n.Starred != 1 {
			t.Errorf("%s: counted %+v, want %d of %d", c.name, n, len(c.want), total)
		}
		if needs := n.Authors[0].NeedsYou; (needs == 1) != slices.Contains(c.want, "t_edit") {
			t.Errorf("%s: %d of them need you", c.name, needs)
		}
	}
}

// A search finds somebody else's artifact by what an invited person reads of
// it, never by its owner's computer or repo.
func testOriginalsFound(t *testing.T, s Store) {
	withAccounts(t, s)
	openedTo(t, s, original{guest, "t_trip", "Trip to Đà Nẵng", "packing list for e-mail", librarydomain.RoleView, t0})
	openedTo(t, s, original{"o_third", "t_menu", "Menu", "soup and bread", librarydomain.RoleView, t0.Add(time.Second)})
	openedTo(t, s, original{"o_third", "t_closed", "Closed soup", "soup", librarydomain.RoleView, t0.Add(2 * time.Second)})
	p := opened("o_third", "t_closed", owner)
	p.State = librarydomain.ShareRemoved
	must(t, s.Sharing().SaveSharePerson(ctx, p))
	agents, err := s.Library().SharedAgents(ctx, owner)
	must(t, err)
	for q, want := range map[string][]string{
		"trip": {"t_trip"}, "nang": {"t_trip"}, "nẵng": {"t_trip"}, "pack": {"t_trip"}, "e-mail": {"t_trip"}, "e-male": nil,
		"trip pack": {"t_trip"}, "trip soup": nil, "soup": {"t_menu"}, "codex": {"t_menu", "t_trip"}, "codex bread": {"t_menu"},
		"hidden": nil, "quiet": nil, "%": nil, "'": nil,
	} {
		f := library.Filter{Originals: true, Words: library.SearchWords(q)}
		f.SharedPlaces = librarydomain.Places{Agents: agents}.Match(f.Words, searchtext.Name, accessdomain.AgentLabel)
		if got := walk(t, s, f, 1); !slices.Equal(got, want) {
			t.Errorf("search %q: %v, want %v", q, got, want)
		}
		rows, err := s.Library().LibraryCounts(ctx, owner, f)
		must(t, err)
		if n := library.FoldCounts(rows); n.Matching != len(want) || n.Total != 2 {
			t.Errorf("search %q: counted %+v, want %d of 2", q, n, len(want))
		}
	}
}

// A row is unread as the opened artifact is: a version and a comment make it
// unread again, and the owner's own reading changes nothing.
func testOriginalsUnread(t *testing.T, s Store) {
	withAccounts(t, s)
	openedTo(t, s, original{guest, "t_plan", "Plan", "", librarydomain.RoleView, t0})
	x, _ := reach(t, s, owner, "t_plan")
	lib := libraryOver(s.Library())
	wants := func(when string, want bool) {
		t.Helper()
		rows := sharedPage(t, s, library.Filter{Originals: true})
		v, err := lib.OpenShared(ctx, x)
		must(t, err)
		if len(rows) != 1 || rows[0].Unread() != want || v.Thread.Unread != want {
			t.Errorf("%s: unread %v in the list and %v when opened, want %v", when, rows[0].Unread(), v.Thread.Unread, want)
		}
	}
	wants("new", true)
	th, err := s.Library().GetThread(ctx, guest, "t_plan")
	must(t, err)
	th.MarkRead(t0.Add(time.Hour))
	must(t, s.Library().UpdateThread(ctx, th))
	wants("its owner read it", true)
	must(t, s.Library().MarkMemberRead(ctx, x, t0.Add(time.Second)))
	wants("read", false)
	must(t, s.Library().CreateReply(ctx, &library.Reply{ID: "r_1", Owner: guest, ThreadID: "t_plan", SessionID: th.SessionID, Kind: librarydomain.ReplyNote,
		Text: "hm", Seq: 1, CreatedAt: t0.Add(time.Minute)}))
	wants("a comment", true)
	must(t, s.Library().MarkMemberRead(ctx, x, t0.Add(time.Minute)))
	wants("read in that moment", false)
}

// An invitation is in Shared with you and nowhere else, until it ends.
func testOriginalsInvited(t *testing.T, s Store) {
	withAccounts(t, s)
	openedTo(t, s, original{guest, "t_plan", "Plan", "", librarydomain.RoleEdit, t0})
	p := opened(guest, "t_plan", owner)
	p.State, p.EndsAt = librarydomain.ShareInvited, t0.Add(time.Hour)
	must(t, s.Sharing().SaveSharePerson(ctx, p))
	listsName(t, s, "invited", owner, "t_plan", false)
	at := func(when string, from kernel.OwnerID, now time.Time, want int) {
		t.Helper()
		rows, err := s.Sharing().ListSharedOriginals(ctx, owner, from, now, 10)
		must(t, err)
		if len(rows) != want {
			t.Errorf("%s: %+v, want %d", when, rows, want)
		}
	}
	at("invited", "", t0, 1)
	at("from them", guest, t0, 1)
	at("from somebody else", "o_third", t0, 0)
	at("ended", "", t0.Add(time.Hour), 0)
	takeDown(t, s, guest, "t_plan")
	at("taken down", "", t0, 0)
}

// Somebody invited by handle and by email is offered the higher role of what
// still waits, and the one the owner chose when they chose one.
func testOriginalsInvitedTwice(t *testing.T, s Store) {
	withAccounts(t, s)
	openedTo(t, s, original{guest, "t_plan", "Plan", "", librarydomain.RoleView, t0})
	const view, edit = librarydomain.RoleView, librarydomain.RoleEdit
	early, late, never := t0.Add(-time.Minute), t0.Add(time.Hour), time.Time{}
	for i, c := range []struct {
		role, mail         string
		ends, mailEnds     time.Time
		chosen, used, link bool // link is one the owner made, not mailed
		want               string
	}{
		{role: view, mail: edit, want: edit},
		{role: edit, mail: view, want: edit},
		{role: view, mail: edit, chosen: true, want: view},
		{role: view, mail: edit, used: true, want: view},
		{role: view, mail: edit, link: true, want: view},
		{role: view, mail: edit, mailEnds: early, want: view},
		{role: edit, mail: view, ends: early, mailEnds: late, want: view},
		{role: view, mail: edit, ends: early, mailEnds: never, want: edit},
		{role: view, mail: edit, ends: early, mailEnds: early},
		{role: view, mail: edit, ends: early, used: true},
	} {
		l := mailed(fmt.Sprintf("sl_%d", i), "t_plan", c.mail)
		l.Owner, l.EndsAt = guest, c.mailEnds
		if c.link {
			l.SentToSealed = ""
		}
		must(t, s.Sharing().CreateMailedLink(ctx, l))
		if c.used {
			must(t, s.Sharing().UseMailedLink(ctx, l.ID, "o_third", t0))
		}
		p := opened(guest, "t_plan", owner)
		p.State, p.Role, p.EndsAt, p.LinkID, p.OwnerSet = librarydomain.ShareInvited, c.role, c.ends, l.ID, c.chosen
		must(t, s.Sharing().PutSharePerson(ctx, p))
		rows, err := s.Sharing().ListSharedOriginals(ctx, owner, "", t0, 10)
		must(t, err)
		got := ""
		if len(rows) == 1 {
			got = rows[0].Role
			if rows[0].LinkID != l.ID {
				t.Errorf("case %d: link %q, want %q", i, rows[0].LinkID, l.ID)
			}
		}
		if got != c.want {
			t.Errorf("case %d: offered %q, want %q", i, got, c.want)
		}
	}
}
