package usecase_test

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/cadenzafile"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/fileshare"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// tooLarge stands in place of a part that is over a limit.
const tooLarge = "This part is too large to show here."

// attached is what one artifact brings: pictures, then filled templates.
type attached struct {
	pictures int
	views    []string
}

// limit is one limit of what an artifact holds; at makes content that is over
// above it. post is the same as an agent sends it, nil where a post has no
// field for it.
type limit struct {
	name string
	at   func(over int) attached
	post func(over int) []library.AttachmentInput
}

// door is a way content gets into a library or onto a page. It returns what
// is shown of it. refuses says that content over a limit doesn't get in.
type door struct {
	name    string
	refuses func(limit string) bool
	enter   func(t *testing.T, in attached) ([]library.AttachmentView, error)
}

var picture = []byte("pixels")

func refOf(name, kind string, data []byte) media.FileRef {
	sum := sha256.Sum256(data)
	return media.FileRef{Name: name, Type: kind, Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:])}
}

func pictureRef() media.FileRef { return refOf("a.png", media.TypePNG, picture) }

func jsonOf(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func viewOf(name, slots, pages string) string {
	return fmt.Sprintf(`{"template":%q,"version":1,"slots":[%s]%s}`, name, slots, pages)
}

func textSlot(name, label, md string) string {
	return fmt.Sprintf(`{"name":%q,"block":"text","label":%q,"value":{"md":%q}}`, name, label, md)
}

func same(n int, view string) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = view
	}
	return out
}

// pagedPictures has n pictures on two pages.
func pagedPictures(n int) string {
	var slots, names []string
	for i := range n {
		names = append(names, fmt.Sprintf(`"s%d"`, i))
		slots = append(slots, fmt.Sprintf(`{"name":"s%d","block":"image","label":"P","value":{"file":%s}}`, i, jsonOf(pictureRef())))
	}
	return viewOf("t", strings.Join(slots, ","), `,"pages":[{"id":"a","title":"A","slots":[`+names[0]+`]},{"id":"b","title":"B","slots":[`+
		strings.Join(names[1:], ",")+`]}]`)
}

// besideFile is a web page made from a block, with n more bytes beside its file.
func besideFile(n int) string {
	f := pictureRef()
	f.Type, f.Name = media.TypeHTML, "card.html"
	f.Block = &media.BlockUse{Name: "card", Version: 1, Data: json.RawMessage(`{"a":1}`)}
	value := map[string]any{"file": f}
	if n > 0 {
		value["note"] = strings.Repeat("x", n)
	}
	return viewOf("t", `{"name":"x","block":"webpage","label":"X","value":`+jsonOf(value)+`}`, "")
}

func postPictures(n int) (out []library.AttachmentInput) {
	f := pictureRef()
	for range n {
		out = append(out, library.AttachmentInput{File: &f})
	}
	return out
}

func postFilled(n int) (out []library.AttachmentInput) {
	for range n {
		out = append(out, library.AttachmentInput{Template: "progress", Data: json.RawMessage(`{"summary":"beside"}`)})
	}
	return out
}

func postText(value string) []library.AttachmentInput {
	return []library.AttachmentInput{{Template: template.LayoutName, Data: json.RawMessage(`{"$pages":[{"id":"a","title":"A","blocks":[{"block":"text","value":"beside"},` + value + `]}]}`)}}
}

