package account_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// An imported artifact points only to files the export brings, however a row
// writes a reference and wherever in it one stands.
func TestImportKeepsOnlyReferencesToFilesItBrings(t *testing.T) {
	base := exportWithFile(t)
	other := strings.Repeat("ab", 32)
	ref := func(keys string, more ...string) string {
		return `{` + strings.Join(append([]string{keys, `"size":1`, `"type":"text/html"`, `"name":"x.html"`}, more...), ",") + `}`
	}
	missing, picture := ref(`"sha256":"`+other+`"`), `{"sha256":"`+other+`","size":1,"type":"image/webp","name":"p.webp"}`
	view := func(template, block, value string) string {
		return `{"template":"` + template + `","version":1,"slots":[{"name":"page","block":"` + block + `","label":"Page","value":` + value + `}]}`
	}
	for name, edit := range map[string]func(r map[string]any, own string){
		"a key in capitals": func(r map[string]any, _ string) { r["file"] = ref(`"SHA256":"` + other + `"`) },
		"a key in other letters beside the usual one": func(r map[string]any, own string) {
			r["file"] = `{"ſha256":"` + other + `",` + own + `,"size":1,"type":"text/html","name":"a\nb.html"}`
		},
		"a preview": func(r map[string]any, own string) { r["file"] = ref(own, `"Preview_SHA256":"`+other+`"`) },
		"a picture in a filled page": func(r map[string]any, own string) {
			r["file"] = ref(own, `"block":{"name":"week","version":1,"data":{},"pictures":[`+picture+`]}`)
		},
		"a drawing's pictures": func(r map[string]any, own string) {
			r["file"] = ref(own, `"drawing":{"svg":"`+other+`","svg_dark":"`+other+`","PNG":"`+other+`","inside":[`+picture+`],"shapes":1}`)
		},
		"a drawing beside a filled page": func(r map[string]any, own string) {
			r["file"] = ref(own, `"block":{"name":"week","version":1,"data":{}}`, `"drawing":{"inside":[`+picture+`],"shapes":1}`)
		},
		"data whose view calls it text": func(r map[string]any, _ string) {
			r["file"], r["template"], r["version"] = "", "web-page", 1
			r["data"], r["view"] = `{"page":{"file":`+missing+`}}`, view("web-page", "text", `{"md":"x"}`)
		},
		"a view without its template": func(r map[string]any, own string) {
			r["file"], r["template"], r["version"], r["data"] = "", "elsewhere", 1, `{}`
			r["view"] = view("elsewhere", "webpage", `{"file":`+ref(own, `"block":{"name":"week","version":1,"data":{},"pictures":[`+picture+`]}`)+`}`)
		},
		"the second of two equal files": func(r map[string]any, own string) {
			r["file"], r["template"], r["version"], r["data"] = "", "elsewhere", 1, `{}`
			r["view"] = view("elsewhere", "gallery", `[{"file":`+ref(own)+`},{"file":`+ref(own, `"preview_sha256":"`+other+`"`)+`}]`)
		},
	} {
		t.Run(name, func(t *testing.T) {
			var post string
			file := editJSONL(t, base, "attachments", func(r map[string]any) {
				var f media.FileRef
				must(t, json.Unmarshal([]byte(r["file"].(string)), &f))
				post = r["post_id"].(string)
				edit(r, `"sha256":"`+f.SHA256+`"`)
			})
			e, owner := freshImport(t)
			must(t, importInto(t, e, owner, file))
			got, err := e.Store.Library().GetPost(ctx, owner, post)
			must(t, err)
			for _, a := range got.Attachments {
				file, err := json.Marshal(a.File)
				must(t, err)
				if all := string(file) + string(a.Data) + string(a.View); strings.Contains(all, other) {
					t.Errorf("points to a file the export doesn't bring: %s", all)
				}
			}
		})
	}
}

// A reference can read as one file before the import writes it again and as
// another after: leaving a preview out puts its keys in another order. No
// later step would leave that file out, so such an export is refused.
func TestImportRefusesAReferenceThatReadsAsTwoFiles(t *testing.T) {
	other, preview := strings.Repeat("ab", 32), strings.Repeat("cd", 32)
	file := editJSONL(t, exportWithFile(t), "attachments", func(r map[string]any) {
		var f media.FileRef
		must(t, json.Unmarshal([]byte(r["file"].(string)), &f))
		r["file"] = `{"ſha256":"` + other + `","sha256":"` + f.SHA256 + `","preview_sha256":"` + preview + `","size":1,"type":"text/html","name":"x.html"}`
	})
	e, owner := freshImport(t)
	wantKind(t, importInto(t, e, owner, file), kernel.KindInvalid, "a reference that reads as two files")
}

// The same holds for the files of a comment.
func TestImportKeepsOnlyACommentsFilesItBrings(t *testing.T) {
	src := testkit.New(t)
	owner, _ := src.Owner(t)
	up, err := src.Library.Upload(ctx, owner, library.UploadArtifactInput{Title: "Data",
		Files: []media.FileRef{src.Upload("a.bin", media.TypeOctetStream, []byte("a"))}})
	must(t, err)
	posts, err := src.Store.Library().ListPosts(ctx, owner, up.ArtifactID)
	must(t, err)
	must(t, src.Store.Library().CreateReply(ctx, &library.Reply{ID: "r_1", Owner: owner, ThreadID: up.ArtifactID, PostID: posts[0].ID,
		Kind: "comment", Text: "x", CreatedAt: src.Clock.Now()}))
	var buf bytes.Buffer
	must(t, src.Accounts.Export(ctx, owner, &buf))
	reply := func(files, artifacts string) []byte {
		return editJSONL(t, buf.Bytes(), "replies", func(r map[string]any) { r["files"], r["artifacts"] = files, artifacts })
	}
	other := strings.Repeat("ab", 32)
	e, dest := freshImport(t)
	must(t, importInto(t, e, dest, reply(`[{"SHA256":"`+other+`","size":1,"type":"image/webp","name":"x.webp"}]`, "")))
	view, err := e.Library.ThreadView(ctx, dest, up.ArtifactID)
	must(t, err)
	if len(view.Replies) != 1 || len(view.Replies[0].Files) != 0 {
		t.Fatalf("comments = %+v", view.Replies)
	}

	// Nor does a comment attach more artifacts than one can.
	ids := make([]string, library.MaxReplyArtifacts+1)
	for i := range ids {
		ids[i] = fmt.Sprintf("t_%d", i)
	}
	list := func(n int) string { b, _ := json.Marshal(ids[:n]); return string(b) }
	e, dest = freshImport(t)
	wantKind(t, importInto(t, e, dest, reply("", list(len(ids)))), kernel.KindInvalid, "a comment with 11 artifacts")
	must(t, importInto(t, e, dest, reply("", list(library.MaxReplyArtifacts))))
}
