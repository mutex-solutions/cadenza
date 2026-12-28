package fileshare_test

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"slices"
	"strings"
	"testing"

	"golang.org/x/text/unicode/norm"

	"github.com/mutex-solutions/cadenza/internal/cadenzafile"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/fileshare"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

var ctx = context.Background()

// side is one person's server with its file sharing.
type side struct {
	*testkit.Env
	owner kernel.OwnerID
	share *fileshare.Service
}

func newSide(t *testing.T, seed byte) *side {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	svc := fileshare.NewService(fileshare.Deps{Library: e.Library, Files: e.Files, Blobs: e.Blobs, Settings: e.Store.Settings(),
		Clock: e.Clock, Key: ed25519.NewKeyFromSeed(bytes.Repeat([]byte{seed}, 32)), TempDir: t.TempDir()})
	return &side{Env: e, owner: owner, share: svc}
}

// exportPage has a upload a page and exports it as name.
func (s *side) exportPage(t *testing.T, name string) []byte {
	t.Helper()
	page := s.Upload("plan.html", media.TypeHTML, []byte("<p>launch</p>"))
	up, err := s.Library.Upload(ctx, s.owner, library.UploadArtifactInput{Title: "Launch plan", Files: []media.FileRef{page}})
	if err != nil {
		t.Fatal(err)
	}
	out, err := s.share.Export(ctx, s.owner, up.ArtifactID, fileshare.ExportFileInput{SenderName: name})
	if err != nil {
		t.Fatal(err)
	}
	if out.File.Name != "launch-plan.cadenza" || out.URL == "" || (name != "" && out.SenderName != name) || out.Note != fileshare.ExportFileNote {
		t.Fatalf("export: %+v", out)
	}
	b, ok := s.Blobs.Get(out.File.SHA256)
	if !ok {
		t.Fatal("the export is not stored")
	}
	return b
}

func (s *side) open(t *testing.T, file []byte, accept bool) (fileshare.OpenFileOutput, error) {
	t.Helper()
	ref := s.Upload("in.cadenza", media.TypeOctetStream, file)
	return s.share.Open(ctx, s.owner, fileshare.OpenFileInput{File: ref, Accept: accept})
}

// A file from someone new shows who and what first; accepted, it opens as
// a read-only artifact with its files and origin, and later files from the
// same sender open at once.
func TestExportAndOpen(t *testing.T) {
	alex, mai := newSide(t, 1), newSide(t, 2)
	file := alex.exportPage(t, "Alex Le")

	out, err := mai.open(t, file, false)
	want := fileshare.OpenFileOutput{Status: fileshare.OpenFileNeedsOK, Title: "Launch plan", Version: 1, Files: 1,
		Sender: fileshare.FileSender{Name: "Alex Le", Fingerprint: out.Sender.Fingerprint, New: true}}
	if err != nil || out != want {
		t.Fatalf("from someone new: %+v %v", out, err)
	}
	if list, _ := mai.Library.Inbox(ctx, mai.owner, true); len(list.Threads) != 0 {
		t.Fatalf("nothing added before accepting: %+v", list)
	}

	out, err = mai.open(t, file, true)
	if err != nil || out.Status != fileshare.OpenFileOpened || out.ArtifactID == "" {
		t.Fatalf("accepted: %+v %v", out, err)
	}
	mai.checkOpened(t, out)

	again, err := mai.open(t, alex.exportPage(t, ""), false)
	if err != nil || again.Status != fileshare.OpenFileOpened || again.Sender.New || again.Sender.Name != "Alex Le" {
		t.Fatalf("an accepted sender, name kept: %+v %v", again, err)
	}
}

// keptEarlier has each file the server writes on record under an earlier name.
type keptEarlier struct{ fileshare.Files }

func (k keptEarlier) Adopt(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef) error {
	first := slices.Clone(refs)
	for i := range first {
		first[i].Name = "earlier.cadenza"
	}
	if err := k.Files.Adopt(ctx, owner, first); err != nil {
		return err
	}
	return k.Files.Adopt(ctx, owner, refs)
}