var (
	small  = viewOf("t", textSlot("x", "X", "beside"), "")
	limits = []limit{
		{"files", func(o int) attached { return attached{pictures: library.MaxAttachments + o} },
			func(o int) []library.AttachmentInput { return postPictures(library.MaxAttachments + o) }},
		{"filled templates", func(o int) attached { return attached{views: same(library.MaxAttachments+o, small)} },
			func(o int) []library.AttachmentInput { return postFilled(library.MaxAttachments + o) }},
		{"files and filled templates", func(o int) attached { return attached{pictures: 10, views: same(library.MaxAttachments-10+o, small)} },
			func(o int) []library.AttachmentInput {
				return append(postPictures(10), postFilled(library.MaxAttachments-10+o)...)
			}},
		{"files on pages", func(o int) attached { return attached{views: []string{pagedPictures(template.MaxPagedFiles + o)}} },
			func(o int) []library.AttachmentInput {
				one := fmt.Sprintf(`{"block":"image","value":{"file":%s}}`, jsonOf(pictureRef()))
				return postText(strings.TrimSuffix(strings.Repeat(one+",", template.MaxPagedFiles+o), ","))
			}},
		{"name of a part", func(o int) attached {
			return attached{views: []string{viewOf("t", textSlot(strings.Repeat("n", template.MaxShortChars+o), "", "beside"), "")}}
		}, nil},
		{"name of a template", func(o int) attached {
			return attached{views: []string{viewOf(strings.Repeat("n", template.MaxShortChars+o), textSlot("x", "X", "beside"), "")}}
		}, nil},
		{"label", func(o int) attached {
			return attached{views: []string{viewOf("t", textSlot("x", strings.Repeat("l", template.MaxShortChars+o), "beside"), "")}}
		}, nil},
		{"parts", func(o int) attached {
			return attached{views: []string{viewOf("t", strings.TrimSuffix(strings.Repeat(textSlot("x", "X", "beside")+",", template.MaxSlots+o), ","), "")}}
		}, func(o int) []library.AttachmentInput {
			return postText(strings.TrimSuffix(strings.Repeat(`{"block":"text","value":"x"},`, template.MaxSlots-1+o), ","))
		}},
		{"text", func(o int) attached {
			return attached{views: []string{viewOf("t", textSlot("a", "A", "beside")+","+textSlot("x", "X", strings.Repeat("t", template.MaxTextChars+o)), "")}}
		}, func(o int) []library.AttachmentInput {
			return postText(`{"block":"text","value":"` + strings.Repeat("t", template.MaxTextChars+o) + `"}`)
		}},
		{"data beside a file", func(o int) attached { return attached{views: []string{besideFile(o * template.MaxDataBytes)}} },
			func(o int) []library.AttachmentInput {
				if o == 0 {
					return postText(`{"block":"text","value":"x"}`)
				}
				f := pictureRef()
				return postText(fmt.Sprintf(`{"block":"image","value":{"file":%s,"note":"x"}}`, jsonOf(f)))
			}},
	}
)

func always(string) bool { return true }

// countedAt says that this way in refuses more attachments, and draws a view
// that is over a limit without the part.
func countedAt(name string) bool {
	return name == "files" || name == "filled templates" || name == "files and filled templates"
}

func attachmentViews(in attached) (out []library.AttachmentView) {
	f := pictureRef()
	for range in.pictures {
		out = append(out, library.AttachmentView{File: &f})
	}
	for _, v := range in.views {
		var named struct{ Template string }
		if err := json.Unmarshal([]byte(v), &named); err != nil {
			panic(err)
		}
		out = append(out, library.AttachmentView{Template: named.Template, Version: 1, Data: json.RawMessage(v)})
	}
	for i := range out {
		out[i].Index = i
	}
	return out
}

func hostKey(t *testing.T) (*testkit.Env, *sharingdomain.HostKey) {
	t.Helper()
	e := testkit.New(t)
	ana, _ := e.Public(t)
	e.Upload("a.png", media.TypePNG, picture)
	out, err := e.Sharing.AddHostKey(t.Context(), ana, "Home")
	must(t, err)
	key, err := e.Sharing.AuthenticateHostKey(t.Context(), out.Key)
	must(t, err)
	return e, key
}

func incoming(in ...library.AttachmentView) sharing.IncomingCopy {
	return sharing.IncomingCopy{Audience: sharingdomain.AudiencePublic,
		Content: sharing.CopyContent{Title: "T", Kind: "post", Version: 1, Post: library.PostView{Attachments: in}}}
}

func receive(t *testing.T, in attached) ([]library.AttachmentView, error) {
	e, key := hostKey(t)
	sent, err := e.Sharing.Receive(t.Context(), key, incoming(attachmentViews(in)...))
	return shownCopy(t, e, sent.ID, err)
}

func receiveUpdate(t *testing.T, in attached) ([]library.AttachmentView, error) {
	e, key := hostKey(t)
	sent, err := e.Sharing.Receive(t.Context(), key, incoming(attachmentViews(attached{pictures: 1})...))
	must(t, err)
	_, err = e.Sharing.ReceiveUpdate(t.Context(), key, sent.ID, incoming(attachmentViews(in)...))
	return shownCopy(t, e, sent.ID, err)
}

