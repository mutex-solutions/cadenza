package storetest

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// A name kept before names were cleaned is read as people see it.
func keptNamesAreShownClean(t *testing.T, st sharing.Store) {
	t.Helper()
	key := sharingdomain.PrefixHostKey + "abc"
	for i, c := range [][2]string{{"Ho\u202eme\r\n\u200b", "Home"}, {"\u2060\u200b", "Mutex"}} {
		id := kernel.NewID("h")
		who := kernel.OwnerID(id)
		must(t, st.CreateShareHost(ctx, &sharingdomain.Host{ID: id, Owner: who, Name: c[0], URL: "https://cadenza.mutex.solutions", Key: key, CreatedAt: at}))
		h, err := st.GetShareHost(ctx, who, id)
		must(t, err)
		list, err := st.ListShareHosts(ctx, who)
		must(t, err)
		if h.Name != c[1] || h.Key != key || len(list) != 1 || list[0].Name != c[1] || !h.Named(c[1]) || !h.Named(h.URL) {
			t.Errorf("host %d is read as %+v, listed as %+v", i, h, list)
		}
		must(t, st.CreateHostKey(ctx, &sharingdomain.HostKey{ID: id, Owner: who, Label: c[0], KeyHash: id, CreatedAt: at}))
		k, err := st.HostKeyByHash(ctx, id)
		must(t, err)
		want := []string{"Home", "Another server"}[i]
		if k.Label != want {
			t.Errorf("a key's label is read as %q, want %q", k.Label, want)
		}
	}
}
