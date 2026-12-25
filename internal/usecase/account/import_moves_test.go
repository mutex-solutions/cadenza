// What an export brings beside its rows: files stored several at a time,
// questions drawn as they were asked, and where an artifact came from.

package account_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// pairedBlobs lets a file be written only while another one is.
type pairedBlobs struct {
	account.Blobs
	meet chan struct{}
	fail bool
}

func (p pairedBlobs) WriteBlob(ctx context.Context, sha string, size int64, r io.Reader) error {
	select {
	case p.meet <- struct{}{}:
	case <-p.meet:
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(10 * time.Second):
		return errors.New("no other file was being stored")
	}
	if err := p.Blobs.WriteBlob(ctx, sha, size, r); err != nil || !p.fail {
		return err
	}
	return errors.New("storage is full")
}

func importThrough(t *testing.T, archive []byte, fail bool) (*testkit.Env, error) {
	t.Helper()
	dst := testkit.New(t)
	owner, _ := dst.Owner(t)
	svc := account.NewService(account.Deps{Store: dst.Store.Account(), Settings: dst.Store.Settings(), Archive: dst.Store.Archive(),
		Blobs: pairedBlobs{dst.Blobs, make(chan struct{}), fail}, Sweeper: files.NewDropper(dst.Store.Files(), dst.Blobs),
		Renderer: testkit.Markdown{}, Clock: dst.Clock})
	must(t, svc.Load(ctx))
	_, err := svc.Import(ctx, owner, "", bytes.NewReader(archive), int64(len(archive)))
	return dst, err
}

// An import stores several files at once; when that fails, every file it
// began is removed again.
func TestImportStoresFilesSideBySide(t *testing.T) {
	archive := exportWithFiles(t, 4)
	_, err := importThrough(t, archive, false)
	must(t, err)

	dst, err := importThrough(t, archive, true)
	if err == nil {
		t.Fatal("an import whose files were not stored went through")
	}
	for i := range 4 {
		sum := sha256.Sum256(fmt.Appendf(nil, "file %d", i))
		if _, ok := dst.Blobs.Get(hex.EncodeToString(sum[:])); ok {
			t.Errorf("file %d stayed behind", i)
		}
	}
}

// questionMoved asks a question, moves the account and returns the question as
// it was and as it arrived. edit changes its row in the export.
func questionMoved(t *testing.T, in library.AskInput, edit func(map[string]any)) (before, after library.Question) {
	t.Helper()
	src := testkit.New(t)
	owner, _ := src.Owner(t)
	_, actor := src.Session(t, src.Machine(t, "vm0"), "s1")
	show, err := src.Library.Show(ctx, actor, library.ShowInput{Title: "Report", Summary: "Hello", RetryID: "r1",
		Attachments: []library.AttachmentInput{{Template: "bug-fix", Data: json.RawMessage(`{"symptom":"x","cause":"y"}`)}}})
	must(t, err)
	in.PostID, in.RetryID = show.PostID, "q1"
	asked, err := src.Library.Ask(ctx, actor, in)
	must(t, err)
	var buf bytes.Buffer
	must(t, src.Accounts.Export(ctx, owner, &buf))
	dst := testkit.New(t)
	dest, _ := dst.Owner(t)
	must(t, importInto(t, dst, dest, editJSONL(t, buf.Bytes(), "questions", edit)))
	was, err := src.Store.Library().GetQuestion(ctx, owner, asked.QuestionID)
	must(t, err)
	is, err := dst.Store.Library().GetQuestion(ctx, dest, asked.QuestionID)
	must(t, err)
	return *was, *is
}

// The reasons under a question are drawn on their own after an import too, so
// a code block left open in the question or a reason doesn't take them in.
func TestImportDrawsAQuestionsReasonsApart(t *testing.T) {
	was, is := questionMoved(t, library.AskInput{Text: "Run this?\n\n```\nmake", Why: "It is **quick**\n\n```\nx", IfYes: "I run it", IfNo: "I wait"},
		func(r map[string]any) { r["text_html"] = "" })
	md := testkit.Markdown{}
	if want := md.Render("**If no:** I wait"); !strings.HasSuffix(was.TextHTML, want) {
		t.Fatalf("asked as %q", was.TextHTML)
	}
	if is.TextHTML != was.TextHTML {
		t.Fatalf("after the import:\n got %q\nwant %q", is.TextHTML, was.TextHTML)
	}
}

// A question or reason that only quotes a reason's label, in a code block, is
// drawn after an import as it was asked.
func TestImportLeavesAQuotedReasonWhole(t *testing.T) {
	const quote = "Use this text?\n\n```\nIntro\n\n**Why:** it is short\n\n**If no:** I wait\n```"
	for name, in := range map[string]library.AskInput{
		"no reasons": {Text: quote},
		"one reason": {Text: quote, IfYes: "I use it"},
		"in reasons": {Text: "Go?", Why: quote, IfNo: quote},
	} {
		t.Run(name, func(t *testing.T) {
			was, is := questionMoved(t, in, func(map[string]any) {})
			if is.TextHTML != was.TextHTML {
				t.Fatalf("after the import:\n got %q\nwant %q", is.TextHTML, was.TextHTML)
			}
		})
	}
}

