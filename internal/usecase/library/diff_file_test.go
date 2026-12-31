package library_test

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

type diffCase struct {
	Name  string
	Diff  string
	Lines []struct {
		Line             int
		Side, File, Text string
	}
}

func diffCases(t *testing.T) (cases []diffCase) {
	t.Helper()
	raw, err := os.ReadFile("../../template/testdata/diff-files.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	return cases
}

func (f *fixture) postDiff(t *testing.T, diff string) library.ShowOutput {
	t.Helper()
	data, _ := json.Marshal(map[string]any{"summary": "x", "diff": map[string]any{"diff": diff}})
	out, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Diff", RetryID: "r1", NewThread: true,
		Attachments: []library.AttachmentInput{{Template: "code-change", Data: data}}})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// spotOf reads a spot as an app sends it.
func spotOf(t *testing.T, sent string) *library.Spot {
	t.Helper()
	var s library.Spot
	if err := json.Unmarshal([]byte(sent), &s); err != nil {
		t.Fatal(err)
	}
	return &s
}

// fileIn is the file a spot names, as an app or an agent reads it.
func fileIn(t *testing.T, s *library.Spot) string {
	t.Helper()
	raw, _ := json.Marshal(s)
	var said struct{ File string }
	if err := json.Unmarshal(raw, &said); err != nil {
		t.Fatal(err)
	}
	return said.File
}

// Every file of a diff counts its lines anew, so a comment on a line says
// which file it is in: to the agent, and to the people on the page.
func TestACommentOnALineOfADiffNamesItsFile(t *testing.T) {
	for _, c := range diffCases(t) {
		t.Run(c.Name, func(t *testing.T) {
			f := setup(t)
			out := f.postDiff(t, c.Diff)
			for _, l := range c.Lines {
				sent, _ := json.Marshal(map[string]any{"attachment": 0, "block": "diff", "line": l.Line, "side": l.Side, "quote": l.Text, "file": l.File})
				if _, err := f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: out.PostID, Kind: librarydomain.ReplyComment, Text: "Why?", Spot: spotOf(t, string(sent))}); err != nil {
					t.Fatal(err)
				}
			}
			inbox, err := f.Library.Responses(ctx, f.a)
			if err != nil {
				t.Fatal(err)
			}
			view, err := f.Library.ThreadView(ctx, f.owner, out.ThreadID)
			if err != nil {
				t.Fatal(err)
			}
			if len(inbox.Items) != len(c.Lines) || len(view.Replies) != len(c.Lines) {
				t.Fatalf("%d in the inbox, %d on the page, want %d", len(inbox.Items), len(view.Replies), len(c.Lines))
			}
			for i, l := range c.Lines {
				if got := fileIn(t, inbox.Items[i].Spot); got != l.File {
					t.Errorf("inbox: line %d (%s) %q is in %q, want %q", l.Line, l.Side, l.Text, got, l.File)
				}
				if got := fileIn(t, view.Replies[i].Spot); got != l.File {
					t.Errorf("page: line %d (%s) %q is in %q, want %q", l.Line, l.Side, l.Text, got, l.File)
				}
			}
		})
	}
}

// An app from before sends no file, and comments made before have none: the
// file is named where only one fits, and never guessed.
func TestAFileIsNamedOnlyWhereItIsSure(t *testing.T) {
	several := diffCases(t)[0].Diff + "--- a/long.txt\n+++ b/long.txt\n@@ -70 +70 @@\n-a\n+b\n"
	for sent, want := range map[string]string{
		`"line":1,"side":"new","quote":"package name2"`:                        "new/name.go",
		`"line":1,"side":"old","quote":"gone"`:                                 "gone.txt",
		`"line":70,"side":"new","quote":"something else"`:                      "long.txt", // no other file has such a line
		`"line":1,"side":"new","quote":"same after"`:                           "",         // in two files
		`"line":1,"side":"new"`:                                                "",
		`"line":1,"side":"new","quote":"in no file"`:                           "",
		`"line":1,"side":"new","quote":"same after","file":"phone/index.ts"`:   "phone/index.ts",
		`"line":1,"side":"new","quote":"package app","file":"made/up.go"`:      "src/app.go",
		`"line":1,"side":"new","quote":"same after","file":"made/up.go"`:       "",
		`"line":999,"side":"new","quote":"same after","file":"web/index.ts"`:   "",
		`"quote":"the diff as a whole","file":"web/index.ts"`:                  "",
		`"line":1,"side":"new","quote":"same after","file":"web/index.ts\n x"`: "",
	} {
		t.Run(sent, func(t *testing.T) {
			f := setup(t)
			out := f.postDiff(t, several)
			spot := spotOf(t, `{"attachment":0,"block":"diff",`+sent+`}`)
			if _, err := f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: out.PostID, Kind: librarydomain.ReplyComment, Text: "Why?", Spot: spot}); err != nil {
				t.Fatal(err)
			}
			inbox, _ := f.Library.Responses(ctx, f.a)
			if len(inbox.Items) != 1 || fileIn(t, inbox.Items[0].Spot) != want {
				t.Errorf("the inbox names %q, want %q", fileIn(t, inbox.Items[0].Spot), want)
			}
		})
	}
}

// A comment stored before files were named gets its file as it is read.
func TestACommentFromBeforeGetsItsFile(t *testing.T) {
	f := setup(t)
	out := f.postDiff(t, diffCases(t)[0].Diff)
	if _, err := f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: out.PostID, Kind: librarydomain.ReplyComment, Text: "Why?",
		Spot: &library.Spot{Block: "diff", Line: 1, Side: "new", Quote: "# New"}}); err != nil {
		t.Fatal(err)
	}
	stored, err := f.Store.Library().ListReplies(ctx, f.owner, out.ThreadID)
	if err != nil || len(stored) != 1 || fileIn(t, stored[0].Spot) != "" {
		t.Fatalf("what is stored is what was sent: %+v, %v", stored, err)
	}
	view, _ := f.Library.ThreadView(ctx, f.owner, out.ThreadID)
	inbox, _ := f.Library.Responses(ctx, f.a)
	if got := []string{fileIn(t, view.Replies[0].Spot), fileIn(t, inbox.Items[0].Spot)}; got[0] != "docs/new.md" || got[1] != got[0] {
		t.Errorf("the page and the inbox name %q", got)
	}
}
