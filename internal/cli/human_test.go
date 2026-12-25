package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// People get sentences, not JSON; --json keeps the JSON output.
func TestHumanOutputForPairingAndSetup(t *testing.T) {
	var b bytes.Buffer
	if err := human(&b, map[string]string{"paired": "vm2", "server": "http://192.168.1.20:24411", "next": "run `cadenza setup` to teach your agents to use Cadenza"}); err != nil {
		t.Fatal(err)
	}
	got := b.String()
	for _, want := range []string{"✓ Paired this computer as vm2 with http://192.168.1.20:24411.", "Next: Run `cadenza setup` to teach your agents to use Cadenza."} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "{") {
		t.Fatalf("JSON leaked into human output:\n%s", got)
	}
	b.Reset()
	_ = human(&b, map[string]any{"guide": "/home/me/.config/cadenza/cadenza.md", "installed": map[string]string{"claude-code": "/repo/.claude/skills/cadenza/SKILL.md"}, "version": "0.2.9", "changed_files": 2})
	if !strings.HasPrefix(b.String(), "✓ Installed the Cadenza guide for your agents.") || !strings.Contains(b.String(), "claude-code  /repo/.claude/skills/cadenza/SKILL.md") {
		t.Fatalf("setup:\n%s", b.String())
	}
}

// Text from others may hold control characters; a terminal gets none of them.
func TestHumanOutputHasNoControlCharacters(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("GET /api/v1/artifacts", map[string]any{"artifacts": []map[string]any{{"id": "t_1", "title": "A\x1b]0;x\x07\x7f\u009bB\tC"}}})
	f.refuse("GET /api/v1/templates", 400, "invalid", "bad\x1b[2K\u009b name", "")
	list := f.runText("list")
	if list.code != 0 || !strings.Contains(list.out.String(), "A\ufffd]0;x\ufffd\ufffd\ufffdB\tC") {
		t.Fatalf("exit %d: %q %q", list.code, list.out.String(), list.errOut.String())
	}
	failed := f.runText("templates")
	if failed.code == 0 || !strings.Contains(failed.errOut.String(), "ad\ufffd[2K\ufffd name") {
		t.Fatalf("exit %d: %q", failed.code, failed.errOut.String())
	}
	var out struct{ Artifacts []struct{ Title string } }
	listed := f.run("", "list", "--json").out.Bytes()
	if err := json.Unmarshal(listed, &out); err != nil || out.Artifacts[0].Title != "A\x1b]0;x\x07\x7f\u009bB\tC" {
		t.Fatalf("JSON output must keep the text: %+v %v", out, err)
	}
	refused := f.run("", "templates").errOut.Bytes()
	for _, b := range [][]byte{listed, refused} {
		if strings.ContainsFunc(string(b), func(r rune) bool { return unicode.IsControl(r) && r != '\n' }) || !bytes.Contains(b, []byte(`\u009b`)) {
			t.Fatalf("JSON output with a control character as it is: %q", b)
		}
	}
}

// A title can't turn the direction of the text around it: not for a person,
// and not in JSON on a terminal, which a program still reads as it was.
func TestOutputHasNoDirectionMarks(t *testing.T) {
	const title = "gpj.\u202egnp\u2066 x"
	f := newFakeAPI(t)
	f.answer("GET /api/v1/artifacts", map[string]any{"artifacts": []map[string]any{{"id": "t_1", "title": title}}})
	if list := f.runText("list"); !strings.Contains(list.out.String(), "gpj.\ufffdgnp\ufffd x") {
		t.Errorf("a person reads %q", list.out.String())
	}
	raw := f.run("", "list").out.Bytes()
	var out struct{ Artifacts []struct{ Title string } }
	if err := json.Unmarshal(raw, &out); err != nil || out.Artifacts[0].Title != title {
		t.Errorf("a program reads %+v %v", out, err)
	}
	if bytes.ContainsAny(raw, "\u202e\u2066") {
		t.Errorf("the marks reach the terminal in JSON: %q", raw)
	}
}

func TestPlainTextKeepsLines(t *testing.T) {
	var b bytes.Buffer
	n, err := plainText{&b}.Write([]byte("one\r\ntwo\tcột ✓\rthree\n"))
	if err != nil || n != len("one\r\ntwo\tcột ✓\rthree\n") || b.String() != "one\ntwo\tcột ✓\ufffdthree\n" {
		t.Fatalf("%d %v %q", n, err, b.String())
	}
}

func TestJSONFlagAnywhere(t *testing.T) {
	args, ok := takeJSONFlag([]string{"ask", "--json", "Ship?", "--choice", "yes"})
	if !ok || strings.Join(args, " ") != "ask Ship? --choice yes" {
		t.Fatalf("%v %v", args, ok)
	}
}

// After -- everything is text, --json too.
func TestJSONFlagStopsAtTheText(t *testing.T) {
	for _, c := range []struct {
		in, want string
		found    bool
	}{
		{"ask -- Use --json for output?", "ask -- Use --json for output?", false},
		{"ask --json -- Use --json", "ask -- Use --json", true},
	} {
		args, found := takeJSONFlag(strings.Fields(c.in))
		if strings.Join(args, " ") != c.want || found != c.found {
			t.Errorf("%q: %v %v", c.in, args, found)
		}
	}
}

func TestHumanErrors(t *testing.T) {
	var out, errOut bytes.Buffer
	a := &App{Stdout: &out, Stderr: &errOut, Getenv: func(string) string { return "" }}
	a.fail(kernel.Conflict("this computer isn't paired").WithFix("run `cadenza login <server>`"))
	if !strings.HasPrefix(errOut.String(), "error: ") || strings.Contains(errOut.String(), "{") {
		t.Fatalf("stderr: %q", errOut.String())
	}
}

