package storetest

import (
	"reflect"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// clientTests are the cases for the client an item came from that Run adds
// to storeTests.
func clientTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"ItemClients": testItemClients,
	}
}

// clientCanvas stores one of the owner's canvases added from a client.
func clientCanvas(t *testing.T, s Store, of kernel.OwnerID, title, clientID string, at time.Time) *library.Thread {
	t.Helper()
	c, err := library.NewOwnerArtifact(of, librarydomain.KindCanvas, title, at)
	must(t, err)
	c.ClientID = clientID
	_, err = c.PublishVersion(title, at)
	must(t, err)
	must(t, s.Library().CreateThread(ctx, c))
	return c
}

// testItemClients: the owner's artifacts and drafts keep the phone or
// browser they came from, and the library and the drafts list name it: a
// signed-in device or one approved in Local mode, never another owner's.
func testItemClients(t *testing.T, s Store) {
	a, r := s.Access(), s.Library()
	signedIn := func(id string, of kernel.OwnerID, name string) {
		must(t, a.CreateSigninDevice(ctx, &accessdomain.Device{ID: id, Account: of, Kind: accessdomain.DeviceBrowser, Name: name,
			Method: "passkey", TokenHash: "tok_" + id, TokenExpiresAt: t0.Add(time.Hour), CreatedAt: t0, LastUsedAt: t0,
			ExpiresAt: t0.Add(time.Hour)}))
	}
	signedIn("sd_chrome", owner, "Chrome on macOS")
	// The same phone signed in again is a second device with the same name.
	signedIn("sd_pixel_1", owner, "Pixel 9")
	signedIn("sd_pixel_2", owner, "Pixel 9")
	signedIn("sd_theirs", "o_2", "Their laptop")
	must(t, a.CreateTrustedDevice(ctx, &access.TrustedDevice{ID: "dv_ipad", Owner: owner, Name: "iPad", Kind: "phone", CreatedAt: t0, LastSeenAt: t0}))

	want := map[string]string{}
	for i, c := range []struct{ title, client, name string }{
		{"From Chrome", "sd_chrome", "Chrome on macOS"},
		{"From the phone", "sd_pixel_1", "Pixel 9"},
		{"From the phone again", "sd_pixel_2", "Pixel 9"},
		{"From the iPad", "dv_ipad", "iPad"},
		{"From nowhere", "", ""},
		{"From a forgotten client", "sd_gone", ""},
		{"From another owner's client", "sd_theirs", ""},
	} {
		th := clientCanvas(t, s, owner, c.title, c.client, t0.Add(time.Duration(i)*time.Minute))
		want[th.ID] = c.name
		got, err := r.GetThread(ctx, owner, th.ID)
		must(t, err)
		if got.ClientID != c.client {
			t.Fatalf("%s: client %q, want %q", c.title, got.ClientID, c.client)
		}
	}
	rows, err := r.LibraryPage(ctx, owner, library.PageQuery{Limit: 20})
	must(t, err)
	if len(rows) != len(want) {
		t.Fatalf("%d rows, want %d", len(rows), len(want))
	}
	for _, row := range rows {
		if row.ClientName != want[row.ID] {
			t.Fatalf("%s: client name %q, want %q", row.Title, row.ClientName, want[row.ID])
		}
	}
	counts, err := r.LibraryCounts(ctx, owner, library.Filter{})
	must(t, err)
	if got, want := library.FoldCounts(counts).Clients, []library.GroupCount{
		{Key: librarydomain.GroupYours, Total: 3, Matching: 3},
		{Key: "c:Chrome on macOS", Name: "Chrome on macOS", Total: 1, Matching: 1},
		{Key: "c:Pixel 9", Name: "Pixel 9", Total: 2, Matching: 2},
		{Key: "c:iPad", Name: "iPad", Total: 1, Matching: 1},
	}; !reflect.DeepEqual(got, want) {
		t.Fatalf("client counts\ngot  %+v\nwant %+v", got, want)
	}
	testDraftClients(t, s)
}

func testDraftClients(t *testing.T, s Store) {
	t.Helper()
	r := s.Library()
	names := map[string]string{}
	for i, c := range []struct{ client, name string }{{"sd_chrome", "Chrome on macOS"}, {"dv_ipad", "iPad"}, {"", ""}, {"sd_theirs", ""}} {
		d, err := library.NewDraft(owner, "", library.DraftContent{Title: "Draft"}, t0.Add(time.Duration(i)*time.Minute))
		must(t, err)
		d.ClientID = c.client
		must(t, r.CreateDraft(ctx, d))
		names[d.ID] = c.name
		got, err := r.GetDraft(ctx, owner, d.ID)
		must(t, err)
		if got.ClientID != c.client {
			t.Fatalf("draft client %q, want %q", got.ClientID, c.client)
		}
	}
	list, err := r.ListDrafts(ctx, owner)
	must(t, err)
	if len(list) != len(names) {
		t.Fatalf("%d drafts, want %d", len(list), len(names))
	}
	for _, d := range list {
		if d.ClientName != names[d.ID] {
			t.Fatalf("draft %s: client name %q, want %q", d.ID, d.ClientName, names[d.ID])
		}
	}
}
