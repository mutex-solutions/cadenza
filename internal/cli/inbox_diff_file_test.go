package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Two files of one name, and the same line in both: the inbox and the answer
// a wait gives say which one is meant, for programs and in words.
func TestTheInboxNamesTheFileOfALineInADiff(t *testing.T) {
	w := newWorld(t)
	w.login()
	diff := "--- a/web/index.ts\n+++ b/web/index.ts\n@@ -1 +1 @@\n-a\n+b\n--- a/phone/index.ts\n+++ b/phone/index.ts\n@@ -1 +1 @@\n-a\n+b\n"
	data, _ := json.Marshal(map[string]any{"summary": "x", "diff": map[string]any{"diff": diff}})
	w.writeFile("d.json", data)
	show := w.mustRun("post", "--title", "x", "--template", "code-change", "--data", "@d.json", "--review")
	var spot library.Spot
	if err := json.Unmarshal([]byte(`{"block":"diff","line":1,"side":"new","quote":"b","file":"phone/index.ts"}`), &spot); err != nil {
		t.Fatal(err)
	}
	ctx, post := context.Background(), show["post"].(string)
	if _, err := w.Library.AddReply(ctx, w.owner, library.ReplyInput{PostID: post, Kind: spec.ReplyComment, Text: "Why?", Spot: &spot}); err != nil {
		t.Fatal(err)
	}
	question := show["question"].(string)
	if _, err := w.Library.Answer(ctx, w.owner, question, library.AnswerInput{Verdict: spec.VerdictRequestChanges, Text: "Not this", PostID: post, Spot: &spot}); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"wait", question}, {"inbox"}} {
		var text bytes.Buffer
		a := w.app(&text)
		a.JSON = false
		if args[0] == "inbox" {
			args = append(args, "--no-ack")
		}
		a.Run(args)
		if said := strings.Join(strings.Fields(text.String()), " "); !strings.Contains(said, "File: phone/index.ts") || !strings.Contains(said, "Line: 1") {
			t.Errorf("%v names no file:\n%s%s", args, text.String(), w.stderr.String())
		}
		if said, _ := w.run(args...); !strings.Contains(said, `"file":"phone/index.ts"`) || !strings.Contains(said, `"line":1`) {
			t.Errorf("%v --json names no file: %s", args, said)
		}
	}
}
