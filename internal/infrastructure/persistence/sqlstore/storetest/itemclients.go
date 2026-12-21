package storetest

import (
	"reflect"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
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
func clientCanvas(t *testing.T, s Store, title, clientID, clientName string, at time.Time) *library.Thread {
	t.Helper()
	c, err := library.NewOwnerArtifact(owner, librarydomain.KindCanvas, title, at)
	must(t, err)
	c.ClientID, c.ClientName = clientID, clientName
	_, err = c.PublishVersion(title, at)
	must(t, err)
	must(t, s.Library().CreateThread(ctx, c))
	return c
}

// testItemClients: the owner's artifacts and drafts keep the phone or
// browser they came from and its name, and the library counts them by that
// name: no device has to be there still.
func testItemClients(t *testing.T, s Store) {
	r := s.Library()
	want := map[string][2]string{}
	for i, c := range []struct{ title, client, name string }{
		{"From Chrome", "sd_chrome", "Chrome on macOS"},
		// The same phone signed in again is a second device with the same name.
		{"From the phone", "sd_pixel_1", "Pixel 9"},
		{"From the phone again", "sd_pixel_2", "Pixel 9"},
		{"From the iPad", "dv_ipad", "iPad"},
		{"From nowhere", "", ""},
	} {
		th := clientCanvas(t, s, c.title, c.client, c.name, t0.Add(time.Duration(i)*time.Minute))
		want[th.ID] = [2]string{c.client, c.name}
		got, err := r.GetThread(ctx, owner, th.ID)
		must(t, err)
		if got.ClientID != c.client || got.ClientName != c.name {
			t.Fatalf("%s: client %q %q, want %q %q", c.title, got.ClientID, got.ClientName, c.client, c.name)
		}
	}
	rows, err := r.LibraryPage(ctx, owner, library.PageQuery{Limit: 20})
	must(t, err)
	if len(rows) != len(want) {
		t.Fatalf("%d rows, want %d", len(rows), len(want))
	}
	for _, row := range rows {
		if got := [2]string{row.ClientID, row.ClientName}; got != want[row.ID] {
			t.Fatalf("%s: client %q, want %q", row.Title, got, want[row.ID])
		}
	}
	counts, err := r.LibraryCounts(ctx, owner, library.Filter{})
	must(t, err)
	if got, want := library.FoldCounts(counts).Clients, []library.GroupCount{
		{Key: librarydomain.GroupYours, Total: 1, Matching: 1},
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
	want := map[string][2]string{}
	for i, c := range [][2]string{{"sd_chrome", "Chrome on macOS"}, {"dv_ipad", "iPad"}, {"", ""}} {
		d, err := library.NewDraft(owner, "", library.DraftContent{Title: "Draft"}, t0.Add(time.Duration(i)*time.Minute))
		must(t, err)
		d.ClientID, d.ClientName = c[0], c[1]
		must(t, r.CreateDraft(ctx, d))
		want[d.ID] = c
		got, err := r.GetDraft(ctx, owner, d.ID)
		must(t, err)
		if got.ClientID != c[0] || got.ClientName != c[1] {
			t.Fatalf("draft client %q %q, want %q", got.ClientID, got.ClientName, c)
		}
	}
	list, err := r.ListDrafts(ctx, owner)
	must(t, err)
	if len(list) != len(want) {
		t.Fatalf("%d drafts, want %d", len(list), len(want))
	}
	for _, d := range list {
		if got := [2]string{d.ClientID, d.ClientName}; got != want[d.ID] {
			t.Fatalf("draft %s: client %q, want %q", d.ID, got, want[d.ID])
		}
	}
}
