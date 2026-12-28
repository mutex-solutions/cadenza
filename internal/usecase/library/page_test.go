package library

import (
	"reflect"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func TestParseFilter(t *testing.T) {
	cases := []struct {
		name string
		in   Query
		want Filter
		bad  bool
	}{
		{"empty is everything but archived", Query{}, Filter{}, false},
		{"all is no who", Query{Who: librarydomain.WhoAll}, Filter{}, false},
		{"flags and where", Query{NeedsYou: true, Starred: true, Machine: "m_1", Session: "s_1", Agent: "codex", Archived: true, Who: librarydomain.WhoAgents},
			Filter{NeedsYou: true, Starred: true, MachineID: "m_1", SessionID: "s_1", Agent: "codex", Archived: true, Who: librarydomain.WhoAgents}, false},
		{"also list, spaces and repeats", Query{Also: "approved, public,approved,"},
			Filter{Also: []string{librarydomain.AlsoApproved, librarydomain.AlsoPublic}}, false},
		{"only you", Query{Also: "only_you,public"}, Filter{Also: []string{librarydomain.AlsoOnlyYou, librarydomain.AlsoPublic}}, false},
		{"archived only reads the archived rows", Query{Also: "archived"},
			Filter{Also: []string{librarydomain.AlsoArchived}, Archived: true}, false},
		{"search words", Query{Q: "Fix  checkout"}, Filter{Words: []string{"fix", "checkout"}}, false},
		{"unknown who", Query{Who: "mine"}, Filter{}, true},
		{"unknown also", Query{Also: "approved,secret"}, Filter{}, true},
		{"machine not UTF-8", Query{Machine: "\xff"}, Filter{}, true},
		{"agent with NUL", Query{Agent: "a\x00"}, Filter{}, true},
		{"session with NUL", Query{Session: "s\x00"}, Filter{}, true},
		{"search too long", Query{Q: strings.Repeat("a", kernel.MaxParamBytes+1)}, Filter{}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := ParseFilter(c.in)
			if c.bad {
				if !kernel.Is(err, kernel.KindInvalid) {
					t.Fatalf("want invalid, got %v", err)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %+v %v, want %+v", got, err, c.want)
			}
		})
	}
}

func TestSearchWords(t *testing.T) {
	long := strings.Repeat("é", MaxWordRunes+5)
	cases := []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"  ", nil},
		{"Fix checkout", []string{"fix", "checkout"}},
		{"build-1 root_cause acme/shop", []string{"build", "1", "root", "cause", "acme", "shop"}},
		{`"quoted" * OR 'x':*`, []string{"quoted", "or", "x"}},
		{"Café CAFÉ", []string{"café"}},
		{"%", []string{"%"}},
		{" - ‼️ ", []string{"-", "‼️"}},
		{"100%", []string{"100"}},
		{"🚀", []string{"🚀"}},
		{"日本語 テスト", []string{"日本語", "テスト"}},
		{"Cafe\u0301 cafe", []string{"café", "cafe"}},
		{"a b c d e f g h i j", []string{"a", "b", "c", "d", "e", "f", "g", "h"}},
		{long, []string{strings.Repeat("é", MaxWordRunes)}},
	}
	for _, c := range cases {
		if got := SearchWords(c.in); !reflect.DeepEqual(got, c.want) {
			t.Errorf("SearchWords(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestPageLimit(t *testing.T) {
	for in, want := range map[int]int{0: PageSize, 1: 1, MaxPageSize: MaxPageSize} {
		if got, err := PageLimit(in); err != nil || got != want {
			t.Errorf("PageLimit(%d) = %d, %v", in, got, err)
		}
	}
	for _, in := range []int{-1, MaxPageSize + 1} {
		if _, err := PageLimit(in); !kernel.Is(err, kernel.KindInvalid) {
			t.Errorf("PageLimit(%d) must be invalid, got %v", in, err)
		}
	}
}

func TestCursorRoundTrip(t *testing.T) {
	c := Cursor{UpdatedAt: 1765700000123, ID: "t_abc:def"}
	got, err := ParseCursor(c.String())
	if err != nil || got == nil || *got != c {
		t.Fatalf("round trip: %+v %v", got, err)
	}
	if got, err := ParseCursor(""); got != nil || err != nil {
		t.Fatalf("empty cursor is the first page: %+v %v", got, err)
	}
	for _, bad := range []string{"%%%", Cursor{ID: ""}.String(), "bm90LWEtbnVtYmVyOnQ", "MTIz", Cursor{UpdatedAt: 1, ID: "t\xff"}.String(),
		Cursor{UpdatedAt: 1, ID: "t\x00"}.String(), Cursor{UpdatedAt: 1, ID: strings.Repeat("t", kernel.MaxIDBytes+1)}.String()} {
		if _, err := ParseCursor(bad); !kernel.Is(err, kernel.KindInvalid) {
			t.Errorf("ParseCursor(%q) must be invalid, got %v", bad, err)
		}
	}
}

func TestRowGroupsAndItem(t *testing.T) {
	agent := PageRow{ThreadRow: ThreadRow{Thread: Thread{ID: "t_1", MachineID: "m_1", SessionID: "s_1", Author: permissiondomain.AuthorAgent},
		MachineName: "vm0"}, Repo: "acme/shop", Starred: true, NeedsYou: true}
	if g := agent.Groups(); g != (GroupKeys{Client: "m:m_1", Author: librarydomain.GroupAgents}) {
		t.Fatalf("agent groups %+v", g)
	}
	yours := PageRow{ThreadRow: ThreadRow{Thread: Thread{Author: permissiondomain.AuthorOwner}}}
	if g := yours.Groups(); g != (GroupKeys{Client: librarydomain.GroupYours, Author: librarydomain.GroupYours}) {
		t.Fatalf("owner groups %+v", g)
	}
	it := agent.Item()
	if it.ID != "t_1" || it.Machine != "vm0" || it.MachineID != "m_1" || it.SessionID != "s_1" || it.Repo != "acme/shop" ||
		!it.Starred || !it.NeedsYou || it.Author != permissiondomain.AuthorAgent || it.Groups.Client != "m:m_1" || it.ClientName != "" {
		t.Fatalf("item %+v", it)
	}
}

// An upload is grouped by its client's name, so a phone that signed in twice
// is one group; a client with no name leaves it yours.
func TestRowClient(t *testing.T) {
	phone := PageRow{ThreadRow: ThreadRow{Thread: Thread{Author: permissiondomain.AuthorOwner, ClientID: "sd_1", ClientName: "Pixel 9"}}}
	if g := phone.Groups(); g != (GroupKeys{Client: "c:Pixel 9", Author: librarydomain.GroupYours}) {
		t.Fatalf("phone groups %+v", g)
	}
	if it := phone.Item(); it.ClientID != "sd_1" || it.ClientName != "Pixel 9" {
		t.Fatalf("phone item %+v", it)
	}
	unknown := PageRow{ThreadRow: ThreadRow{Thread: Thread{Author: permissiondomain.AuthorOwner, ClientID: "sd_gone"}}}
	if it := unknown.Item(); it.Groups.Client != librarydomain.GroupYours || it.ClientID != "" || it.ClientName != "" {
		t.Fatalf("unknown client item %+v", it)
	}
}

func TestFoldCounts(t *testing.T) {
	rows := []CountRow{
		{MachineID: "m_late", MachineName: "macbook", PairedAt: 200, Author: permissiondomain.AuthorAgent, Total: 4, NeedsYou: 1, Starred: 2, Matching: 0},
		{MachineID: "m_early", MachineName: "vm0", PairedAt: 100, Author: permissiondomain.AuthorAgent, Total: 5, NeedsYou: 2, Starred: 0, Matching: 3, MatchingNeedsYou: 1},
		{Author: permissiondomain.AuthorOwner, Total: 2, Starred: 1, Matching: 2},
		// Two sign-ins of one phone are one client.
		{Author: permissiondomain.AuthorOwner, ClientName: "Pixel 9", Total: 1, Matching: 1},
		{Author: permissiondomain.AuthorOwner, ClientName: "Pixel 9", Total: 2, Matching: 0},
		{Author: permissiondomain.AuthorOwner, ClientName: "Chrome on macOS", Total: 1, Matching: 1},
		{MachineID: "m_gone", Author: permissiondomain.AuthorAgent, Total: 1, Matching: 1, NeedsYou: 1, MatchingNeedsYou: 1},
	}
	want := Counts{Total: 16, Matching: 8, NeedsYou: 4, Starred: 3,
		Clients: []GroupCount{
			{Key: librarydomain.GroupYours, Total: 2, Matching: 2},
			{Key: "c:Chrome on macOS", Name: "Chrome on macOS", Total: 1, Matching: 1},
			{Key: "c:Pixel 9", Name: "Pixel 9", Total: 3, Matching: 1},
			// A removed machine is no longer known: it sorts first among machines, by key.
			{Key: "m:m_gone", Total: 1, Matching: 1, NeedsYou: 1},
			{Key: "m:m_early", Name: "vm0", Total: 5, Matching: 3, NeedsYou: 1},
			{Key: "m:m_late", Name: "macbook", Total: 4, Matching: 0},
		},
		Authors: []GroupCount{
			{Key: librarydomain.GroupYours, Total: 6, Matching: 4},
			{Key: librarydomain.GroupAgents, Total: 10, Matching: 4, NeedsYou: 2},
		},
	}
	if got := FoldCounts(rows); !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
	empty := FoldCounts(nil)
	if empty.Clients == nil || empty.Authors == nil || empty.Total != 0 {
		t.Fatalf("an empty library still has empty lists: %+v", empty)
	}
}

func TestClientOrderSharedLast(t *testing.T) {
	keys := []string{librarydomain.GroupShared, "m:b", "c:Pixel 9", librarydomain.GroupYours, "m:a", "c:Chrome"}
	paired := map[string]int64{"m:a": 2, "m:b": 1}
	for i := range keys {
		for j := range keys {
			if i != j && clientBefore(keys[i], keys[j], paired) == clientBefore(keys[j], keys[i], paired) {
				t.Fatalf("order of %s and %s is not strict", keys[i], keys[j])
			}
		}
	}
	if !clientBefore(librarydomain.GroupYours, "c:Chrome", paired) || !clientBefore("c:Chrome", "c:Pixel 9", paired) ||
		!clientBefore("c:Pixel 9", "m:b", paired) || !clientBefore("m:b", "m:a", paired) || !clientBefore("m:a", librarydomain.GroupShared, paired) {
		t.Fatal("want yours, phones and browsers by name, machines by pairing, shared")
	}
}