// The link to an export downloads under the export's name, and a sender name
// kept from before is written on one line of plain text.
func TestExportNamesTheFileAndItsSender(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	share := fileshare.NewService(fileshare.Deps{Library: e.Library, Files: keptEarlier{e.Files},
		Blobs: e.Blobs, Settings: e.Store.Settings(), Clock: e.Clock, Key: ed25519.NewKeyFromSeed(make([]byte, 32)), TempDir: t.TempDir()})
	if err := e.Store.Settings().SetSetting(ctx, "file_sender_name:"+string(owner), "Alex\u202e\nLe"); err != nil {
		t.Fatal(err)
	}
	up, err := e.Library.Upload(ctx, owner, library.UploadArtifactInput{Title: "Launch plan", Files: []media.FileRef{e.Upload("plan.html", media.TypeHTML, []byte("<p>launch</p>"))}})
	if err != nil {
		t.Fatal(err)
	}
	out, err := share.Export(ctx, owner, up.ArtifactID, fileshare.ExportFileInput{})
	if err != nil || !strings.HasSuffix(out.URL, "/launch-plan.cadenza") || out.SenderName != "Alex Le" {
		t.Fatalf("export: %+v %v", out, err)
	}
}

// Your own file opens without asking.
func TestOwnFileOpens(t *testing.T) {
	alex := newSide(t, 1)
	out, err := alex.open(t, alex.exportPage(t, "Alex"), false)
	if err != nil || out.Status != fileshare.OpenFileOpened || out.Sender.New {
		t.Fatalf("%+v %v", out, err)
	}
}

func TestRefusals(t *testing.T) {
	alex, mai := newSide(t, 1), newSide(t, 2)
	file := alex.exportPage(t, "Alex Le")
	bad := retitle(t, file)
	if _, err := mai.open(t, bad, true); err == nil || !strings.Contains(err.Error(), "not a valid Cadenza file") {
		t.Fatalf("tampered: %v", err)
	}
	if _, err := alex.share.Export(ctx, alex.owner, "t_missing", fileshare.ExportFileInput{}); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("missing artifact: %v", err)
	}
	if _, err := alex.share.Export(ctx, alex.owner, "t_x", fileshare.ExportFileInput{SenderName: "bad\nname"}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("control characters in the name: %v", err)
	}
	if _, err := alex.share.Export(ctx, alex.owner, "t_x", fileshare.ExportFileInput{SenderName: "bad\u202ename"}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("a direction mark in the name: %v", err)
	}
	ghost := media.FileRef{SHA256: strings.Repeat("a", 64), Size: 10, Type: media.TypeOctetStream, Name: "x.cadenza"}
	if _, err := mai.share.Open(ctx, mai.owner, fileshare.OpenFileInput{File: ghost}); err == nil {
		t.Fatal("opened a file that was never uploaded")
	}
}

// A .cadenza file that carries a file named like a secrets file is refused
// before the owner is asked about its sender, and none of it is stored.
func TestOpenRefusesSecretFileNames(t *testing.T) {
	mai := newSide(t, 2)
	data := []byte("KEY=1")
	sum := sha256.Sum256(data)
	inner := media.FileRef{SHA256: hex.EncodeToString(sum[:]), Size: int64(len(data)), Type: media.TypeHTML, Name: ".env"}
	m := cadenzafile.Manifest{Artifact: cadenzafile.Artifact{ID: "t_1", Title: "Launch plan", Kind: "upload", Version: 1,
		Files: []media.FileRef{inner}}, Sender: cadenzafile.Sender{Name: "Alex Le"}}
	var file bytes.Buffer
	err := cadenzafile.Write(ctx, &file, m, cadenzafile.Content{}, ed25519.NewKeyFromSeed(bytes.Repeat([]byte{1}, 32)),
		func(context.Context, string) (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(data)), nil })
	if err != nil {
		t.Fatal(err)
	}
	for _, accept := range []bool{false, true} {
		_, err := mai.open(t, file.Bytes(), accept)
		if !kernel.Is(err, kernel.KindInvalid) || !strings.Contains(err.Error(), "looks like a secrets file") {
			t.Fatalf("accept %v: not refused: %v", accept, err)
		}
	}
	if _, ok := mai.Blobs.Get(inner.SHA256); ok {
		t.Fatal("the secrets file's bytes were stored")
	}
	if list, _ := mai.Library.Inbox(ctx, mai.owner, true); len(list.Threads) != 0 {
		t.Fatalf("a refused file made an artifact: %+v", list)
	}
}

