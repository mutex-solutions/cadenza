package specmap

import (
	"encoding/json"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// The apps take the posts that only ask off a row's count, so the row must
// carry their number out of the server.
func TestALibraryRowCarriesItsQuestionPosts(t *testing.T) {
	v := library.Item{}
	v.QuestionPosts = 2
	if got := LibraryItemToSpec(v).QuestionPosts; got != 2 {
		t.Fatalf("the row says %d question posts, want 2", got)
	}
}

// Reply ranges use browser offsets, not bytes. Only the author's prose counts.
func TestReplyMentionRanges(t *testing.T) {
	v := library.ReplyView{AgentReply: "请 @mai，谢谢"}
	v.Text = "🎻 @mai's offer. `ask @mai first`\n```\n@mai\n```"
	v.Note = "[ask @mai now](https://example.org) @mai"
	v.Choice = "Ask @mai"
	data, err := json.Marshal(ReplyViewToSpec(v))
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Mentions json.RawMessage `json:"mentions"`
	}
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	const want = `[{"field":"text","start":3,"end":7},{"field":"note","start":36,"end":40},{"field":"agent_reply","start":2,"end":6}]`
	if string(got.Mentions) != want {
		t.Fatalf("reply mentions = %s, want %s", got.Mentions, want)
	}
}

func TestCommentKeepsTheAgentLabelOnOneLine(t *testing.T) {
	v := library.ThreadView{Replies: []library.ReplyView{{AuthorAgent: "mai\neditor"}}}
	for owner, want := range map[string]string{"": "mai editor, agent", "ana": "mai editor, agent of @ana"} {
		by := ThreadViewWithAuthors(v, owner, nil).Replies[0].Author
		if by == nil || !by.Agent || by.Handle != owner || by.Name != want {
			t.Errorf("owner %q: author %+v, want %q", owner, by, want)
		}
	}
}

// The post a comment is on says its version: one an app sends is not taken.
func TestAnAppCannotSayTheVersionOfASpot(t *testing.T) {
	var in spec.ReplyInput
	if err := json.Unmarshal([]byte(`{"post_id":"p_1","spot":{"attachment":0,"line":5,"version":9}}`), &in); err != nil {
		t.Fatal(err)
	}
	if got, _ := json.Marshal(ReplyInputFromSpec(in).Spot); string(got) != `{"attachment":0,"line":5}` {
		t.Errorf("the spot is taken as %s", got)
	}
}