// An error that starts with a name keeps the name as it is; any other starts
// with a capital letter.
func TestHumanErrorsKeepNamesAsGiven(t *testing.T) {
	for _, c := range []struct {
		msg  string
		args []string
		want string
	}{
		{"sound.m4a is not an MP4 file", []string{"./sound.m4a", "--title", "Sound"}, "error: sound.m4a is not an MP4 file.\n"},
		{"local.html loads local files (style.css) that will not exist in the viewer", nil, "error: local.html loads local files (style.css) that will not exist in the viewer.\n"},
		{"work is a folder, not a file", []string{"work"}, "error: work is a folder, not a file.\n"},
		{"notes is a mermaid source, which needs a template", []string{"docs/notes"}, "error: notes is a mermaid source, which needs a template.\n"},
		{"my notes is a folder, not a file", []string{"my notes"}, "error: my notes is a folder, not a file.\n"},
		{"t_abc is not readable at your access level", nil, "error: t_abc is not readable at your access level.\n"},
		{"file huge.csv is 31.2 MB, over the 25 MB limit for files", []string{"huge.csv"}, "error: File huge.csv is 31.2 MB, over the 25 MB limit for files.\n"},
		{"this computer isn't paired.", []string{"work"}, "error: This computer isn't paired.\n"},
	} {
		var errOut bytes.Buffer
		a := &App{Stderr: &errOut, args: c.args}
		a.fail(kernel.Invalid("%s", c.msg))
		if errOut.String() != c.want {
			t.Errorf("%q with %v: %q", c.msg, c.args, errOut.String())
		}
	}
}

func TestHumanCallsAThreadAnArtifact(t *testing.T) {
	var b strings.Builder
	_ = human(&b, map[string]any{"thread": "t_1", "post": "p_1"})
	if !strings.Contains(b.String(), "Artifact") || strings.Contains(b.String(), "Thread") {
		t.Fatalf("output:\n%s", b.String())
	}
}

// cadenza status names the computer a CLI runs on; --json keeps the "machine" key.
func TestHumanCallsAMachineAComputer(t *testing.T) {
	var b strings.Builder
	_ = human(&b, map[string]any{"cli": "0.3.0", "machine": "vm2"})
	if !strings.Contains(b.String(), "This computer:") || strings.Contains(b.String(), "Machine") {
		t.Fatalf("output:\n%s", b.String())
	}
}

// Values line up in one column, whatever their labels.
func TestHumanValuesLineUp(t *testing.T) {
	var b strings.Builder
	_ = human(&b, map[string]any{"thread": "t_1", "post": "p_1", "url": "http://x/t_1"})
	if want := "  Artifact:  t_1\n  Open:      http://x/t_1\n  Post:      p_1\n"; b.String() != want {
		t.Fatalf("got\n%swant\n%s", b.String(), want)
	}
}

// `cadenza artifacts` prints a table under its own name, with times a person
// can read.
func TestHumanListsArtifactsAsATable(t *testing.T) {
	at := time.Date(2026, 12, 22, 9, 5, 0, 0, time.Local)
	var b strings.Builder
	_ = human(&b, spec.ThreadList{Threads: []spec.ThreadSummary{
		{ID: "t_1", Title: "Ship it?", Status: "active", Machine: "vm2", Agent: "codex", Posts: 1, Kind: "post", UpdatedAt: at.UnixMilli()},
		{ID: "t_22", Title: "Daily notes", Status: "ready", Machine: "vm2", Agent: "codex", Posts: 12, Kind: "post", UpdatedAt: at.UnixMilli()}}})
	want := `  Artifacts:
    Id    Kind  Status  Agent  Computer  Open questions  Posts  Updated at        Title
    t_1   post  active  codex  vm2       0               1      2026-12-22 09:05  Ship it?
    t_22  post  ready   codex  vm2       0               12     2026-12-22 09:05  Daily notes
`
	if b.String() != want {
		t.Fatalf("got\n%swant\n%s", b.String(), want)
	}
}

// `cadenza open` prints what a version says, not the JSON it is stored as.
func TestHumanAttachments(t *testing.T) {
	var b strings.Builder
	_ = human(&b, opened{Status: "readable", Version: 1, Post: &spec.PostView{ID: "p_1", Title: "Notes", Attachments: []spec.AttachmentView{
		{Index: 0, Template: "note", Version: 1, Data: json.RawMessage(`{"template":"note","version":1,"slots":[{"name":"body","label":"Text","block":"text","value":{"md":"**Goal:** one step.\n\n**Next:** test."}}]}`)},
		{Index: 1, File: &media.FileRef{SHA256: shaA, Name: "rules.md", Type: media.TypeOctetStream}}}}})
	want := `    Attachments:
      - note
        Text
        **Goal:** one step.

        **Next:** test.
      - rules.md (text/markdown)
`
	if !strings.Contains(b.String(), want) || strings.Contains(b.String(), "{") {
		t.Fatalf("got\n%swant\n%s", b.String(), want)
	}
}

// An answer's file is named by its sender; the warning about it is plain text.
func TestTheWarningAboutAnAnswersFilesIsPlainText(t *testing.T) {
	var stderr bytes.Buffer
	a := &App{Stderr: &stderr}
	a.warnResponseSave("r_1", errors.New("download a\x1b[2K.webp: read-only file system"))
	if got := stderr.String(); !strings.Contains(got, "download a\ufffd[2K.webp") || !strings.Contains(got, "`cadenza files r_1`") || strings.ContainsRune(got, 0x1b) {
		t.Fatalf("%q", got)
	}
}
