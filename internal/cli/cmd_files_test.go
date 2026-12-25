package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

const filesCall = "GET /api/v1/replies/r_1/files"

func serve(content string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, content) }
}

// Old servers send no line about files, so the CLI says it itself; a new
// server's line is not said twice.
func TestFilesComeWithTheLineAlsoFromAnOldServer(t *testing.T) {
	for _, said := range []string{"", media.FilesStep(1)} {
		f := newFakeAPI(t)
		f.handle("GET /photo", serve("photo"))
		f.answer(ackCall, struct{}{})
		file := []spec.ResponseFile{{FileRef: media.FileRef{Name: "photo.webp"}, URL: f.srv.URL + "/photo"}}
		answer := &spec.Response{ID: "r_1", Kind: spec.ReplyAnswer, Text: "yes", Files: file}
		f.answer("GET /api/v1/questions/q_1/wait", spec.WaitOutput{QuestionID: "q_1", Status: spec.QuestionAnswered, Answer: answer, NextStep: said})
		post := allClosed(answered("1", file...))
		post.NextStep = said
		f.polls(post)
		f.answer("GET /api/v1/responses", spec.ResponsesOutput{NextStep: strings.TrimSpace("Carry on. " + said), Items: []spec.Response{*answer}, Cursor: 1})
		for _, args := range [][]string{{"wait", "q_1"}, {"wait", "p_1"}, {"inbox"}} {
			res := f.run("", args...)
			if n := strings.Count(res.out.String(), media.FilesStep(1)); res.code != 0 || n != 1 {
				t.Errorf("%v, the server said %q: %d times in %s %s", args, said, n, res.out.String(), res.errOut.String())
			}
		}
	}
}

func TestAnAnswerWithoutFilesHasNoLine(t *testing.T) {
	f := newFakeAPI(t)
	f.answer(ackCall, struct{}{})
	f.answer("GET /api/v1/questions/q_1/wait", spec.WaitOutput{QuestionID: "q_1", Status: spec.QuestionAnswered, Answer: &spec.Response{ID: "r_1", Text: "yes"}})
	if res := f.run("", "wait", "q_1"); res.code != 0 || strings.Contains(res.out.String(), "next_step") {
		t.Errorf("exit %d: %s", res.code, res.out.String())
	}
}

// `cadenza files` saves a reply's files where wait does and prints the paths.
func TestFilesSavesAReplysFilesAgain(t *testing.T) {
	f := newFakeAPI(t)
	f.handle("GET /photo", serve("photo"))
	f.answer(filesCall, spec.ReplyFiles{ReplyID: "r_1", NextStep: media.FilesStep(1),
		Files: []spec.ResponseFile{{FileRef: media.FileRef{Name: "photo.webp"}, URL: f.srv.URL + "/photo"}}})
	res := f.run("", "files", "r_1")
	var out spec.ReplyFiles
	if err := json.Unmarshal(res.out.Bytes(), &out); err != nil || res.code != 0 || len(out.Files) != 1 || out.Files[0].URL != "" || out.NextStep != media.FilesStep(1) {
		t.Fatalf("exit %d %v: %s %s", res.code, err, res.out.String(), res.errOut.String())
	}
	if want := filepath.Join(".cadenza", "responses", "r_1", "photo.webp"); out.Files[0].Path != want {
		t.Errorf("saved at %s, want %s", out.Files[0].Path, want)
	}
	if b, err := os.ReadFile(filepath.Join(res.cwd, out.Files[0].Path)); err != nil || string(b) != "photo" {
		t.Errorf("%q %v", b, err)
	}
}

func TestFilesSaysWhatWentWrong(t *testing.T) {
	f := newFakeAPI(t)
	if res := f.run("", "files"); res.code != spec.ExitError || !strings.Contains(res.errOut.String(), "one reply id") {
		t.Errorf("without an id: exit %d %s", res.code, res.errOut.String())
	}
	f.answer("GET /api/v1/version", spec.Version{Server: "0.3.7", API: 1})
	if res := f.run("", "files", "r_1"); res.code != spec.ExitError || !strings.Contains(res.errOut.String(), "too old") {
		t.Errorf("an old server: exit %d %s", res.code, res.errOut.String())
	}
	f.answer("GET /api/v1/version", spec.Version{Server: "0.3.8", API: 1, Features: spec.ServerFeatures()})
	if res := f.run("", "files", "r_1"); res.code != spec.ExitNotFound || strings.Contains(res.errOut.String(), "too old") {
		t.Errorf("no such reply: exit %d %s", res.code, res.errOut.String())
	}
	f.answer(filesCall, spec.ReplyFiles{ReplyID: "r_1", Files: []spec.ResponseFile{{FileRef: media.FileRef{Name: "photo.webp"}, URL: f.srv.URL + "/gone"}}})
	if res := f.run("", "files", "r_1"); res.code != spec.ExitUnreachable {
		t.Errorf("storage that doesn't answer: exit %d %s", res.code, res.errOut.String())
	}
}

// The local MCP server reads a picture from where it was saved.
func TestTheLocalMCPServerShowsSavedPictures(t *testing.T) {
	h := newCLIHarness(t)
	f := newFakeAPI(t)
	h.pair(f.srv.URL)
	var raw bytes.Buffer
	if err := png.Encode(&raw, image.NewGray(image.Rect(0, 0, 3136, 100))); err != nil {
		t.Fatal(err)
	}
	f.handle("GET /photo", serve(raw.String()))
	f.answer(filesCall, spec.ReplyFiles{ReplyID: "r_1", Files: []spec.ResponseFile{{FileRef: media.FileRef{Name: "p.png", Type: media.TypePNG}, URL: f.srv.URL + "/photo"}}})
	b, ctx := h.mcpBackend(), context.Background()
	out, err := b.Files(ctx, "r_1")
	if err != nil {
		t.Fatal(err)
	}
	data, typ, err := b.Picture(ctx, out.(spec.ReplyFiles).Files[0])
	if err != nil || typ != "image/jpeg" {
		t.Fatalf("%s %v", typ, err)
	}
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(data)); err != nil || cfg.Width != 1568 || cfg.Height != 50 {
		t.Errorf("%+v %v", cfg, err)
	}
	if _, _, err := b.Picture(ctx, spec.ResponseFile{}); !kernel.Is(err, kernel.KindNotFound) {
		t.Errorf("one that was not saved: %v", err)
	}
}
