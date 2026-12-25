package storetest

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// testSearchPageTitles finds an artifact by the title of any of its pages,
// in any version, and a flat template by its last slot.
func testSearchPageTitles(t *testing.T, s Store) {
	r := s.Library()
	mID, sID := seed(t, s)
	th := library.NewThread(library.Actor{Owner: owner, SessionID: sID, MachineID: mID}, "Review", t0)
	must(t, r.CreateThread(ctx, th))
	post := func(seq int, a library.Attachment) {
		id := fmt.Sprintf("p_pages%d", seq)
		must(t, r.CreatePost(ctx, &library.Post{ID: id, Owner: owner, ThreadID: th.ID, Seq: seq, SessionID: sID, RetryID: id, CreatedAt: t0,
			Attachments: []library.Attachment{a}}))
	}
	finds := func(queries ...string) {
		t.Helper()
		for _, q := range queries {
			if !slices.Contains(walk(t, s, library.Filter{Words: library.SearchWords(q)}, 10), th.ID) {
				t.Errorf("search %q does not find the artifact", q)
			}
		}
	}
	var titles []string
	for i := range 52 {
		titles = append(titles, fmt.Sprintf("%d. Checkout keeps the choice of a customer, reason%d", i+1, i+1))
	}
	post(1, pagesTitled(append(titles, "Kế hoạch Zanzibar")...))
	finds("pages", "reason1", "reason52", "zanzibar", "hoạch", "hoach")
	post(2, pagesTitled(append(titles, "Pemba")...))
	finds("pemba", "zanzibar")

	slots := map[string]string{}
	for i := range template.MaxSlots {
		slots[fmt.Sprintf("slot%035d", i)] = "x"
	}
	data, err := json.Marshal(slots)
	must(t, err)
	post(3, library.Attachment{Template: "flat", Version: 1, Data: data, View: json.RawMessage(`{"slots":[]}`)})
	finds(fmt.Sprintf("slot%035d", template.MaxSlots-1))
}

// pagesTitled is a stored attachment of pages with these titles.
func pagesTitled(titles ...string) library.Attachment {
	v := template.View{Template: template.LayoutName, Version: template.LayoutVersion}
	for i, title := range titles {
		name := fmt.Sprintf("p%d_1", i)
		v.Slots = append(v.Slots, template.ViewSlot{Name: name, Block: template.BlockText, Label: title, Value: template.Markdown{MD: "x", HTML: "<p>x</p>"}})
		v.Pages = append(v.Pages, template.Page{ID: fmt.Sprintf("p%d", i), Title: title, Slots: []string{name}})
	}
	view, _ := json.Marshal(v) // plain text and numbers always encode
	return library.Attachment{Template: template.LayoutName, Version: template.LayoutVersion, Data: json.RawMessage(`{"$pages":[]}`), View: view}
}
