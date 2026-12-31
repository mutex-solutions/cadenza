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

// The agent has posted version 2 when it reads what was said about version 1:
// the inbox, and a wait on the question or on its post, say which version the
// line is of, for programs and in words.
func TestALineIsToldWithItsVersion(t *testing.T) {
	w := newWorld(t)
	w.login()
	post := func(lines string, more ...string) map[string]any {
		data, _ := json.Marshal(map[string]any{"summary": "x", "diff": map[string]any{"diff": "--- a/a.go\n+++ b/a.go\n" + lines}})
		w.writeFile("d.json", data)
		return w.mustRun(append([]string{"post", "--title", "Fix", "--template", "code-change", "--data", "@d.json"}, more...)...)
	}
	one := post("@@ -1 +1 @@\n-a\n+b\n", "--review")
	id, question := one["post"].(string), one["question"].(string)
	ctx, spot := context.Background(), &library.Spot{Block: "diff", Line: 1, Side: "new", Quote: "b"}
	for _, s := range []*library.Spot{spot, {Block: "summary"}} {
		if _, err := w.Library.AddReply(ctx, w.owner, library.ReplyInput{PostID: id, Kind: spec.ReplyComment, Text: "Why?", Spot: s}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := w.Library.Answer(ctx, w.owner, question, library.AnswerInput{Verdict: spec.VerdictRequestChanges, Text: "Not this", PostID: id, Spot: spot}); err != nil {
		t.Fatal(err)
	}
	post("@@ -1 +1,2 @@\n-a\n+new\n+b\n", "--artifact", one["thread"].(string))

	for _, args := range [][]string{{"inbox", "--no-ack"}, {"wait", id, "--brief"}, {"wait", question}} {
		var text bytes.Buffer
		a := w.app(&text)
		a.JSON = false
		a.Run(args)
		said := strings.Join(strings.Fields(text.String()), " ")
		if !strings.Contains(said, "Line: 1 of version 1") {
			t.Errorf("%v doesn't say which version the line is of:\n%s%s", args, text.String(), w.stderr.String())
		}
		if args[0] == "inbox" && !strings.Contains(said, "Block: summary Version: 1") {
			t.Errorf("the inbox doesn't say which version the part is of:\n%s", text.String())
		}
		if said, _ := w.run(args...); !strings.Contains(said, `"line":1`) || !strings.Contains(said, `"version":1`) {
			t.Errorf("%v --json names no version: %s", args, said)
		}
	}
}

// The plan check says it in its sentence; an older server names no version.
func TestThePlanCheckSaysWhichVersionAPartIsOf(t *testing.T) {
	for sent, want := range map[string]string{
		`{"block":"steps","version":2}`:             `(about "steps" of version 2) `,
		`{"quote":"ship","version":2}`:              `(about the text "ship" of version 2) `,
		`{"block":"s","quote":"ship","version":12}`: `(about "s", the text "ship" of version 12) `,
		`{"block":"steps"}`:                         `(about "steps") `,
		`{"version":2}`:                             ``,
	} {
		var s spec.Spot
		if err := json.Unmarshal([]byte(sent), &s); err != nil {
			t.Fatal(err)
		}
		if got := spotPrefix(&s); got != want {
			t.Errorf("%s: %q, want %q", sent, got, want)
		}
	}
}
