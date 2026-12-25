package account_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A moved account keeps the pages of a post: its view is made again from
// the data, whatever the archive's own view says; and when the data no
// longer fits, the archive's page map is checked and kept without its HTML.
func TestImportKeepsPages(t *testing.T) {
	src := testkit.New(t)
	owner, _ := src.Owner(t)
	_, actor := src.Session(t, src.Machine(t, "vm0"), "s1")
	show, err := src.Library.Show(ctx, actor, library.ShowInput{Title: "Review", RetryID: "r1",
		Attachments: []library.AttachmentInput{{Template: template.LayoutName, Data: json.RawMessage(template.LayoutExample)}}})
	must(t, err)
	var buf bytes.Buffer
	must(t, src.Accounts.Export(ctx, owner, &buf))
	evil := `{"template":"@pages","version":1,"slots":[{"name":"start_1","block":"text","label":"Review","value":{"md":"Kept **words**","html":"<meta http-equiv=\"refresh\">"}}],` +
		`"pages":[{"id":"start","title":"Review","slots":["start_1"]}]}`
	for name, edit := range map[string]func(r map[string]any){
		"from its data":             func(r map[string]any) { r["view"] = evil },
		"from the view, data unfit": func(r map[string]any) { r["view"], r["data"] = evil, `{"$pages":"gone"}` },
	} {
		t.Run(name, func(t *testing.T) {
			dst := testkit.New(t)
			dest, _ := dst.Owner(t)
			must(t, importInto(t, dst, dest, editJSONL(t, buf.Bytes(), "attachments", edit)))
			posts, err := dst.Store.Library().ListPosts(ctx, dest, show.ThreadID)
			must(t, err)
			var v template.View
			got := posts[0].Attachments[0].View
			must(t, json.Unmarshal(got, &v))
			if strings.Contains(string(got), "<meta") {
				t.Fatalf("the archive's HTML was kept: %s", got)
			}
			if len(v.Pages) == 0 || v.Pages[0].ID != "start" || v.Pages[0].Title != "Review" {
				t.Fatalf("pages are lost: %s", got)
			}
			if name == "from its data" && (len(v.Pages) != 2 || len(v.Slots) != 3 || !v.Slots[2].Folded) {
				t.Fatalf("want the view made again from the data: %s", got)
			}
		})
	}
}
