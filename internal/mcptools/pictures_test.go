package mcptools

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func sentFiles(names ...string) []spec.ResponseFile {
	files := make([]spec.ResponseFile, 0, len(names))
	for _, n := range names {
		f := spec.ResponseFile{FileRef: media.FileRef{Name: n, Type: media.TypeWebP}, URL: "https://files.test/" + n}
		if strings.HasSuffix(n, ".txt") {
			f.Type = "text/plain"
		}
		files = append(files, f)
	}
	return files
}

// seen is what follows the JSON of a result: a picture's bytes, or text.
func seen(r *mcp.CallToolResult) []string {
	var out []string
	for _, c := range r.Content[1:] {
		switch c := c.(type) {
		case *mcp.ImageContent:
			out = append(out, c.MIMEType+" "+string(c.Data))
		case *mcp.TextContent:
			out = append(out, c.Text)
		}
	}
	return out
}

func nextStep(t *testing.T, r *mcp.CallToolResult) string {
	t.Helper()
	var said struct {
		NextStep string `json:"next_step"`
	}
	if err := json.Unmarshal([]byte(r.Content[0].(*mcp.TextContent).Text), &said); err != nil {
		t.Fatalf("the first content is not the JSON alone: %v", err)
	}
	return said.NextStep
}

// Every tool that hands over an answer gives its pictures as pictures.
func TestPicturesOfAnAnswerComeAsPictures(t *testing.T) {
	answer := &spec.Response{ID: "r_1", Files: sentFiles("a.webp", "log.txt", "b.webp")}
	for name, c := range map[string]struct {
		tool string
		args map[string]any
		out  any
	}{
		"wait":           {"wait", map[string]any{"question_id": "q_1"}, spec.WaitOutput{Answer: answer, NextStep: media.FilesStep(3)}},
		"wait on a post": {"wait", map[string]any{"question_id": "p_1"}, spec.PostAnswers{Items: []spec.PostAnswer{{}, {Answer: answer}}, NextStep: media.FilesStep(3)}},
		"inbox":          {"inbox", nil, spec.ResponsesOutput{Items: []spec.Response{*answer}, NextStep: media.FilesStep(3)}},
		"files":          {"files", map[string]any{"reply_id": "r_1"}, spec.ReplyFiles{Files: answer.Files, NextStep: media.FilesStep(3)}},
	} {
		cs, b := connect(t, true)
		b.out = c.out
		r := call(t, cs, c.tool, c.args)
		if got := seen(r); r.IsError || !slices.Equal(got, []string{"image/jpeg a.webp", "image/jpeg b.webp"}) {
			t.Errorf("%s: %v", name, got)
		}
		if step := nextStep(t, r); !strings.HasPrefix(step, media.FilesStep(3)) || !strings.HasSuffix(step, "The 2 pictures follow, in the order listed.") {
			t.Errorf("%s says %q", name, step)
		}
	}
}

// At most four pictures come with one result, over all its answers.
func TestAtMostFourPictures(t *testing.T) {
	cs, b := connect(t, true)
	var out spec.ResponsesOutput
	for i := range 3 {
		out.Items = append(out.Items, spec.Response{Files: sentFiles(fmt.Sprintf("%d-a.webp", i), fmt.Sprintf("%d-b.webp", i))})
	}
	b.out = out
	r := call(t, cs, "inbox", nil)
	want := []string{"image/jpeg 0-a.webp", "image/jpeg 0-b.webp", "image/jpeg 1-a.webp", "image/jpeg 1-b.webp"}
	if got := seen(r); !slices.Equal(got, want) {
		t.Errorf("%v", got)
	}
	if step := nextStep(t, r); !strings.Contains(step, "The first 4 of 6 pictures follow") || !strings.Contains(step, "url or path") {
		t.Errorf("%q", step)
	}
}

// A picture that can't be read keeps its place, and the answer comes anyway.
func TestAPictureThatCantBeReadKeepsItsPlace(t *testing.T) {
	cs, b := connect(t, false)
	b.out = spec.WaitOutput{Answer: &spec.Response{Text: "look", Files: sentFiles("a.webp", "broken.webp", "c.webp")}}
	r := call(t, cs, "wait", map[string]any{"question_id": "q_1"})
	got := seen(r)
	if r.IsError || len(got) != 3 || got[0] != "image/jpeg a.webp" || !strings.Contains(got[1], "Picture 2 can't be shown") || got[2] != "image/jpeg c.webp" {
		t.Errorf("%v", got)
	}
	if strings.Contains(strings.Join(got, " "), "broken") {
		t.Errorf("the text repeats a name your human's file has: %v", got)
	}
}

