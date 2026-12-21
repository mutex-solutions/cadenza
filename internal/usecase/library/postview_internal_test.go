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

func TestQuestionPostsMatchTheGeneratingPost(t *testing.T) {
	poll := []Attachment{{Template: "custom-poll"}}
	posts := []Post{
		{ID: "one", SessionID: "a", RetryID: "same", Attachments: poll},
		{ID: "two", SessionID: "b", RetryID: "same", Attachments: poll},
		{ID: "review", Attachments: poll},
		{ID: "work", Attachments: poll},
		{ID: "mixed", Attachments: []Attachment{{Template: "custom-poll"}, {Template: "note"}}},
	}
	qs := []Question{
		{PostID: "one", SessionID: "a", RetryID: "post:same"},
		{PostID: "two", SessionID: "b", RetryID: "post:same"},
		{PostID: "review", RetryID: "post:", Review: true},
		{PostID: "work", RetryID: "follow-up"},
		{PostID: "mixed", RetryID: "post:"},
	}
	if got := questionPosts(posts, qs); len(got) != 2 || !got["one"] || !got["two"] {
		t.Fatalf("question posts: %v", got)
	}
}