// retitle changes the title in a file's manifest, keeping its signature.
func retitle(t *testing.T, file []byte) []byte {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(file), int64(len(file)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for _, e := range z.File {
		rc, _ := e.Open()
		data, _ := io.ReadAll(rc)
		if e.Name == "manifest.json" {
			data = bytes.Replace(data, []byte("Launch plan"), []byte("Lunch plan!"), 1)
		}
		fw, _ := w.Create(e.Name)
		_, _ = fw.Write(data)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// The console writes an export to a file and opens one from a path.
func TestConsole(t *testing.T) {
	alex, mai := newSide(t, 1), newSide(t, 2)
	page := alex.Upload("plan.html", media.TypeHTML, []byte("<p>launch</p>"))
	up, err := alex.Library.Upload(ctx, alex.owner, library.UploadArtifactInput{Title: "Launch plan", Files: []media.FileRef{page}})
	if err != nil {
		t.Fatal(err)
	}
	path := t.TempDir() + "/launch.cadenza"
	f, _ := os.Create(path)
	if _, err := alex.share.ExportTo(ctx, alex.owner, up.ArtifactID, fileshare.ExportFileInput{SenderName: "Alex"}, f); err != nil {
		t.Fatal(err)
	}
	f.Close()
	out, err := mai.share.OpenPath(ctx, mai.owner, path, fileshare.OpenFileInput{})
	if err != nil || out.Status != fileshare.OpenFileNeedsOK {
		t.Fatalf("%+v %v", out, err)
	}
	if out, err = mai.share.OpenPath(ctx, mai.owner, path, fileshare.OpenFileInput{Accept: true}); err != nil || out.Status != fileshare.OpenFileOpened {
		t.Fatalf("%+v %v", out, err)
	}
	if _, err := mai.share.OpenPath(ctx, mai.owner, path+".missing", fileshare.OpenFileInput{Accept: true}); err == nil {
		t.Fatal("opened a missing path")
	}
}

// checkOpened checks the artifact a file opened as: its title, its file's
// bytes and its origin.
func (s *side) checkOpened(t *testing.T, out fileshare.OpenFileOutput) {
	t.Helper()
	v, err := s.Library.ThreadView(ctx, s.owner, out.ArtifactID)
	if err != nil {
		t.Fatal(err)
	}
	if v.Thread.Title != "Launch plan" || len(v.Posts) != 1 || len(v.Posts[0].Attachments) != 1 {
		t.Fatalf("opened: %+v", v)
	}
	if got, _ := s.Blobs.Get(v.Posts[0].Attachments[0].File.SHA256); string(got) != "<p>launch</p>" {
		t.Fatalf("the page's bytes: %q", got)
	}
	o, err := s.share.Origin(ctx, s.owner, out.ArtifactID)
	if err != nil || o == nil || o.Sender != "Alex Le" || o.Fingerprint != out.Sender.Fingerprint || o.Version != 1 {
		t.Fatalf("origin: %+v %v", o, err)
	}
	if o, err := s.share.Origin(ctx, s.owner, "t_other"); o != nil || err != nil {
		t.Fatalf("no origin: %+v %v", o, err)
	}
}

// An export is named after its title in any language: letters keep their
// accents, whatever form they were typed in, and a cut never splits one.
func TestExportIsNamedInEveryLanguage(t *testing.T) {
	alex := newSide(t, 1)
	page := alex.Upload("plan.html", media.TypeHTML, []byte("<p>launch</p>"))
	for title, want := range map[string]string{
		"Launch plan, Q1!":                  "launch-plan-q1",
		"Kế hoạch thanh toán":               "kế-hoạch-thanh-toán",
		norm.NFD.String("Kế hoạch / Đợt 2"): "kế-hoạch-đợt-2",
		"แผนการชำระเงิน":                    "แผนการชำระเงิน",
		"支付计划：第2版":                          "支付计划-第2版",
		"План ΟΔΟΣ İzmir":                   "план-οδοσ-izmir",
		strings.Repeat("支", 60):             strings.Repeat("支", 40),
		strings.Repeat("a", 39) + "ที่ x":   strings.Repeat("a", 39),
		strings.Repeat("a", 39) + " plan":   strings.Repeat("a", 39),
		"../../ 🎼 !":                        "artifact",
	} {
		up, err := alex.Library.Upload(ctx, alex.owner, library.UploadArtifactInput{Title: title, Files: []media.FileRef{page}})
		if err != nil {
			t.Fatal(err)
		}
		out, err := alex.share.Export(ctx, alex.owner, up.ArtifactID, fileshare.ExportFileInput{SenderName: "Alex Le"})
		if err != nil {
			t.Fatal(err)
		}
		if out.File.Name != want+".cadenza" || media.ValidName(out.File.Name) != nil {
			t.Errorf("%q is saved as %q, want %q", title, out.File.Name, want+".cadenza")
		}
	}
}

func TestDrawingExportOpensAsPictureAndFile(t *testing.T) {
	s := newSide(t, 1)
	put := func(name, typ, data string) media.FileRef { return s.Upload(name, typ, []byte(data)) }
	in := library.DrawingInput{File: put("map.excalidraw", media.TypeOctetStream, `{"type":"excalidraw","elements":[]}`), PNG: put("map.png", media.TypePNG, "png"), SVG: put("map.svg", media.TypeOctetStream, "<svg/>"), SVGDark: put("dark.svg", media.TypeOctetStream, "<svg><g/></svg>"), Box: []float64{0, 0, 10, 10}}
	v, err := s.Library.NewDrawing(ctx, s.owner, library.UploadArtifactInput{Title: "Plan"}, in)
	if err != nil {
		t.Fatal(err)
	}
	out, err := s.share.Export(ctx, s.owner, v.ArtifactID, fileshare.ExportFileInput{SenderName: "Alex"})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := s.Blobs.Get(out.File.SHA256)
	opened, err := newSide(t, 2).open(t, data, true)
	if err != nil || opened.Files != 2 {
		t.Fatalf("open drawing: %v (%d files)", err, opened.Files)
	}
}

func TestComposedSenderName(t *testing.T) {
	s := newSide(t, 1)
	up, err := s.Library.Upload(ctx, s.owner, library.UploadArtifactInput{Title: "Test", Files: []media.FileRef{s.Upload("plan.html", media.TypeHTML, []byte("<p>test</p>"))}})
	if err != nil {
		t.Fatal(err)
	}
	name := strings.Repeat("ế", fileshare.MaxSenderName)
	out, err := s.share.Export(ctx, s.owner, up.ArtifactID, fileshare.ExportFileInput{SenderName: norm.NFD.String(name)})
	if err != nil || out.SenderName != name {
		t.Fatalf("sender name: %q %v", out.SenderName, err)
	}
}

// An export packs only files on record for its owner: bytes the server keeps
// for somebody else stay out, whatever an artifact's stored rows name.
func TestExportPacksOnlyTheOwnersFiles(t *testing.T) {
	s := sharedServer(t)
	other, _ := s.Member(t, "bob@example.com", "member")
	theirs := uploadAs(t, s, other, "theirs.html", media.TypeHTML, []byte("<p>theirs</p>"))
	now := s.Clock.Now()
	a, err := library.NewOwnerArtifact(s.owner, "upload", "Plan", now)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Store.Library().CreateThread(ctx, a); err != nil {
		t.Fatal(err)
	}
	if err := s.Store.Library().CreatePost(ctx, &library.Post{ID: "p_1", Owner: s.owner, ThreadID: a.ID, Seq: 1, Title: "Plan", CreatedAt: now,
		Attachments: []library.Attachment{{File: &theirs}}}); err != nil {
		t.Fatal(err)
	}
	if out, err := s.share.Export(ctx, s.owner, a.ID, fileshare.ExportFileInput{SenderName: "Alex Le"}); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("exported %+v, %v", out, err)
	}
}
