package storetest

import (
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// People are found by how the words of their handle and name start, without
// accents, a few at a time by handle. Who blocked the viewer always comes too.
// The handles here stand in one order wherever a database puts a dot or a dash.
func testFindPeople(t *testing.T, s Store) {
	st := s.Sharing()
	for who, name := range map[string]string{"mai.tran": "Trần Thị Mai", "bao-le": "Bảo Lê", "omai": "Øre 5%_", "maize": "mai@example.com", "zoe": "Мария 日本"} {
		p := handled(kernel.OwnerID(who), who)
		p.Name = name
		must(t, st.SaveProfile(ctx, p))
	}
	kept := handled("kept", "")
	kept.Kept, kept.Name = "mai.kept", "Mai"
	must(t, st.SaveProfile(ctx, kept))
	find := func(words []string, after string, limit int) (out []string) {
		t.Helper()
		found, err := st.FindPeople(ctx, "ana", words, after, limit)
		must(t, err)
		for i := range found {
			out = append(out, found[i].Handle)
		}
		return out
	}
	for _, c := range []struct {
		words []string
		after string
		limit int
		want  []string
	}{
		{nil, "", 9, []string{"bao-le", "mai.tran", "maize", "omai", "zoe"}},
		{nil, "", 2, []string{"bao-le", "mai.tran"}},
		{nil, "mai.tran", 2, []string{"maize", "omai"}},
		{[]string{"mai"}, "", 9, []string{"mai.tran", "maize"}},
		{[]string{"mai", "tr"}, "", 9, []string{"mai.tran"}},
		{[]string{"thi", "mai", "tran", "t", "m", "th", "tr", "ma", "nobody"}, "", 9, []string{"mai.tran"}}, // the caller looks for the ninth
		{[]string{"example"}, "", 9, nil},
		{[]string{"or"}, "", 9, []string{"omai"}},
		{[]string{"мар"}, "", 9, []string{"zoe"}},
		{[]string{"日"}, "", 9, []string{"zoe"}},
		{[]string{"rai"}, "", 9, nil},
	} {
		if got := find(c.words, c.after, c.limit); !slices.Equal(got, c.want) {
			t.Errorf("%q after %q, at most %d: %q, want %q", c.words, c.after, c.limit, got, c.want)
		}
	}
	must(t, st.AddBlock(ctx, "zoe", "ana", at))
	if got := find([]string{"mai"}, "", 9); !slices.Equal(got, []string{"mai.tran", "maize", "zoe"}) {
		t.Errorf("with one who blocked ana: %q", got)
	}
	renamed := handled("mai.tran", "chi")
	must(t, st.SaveProfile(ctx, renamed))
	if got := find([]string{"tran"}, "", 9); !slices.Equal(got, []string{"zoe"}) {
		t.Errorf("by the name before: %q", got)
	}
}