// Reasons an export places where the text has none leave the question whole.
func TestImportDrawsAQuestionWithWrongReasonsWhole(t *testing.T) {
	want := testkit.Markdown{}.Render("Run this?\n\n**Why:** It is quick")
	for _, at := range [][]int{{-1}, {1}, {2}, {12}, {0, 11}, {11, 11}, {11, 5}, {math.MaxInt}, {math.MinInt}} {
		_, is := questionMoved(t, library.AskInput{Text: "Run this?", Why: "It is quick"}, func(r map[string]any) {
			b, err := json.Marshal(map[string]any{"reasons_at": at})
			must(t, err)
			r["details"] = string(b)
		})
		if is.TextHTML != want {
			t.Errorf("reasons at %v: got %q, want %q", at, is.TextHTML, want)
		}
	}
}

// A question's proposal and recommendation are drawn again from their text.
func TestImportDrawsAProposalFromItsText(t *testing.T) {
	const other = "<style>body{display:none}</style>"
	for name, in := range map[string]library.AskInput{
		"proposal":       {Text: "Rename the step?", Proposal: "Call it **Pay**"},
		"recommendation": {Text: "Which **one**?", Choices: []string{"A", "B"}, Recommend: "A", Reason: "It is shorter"},
	} {
		t.Run(name, func(t *testing.T) {
			was, is := questionMoved(t, in, func(r map[string]any) {
				var d map[string]any
				must(t, json.Unmarshal([]byte(r["details"].(string)), &d))
				d["ask_html"], d["proposal_html"] = other, other
				b, err := json.Marshal(d)
				must(t, err)
				r["details"], r["text_html"] = string(b), other
			})
			if was.Detail.AskHTML == "" || is.Detail != was.Detail || is.TextHTML != was.TextHTML {
				t.Fatalf("after the import:\n got %+v %q\nwant %+v %q", is.Detail, is.TextHTML, was.Detail, was.TextHTML)
			}
		})
	}
}

// An artifact opened from a file still says so after a move; what an export
// says about it is held to what opening a file stores.
func TestImportKeepsWhereAnArtifactCameFrom(t *testing.T) {
	src := testkit.New(t)
	owner, _ := src.Owner(t)
	up, err := src.Library.Upload(ctx, owner, library.UploadArtifactInput{Title: "Data",
		Files: []media.FileRef{src.Upload("a.bin", media.TypeOctetStream, []byte("a"))}})
	must(t, err)
	origin := library.FileOrigin{Sender: "Alex Le", Fingerprint: "ab-cd", Title: "Plan", Version: 2, OpenedAt: 5,
		Source: "https://cadenza.example.com", ArtifactID: "t_there"}
	b, err := json.Marshal(origin)
	must(t, err)
	must(t, src.Store.Settings().SetSetting(ctx, "file_origin:"+string(owner)+":"+up.ArtifactID, string(b)))
	var buf bytes.Buffer
	must(t, src.Accounts.Export(ctx, owner, &buf))

	moved := func(edit func(*library.FileOrigin)) (library.FileOrigin, error) {
		o := origin
		edit(&o)
		b, err := json.Marshal(o)
		must(t, err)
		dst := testkit.New(t)
		dest, _ := dst.Owner(t)
		if err := importInto(t, dst, dest, editJSONL(t, buf.Bytes(), account.OriginsTable, func(r map[string]any) { r["origin"] = string(b) })); err != nil {
			return library.FileOrigin{}, err
		}
		kept, err := dst.Store.Settings().GetSetting(ctx, "file_origin:"+string(dest)+":"+up.ArtifactID)
		must(t, err)
		var got library.FileOrigin
		must(t, json.Unmarshal([]byte(kept), &got))
		return got, nil
	}
	if got, err := moved(func(*library.FileOrigin) {}); err != nil || got != origin {
		t.Fatalf("moved as %+v, %v", got, err)
	}
	if got, err := moved(func(o *library.FileOrigin) { o.Sender = "Alex\u202e\nLe" }); err != nil || got.Sender != "Alex Le" {
		t.Fatalf("the sender's name moved as %q, %v", got.Sender, err)
	}
	// A link that can't be one is left out; the account moves, and the artifact
	// still says who it came from.
	unlinked := origin
	unlinked.Source, unlinked.ArtifactID = "", ""
	for name, edit := range map[string]func(*library.FileOrigin){
		"a script":  func(o *library.FileOrigin) { o.Source = "javascript:alert(1)" },
		"a user":    func(o *library.FileOrigin) { o.Source = "https://a:b@example.com" },
		"a long id": func(o *library.FileOrigin) { o.ArtifactID = strings.Repeat("t", 301) },
		"no source": func(o *library.FileOrigin) { o.Source = "" },
		"too long":  func(o *library.FileOrigin) { o.Source = "https://" + strings.Repeat("a", 300) },
	} {
		if got, err := moved(edit); err != nil || got != unlinked {
			t.Errorf("%s: moved as %+v, %v", name, got, err)
		}
	}
	long := strings.Repeat("ế", 301)
	got, err := moved(func(o *library.FileOrigin) { o.Sender, o.Title, o.Fingerprint = long, long, long })
	if cut := strings.Repeat("ế", 300); err != nil || got.Sender != cut || got.Title != cut || got.Fingerprint != cut {
		t.Errorf("long names moved as %+v, %v", got, err)
	}
}