func shownCopy(t *testing.T, e *testkit.Env, id string, err error) ([]library.AttachmentView, error) {
	t.Helper()
	if err != nil {
		return nil, err
	}
	c, err := e.Store.Sharing().GetCopy(t.Context(), id)
	must(t, err)
	return e.Sharing.Readable(c).Post.Attachments, nil
}

// openFile opens a .cadenza file that somebody else made.
func openFile(t *testing.T, in attached) ([]library.AttachmentView, error) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	contents := map[string][]byte{pictureRef().SHA256: picture}
	a := cadenzafile.Artifact{ID: "t_1", Title: "Plan", Kind: "post", Version: 1}
	for range in.pictures {
		a.Files = append(a.Files, pictureRef())
	}
	for i, v := range in.views {
		raw := []byte(`{"data":{},"view":` + v + `}`)
		ref := refOf("block.json", media.TypeOctetStream, raw)
		contents[ref.SHA256] = raw
		a.Blocks = append(a.Blocks, cadenzafile.Block{Index: in.pictures + i, View: ref})
	}
	a.BlockFiles = template.ViewFiles(json.RawMessage(strings.Join(in.views, "")))
	var file bytes.Buffer
	must(t, cadenzafile.Write(t.Context(), &file, cadenzafile.Manifest{Sender: cadenzafile.Sender{Name: "Alex"}, Artifact: a}, cadenzafile.Content{},
		ed25519.NewKeyFromSeed(bytes.Repeat([]byte{1}, 32)), func(_ context.Context, sha string) (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(contents[sha])), nil
		}))
	out, err := e.FileShare.Open(t.Context(), owner, fileshare.OpenFileInput{File: e.Upload("in.cadenza", media.TypeOctetStream, file.Bytes()), Accept: true})
	if err != nil {
		return nil, err
	}
	return onlyPost(t, e, owner, out.ArtifactID), nil
}

func onlyPost(t *testing.T, e *testkit.Env, owner kernel.OwnerID, id string) []library.AttachmentView {
	t.Helper()
	v, err := e.Library.ThreadView(t.Context(), owner, id)
	must(t, err)
	return v.Posts[0].Attachments
}

// exportWith is an account export whose one artifact has in attached.
func exportWith(t *testing.T, in attached) (file []byte, artifact string) {
	t.Helper()
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	up, err := e.Library.Upload(t.Context(), owner, library.UploadArtifactInput{Title: "Plan", Files: []media.FileRef{e.Upload("a.png", media.TypePNG, picture)}})
	must(t, err)
	var buf bytes.Buffer
	must(t, e.Accounts.Export(t.Context(), owner, &buf))
	atts := attachmentViews(in)
	return rewriteZip(t, buf.Bytes(), func(name string, b []byte) []byte {
		switch name {
		case "tables/attachments.jsonl":
			var row map[string]any
			must(t, json.Unmarshal(bytes.TrimSpace(b), &row))
			var out bytes.Buffer
			for i, a := range atts {
				row["idx"], row["template"], row["version"], row["file"], row["data"], row["view"] = i, a.Template, a.Version, "", "", ""
				if a.File != nil {
					row["file"] = jsonOf(a.File)
				} else {
					row["data"], row["view"] = "{}", string(a.Data)
				}
				out.WriteString(jsonOf(row) + "\n")
			}
			return out.Bytes()
		case "manifest.json":
			var m map[string]any
			must(t, json.Unmarshal(b, &m))
			m["tables"].(map[string]any)["attachments"] = len(atts)
			return []byte(jsonOf(m))
		}
		return b
	}), up.ArtifactID
}

func rewriteZip(t *testing.T, in []byte, edit func(name string, b []byte) []byte) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(in), int64(len(in)))
	must(t, err)
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		rc, err := f.Open()
		must(t, err)
		b, err := io.ReadAll(rc)
		must(t, err)
		must(t, rc.Close())
		w, err := zw.Create(f.Name)
		must(t, err)
		_, err = w.Write(edit(f.Name, b))
		must(t, err)
	}
	must(t, zw.Close())
	return out.Bytes()
}

func importAccount(t *testing.T, in attached) ([]library.AttachmentView, error) {
	file, id := exportWith(t, in)
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	if _, err := e.Accounts.Import(t.Context(), owner, "", bytes.NewReader(file), int64(len(file))); err != nil {
		return nil, err
	}
	return onlyPost(t, e, owner, id), nil
}