func TestAnAnswerWithoutPicturesIsJSONAlone(t *testing.T) {
	for name, files := range map[string][]spec.ResponseFile{"no files": nil, "a text": sentFiles("log.txt")} {
		cs, b := connect(t, false)
		b.out = spec.WaitOutput{Answer: &spec.Response{Files: files}}
		if r := call(t, cs, "wait", map[string]any{"question_id": "q_1"}); len(r.Content) != 1 || strings.Contains(text(r), "follow") {
			t.Errorf("%s: %d contents, %s", name, len(r.Content), text(r))
		}
	}
}

func TestFilesNeedsAReply(t *testing.T) {
	cs, b := connect(t, false)
	if r := call(t, cs, "files", map[string]any{"reply_id": " "}); !r.IsError || !strings.Contains(text(r), "reply_id") || len(b.calls) != 0 {
		t.Errorf("%s, calls %v", text(r), b.calls)
	}
}

// Pictures are made before the answer counts as picked up: an agent that hangs
// up while they are made has not got it. They are made once.
func TestPicturesAreMadeBeforeTheAnswerIsPickedUp(t *testing.T) {
	answer := &spec.Response{ID: "r_1", Files: sentFiles("a.webp", "broken.webp")}
	for tool, out := range map[string]any{"wait": spec.WaitOutput{Answer: answer}, "inbox": spec.ResponsesOutput{Items: []spec.Response{*answer}}} {
		cs, b := connect(t, true)
		b.out = out
		args := map[string]any{}
		if tool == "wait" {
			args["question_id"] = "q_1"
		}
		call(t, cs, tool, args)
		if want := []string{tool, "picture a.webp", "picture broken.webp", "picked up"}; !slices.Equal(b.calls, want) {
			t.Errorf("%s: %v", tool, b.calls)
		}
	}
}

// An agent calls wait on a post again and again until every question is
// answered. The pictures come with the last call only, and until then the
// result says how to get them.
func TestAPostWithOpenQuestionsSaysWhereItsPicturesAre(t *testing.T) {
	cs, b := connect(t, true)
	b.out = spec.PostAnswers{Status: spec.AnswersOpen, NextStep: media.FilesStep(1), Items: []spec.PostAnswer{{}, {Answer: &spec.Response{Files: sentFiles("a.webp")}}}}
	r := call(t, cs, "wait", map[string]any{"question_id": "p_1"})
	if step := nextStep(t, r); len(r.Content) != 1 || !strings.HasPrefix(step, media.FilesStep(1)) || !strings.Contains(step, "the files tool gives those of one answer now") {
		t.Errorf("%d contents, %q", len(r.Content), step)
	}
}

// The line counts the pictures that came, and one that can't be shown takes
// no other's place.
func TestTheLineCountsWhatCame(t *testing.T) {
	for _, c := range []struct {
		files []string
		shown int
		says  string
	}{
		{[]string{"a.webp", "broken.webp", "c.webp", "d.webp"}, 3, "3 of 4 pictures follow, in the order listed, with a line"},
		{[]string{"a.webp", "broken.webp", "c.webp", "d.webp", "e.webp"}, 4, "4 of 5 pictures follow"},
		{[]string{"a.webp", "broken.webp", "c.webp", "d.webp", "e.webp", "f.webp"}, 4, "Get the others with the files tool"},
		{[]string{"broken.webp"}, 0, "No picture can be shown here"},
		{slices.Repeat([]string{"broken.webp"}, 20), 0, "No picture can be shown here"},
	} {
		cs, b := connect(t, true)
		b.out = spec.WaitOutput{Answer: &spec.Response{Files: sentFiles(c.files...)}}
		r := call(t, cs, "wait", map[string]any{"question_id": "q_1"})
		shown := 0
		for _, content := range r.Content {
			if _, ok := content.(*mcp.ImageContent); ok {
				shown++
			}
		}
		if step := nextStep(t, r); shown != c.shown || !strings.Contains(step, c.says) || len(r.Content) > 1+maxTried {
			t.Errorf("%v: %d pictures of %d contents, %q", c.files, shown, len(r.Content), step)
		}
	}
}
