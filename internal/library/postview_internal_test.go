package library

import "testing"

// The app's canvas editor starts from the published Markdown, so a post
// carries its source next to the rendered HTML.
func TestPostViewCarriesTheMarkdownSource(t *testing.T) {
	pv := postView(Post{ID: "p_1", Seq: 2, Title: "Copy rules", Summary: "# Rules", SummaryHTML: "<h1>Rules</h1>"})
	if pv.Summary != "# Rules" || pv.SummaryHTML != "<h1>Rules</h1>" || pv.Seq != 2 {
		t.Fatalf("postView = %+v", pv)
	}
}