var doors = []door{
	{"copy", always, receive},
	{"update of a copy", always, receiveUpdate},
	{"Cadenza file", countedAt, openFile},
	{"account import", func(string) bool { return false }, importAccount},
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// withoutTheRest is a view without the sentence that stands after its last
// part when it had more of them.
func withoutTheRest(view json.RawMessage) json.RawMessage {
	var v template.View
	if json.Unmarshal(view, &v) != nil || len(v.Slots) == 0 || v.Slots[len(v.Slots)-1].Name != "left_out" {
		return view
	}
	v.Slots = v.Slots[:len(v.Slots)-1]
	return json.RawMessage(jsonOf(v))
}

// overLimits says what of the attachments is more than a post here can have.
func overLimits(got []library.AttachmentView) error {
	if len(got) > library.MaxAttachments {
		return fmt.Errorf("%d attachments", len(got))
	}
	for _, a := range got {
		if len([]rune(a.Template)) > template.MaxShortChars {
			return fmt.Errorf("a template name of %d characters", len([]rune(a.Template)))
		}
		if a.File == nil {
			a.Data = withoutTheRest(a.Data)
			if err := template.CheckBounds(a.Data); err != nil {
				return err
			}
		}
	}
	return nil
}

// Every way in holds content to the same limits: at a limit all of it gets
// in, over it none of it does, or only what is within the limits.
func TestEveryWayInHasTheSameLimits(t *testing.T) {
	for _, d := range doors {
		for _, l := range limits {
			t.Run(d.name+"/"+l.name, func(t *testing.T) {
				t.Parallel()
				full := l.at(0)
				got, err := d.enter(t, full)
				if err != nil || len(got) != full.pictures+len(full.views) || strings.Contains(jsonOf(got), tooLarge) {
					t.Fatalf("at the limit: %d attachments, %v, %.300s", len(got), err, jsonOf(got))
				}
				must(t, overLimits(got))
				got, err = d.enter(t, l.at(1))
				if d.refuses(l.name) {
					if !kernel.Is(err, kernel.KindInvalid) {
						t.Errorf("one over the limit: %v", err)
					}
					return
				}
				if err != nil {
					t.Fatalf("one over the limit: %v", err)
				}
				if err := overLimits(got); err != nil {
					t.Errorf("one over the limit got in: %v", err)
				}
			})
		}
	}
}

func TestAPostHasTheSameLimits(t *testing.T) {
	for _, l := range limits {
		if l.post == nil {
			continue // a name an agent sends is one its template has
		}
		t.Run(l.name, func(t *testing.T) {
			t.Parallel()
			e := testkit.New(t)
			_, agent := e.Session(t, e.Machine(t, "vm"), "session-1")
			e.UploadAs(t, agent, "a.png", media.TypePNG, picture)
			for over, ok := range []bool{true, false} {
				_, err := e.Library.Show(t.Context(), agent, library.ShowInput{Title: "Plan", RetryID: kernel.NewID("r"), Attachments: l.post(over)})
				if ok && err != nil || !ok && !kernel.Is(err, kernel.KindInvalid) {
					t.Errorf("%d over the limit: %v", over, err)
				}
			}
		})
	}
}

// A drawing opened from a file has its photos beside its picture and scene.
// Its copy still arrives with all of them, but with no more than those.
func TestACopyOfAnOpenedDrawingKeepsItsPhotos(t *testing.T) {
	e, key := hostKey(t)
	scene := e.Upload("map.excalidraw", media.TypeOctetStream, []byte(`{"type":"excalidraw","elements":[]}`))
	atts := attachmentViews(attached{pictures: 23})
	atts[1].File = &scene
	if _, err := e.Sharing.Receive(t.Context(), key, incoming(atts...)); !kernel.Is(err, kernel.KindInvalid) {
		t.Errorf("one photo too many: %v", err)
	}
	sent, err := e.Sharing.Receive(t.Context(), key, incoming(atts[:22]...))
	got, err := shownCopy(t, e, sent.ID, err)
	if err != nil || len(got) != 22 || got[21].File == nil {
		t.Errorf("%d attachments, %v", len(got), err)
	}
}
