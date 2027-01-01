package fileshare_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"strconv"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/cadenzafile"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/fileshare"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// parcel is a .cadenza file made by hand.
type parcel struct {
	t     *testing.T
	m     cadenzafile.Manifest
	body  string
	bytes map[string][]byte
}

func newParcel(t *testing.T) *parcel {
	return &parcel{t: t, bytes: map[string][]byte{}, m: cadenzafile.Manifest{Sender: cadenzafile.Sender{Name: "Alex Le"},
		Artifact: cadenzafile.Artifact{ID: "t_1", Title: "Launch plan", Kind: "upload", Version: 1}}}
}

func (p *parcel) ref(name, typ, data string) media.FileRef {
	sum := sha256.Sum256([]byte(data))
	ref := media.FileRef{SHA256: hex.EncodeToString(sum[:]), Size: int64(len(data)), Type: typ, Name: name}
	p.bytes[ref.SHA256] = []byte(data)
	return ref
}

func (p *parcel) add(name, typ, data string) media.FileRef {
	ref := p.ref(name, typ, data)
	p.m.Artifact.Files = append(p.m.Artifact.Files, ref)
	return ref
}

// block adds a filled template with these bytes.
func (p *parcel) block(data string) {
	p.m.Artifact.Blocks = append(p.m.Artifact.Blocks, cadenzafile.Block{Index: len(p.m.Artifact.Files), View: p.ref("block.json", media.TypeOctetStream, data)})
}

func (p *parcel) file() []byte {
	p.t.Helper()
	var out bytes.Buffer
	err := cadenzafile.Write(ctx, &out, p.m, cadenzafile.Content{Body: p.body}, ed25519.NewKeyFromSeed(bytes.Repeat([]byte{1}, 32)),
		func(_ context.Context, sha string) (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(p.bytes[sha])), nil
		})
	if err != nil {
		p.t.Fatal(err)
	}
	return out.Bytes()
}

func used(t *testing.T, s *side, who kernel.OwnerID) int64 {
	t.Helper()
	u, err := s.Accounts.Usage(ctx, who)
	if err != nil {
		t.Fatal(err)
	}
	return u.Bytes
}

// A .cadenza file that can't become an artifact leaves nothing behind: the
// person would have nothing to delete to get the room back.
func TestARefusedFileStoresNothing(t *testing.T) {
	for name, spoil := range map[string]func(p *parcel){
		"a template's file named like a secret": func(p *parcel) {
			p.m.Artifact.BlockFiles = append(p.m.Artifact.BlockFiles, p.ref(".env", media.TypeOctetStream, "KEY=1"))
		},
		"a long title":    func(p *parcel) { p.m.Artifact.Title = strings.Repeat("a", library.MaxTitle+1) },
		"a long text":     func(p *parcel) { p.body = strings.Repeat("a", library.MaxCanvasBody+1) },
		"an odd language": func(p *parcel) { p.m.Artifact.Lang = "not a language" },
		"too many files": func(p *parcel) {
			for i := range library.MaxAttachments {
				p.add(strconv.Itoa(i)+".pdf", media.TypePDF, "%PDF-"+strconv.Itoa(i))
			}
		},
		"an unreadable template": func(p *parcel) { p.block("{") },
		"an empty template":      func(p *parcel) { p.block(`{"template":"note","data":{},"view":{}}`) },
		"a template's picture that is not in it": func(p *parcel) {
			gone := newParcel(t).ref("gone.webp", media.TypeWebP, "gone")
			view, _ := json.Marshal(map[string]any{"template": "x", "version": 1, "slots": []any{
				map[string]any{"name": "shot", "block": "image", "value": map[string]any{"file": gone}}}})
			p.block(`{"template":"x","data":{},"view":` + string(view) + `}`)
		},
		"a drawing that is none": func(p *parcel) {
			p.m.Artifact.Kind = "drawing"
			p.add("map.excalidraw", media.TypeOctetStream, "{")
		},
		"a damaged file": func(p *parcel) {
			p.bytes[p.add("z.pdf", media.TypePDF, "%PDF-whole").SHA256] = []byte("%PDF-other")
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := sharedServer(t)
			p := newParcel(t)
			first := p.add("plan.png", media.TypePNG, "a large picture")
			spoil(p)
			ref := s.Upload("in.cadenza", media.TypeOctetStream, p.file())
			if err := s.Files.Confirm(ctx, s.owner, []media.FileRef{ref}); err != nil {
				t.Fatal(err)
			}
			before := used(t, s, s.owner)
			if out, err := s.share.Open(ctx, s.owner, fileshare.OpenFileInput{File: ref, Accept: true}); !kernel.Is(err, kernel.KindInvalid) {
				t.Fatalf("not refused: %+v %v", out, err)
			}
			if after := used(t, s, s.owner); after != before {
				t.Errorf("refused, it still takes %d bytes", after-before)
			}
			for sha := range p.bytes {
				if _, ok := s.Blobs.Get(sha); ok {
					t.Errorf("a file of it is stored (the first one: %v)", sha == first.SHA256)
				}
			}
		})
	}
}

// Files a .cadenza file lists for its templates but no template shows stay out:
// nothing would show them, and nothing could delete them.
func TestAFileNoTemplateShowsIsNotStored(t *testing.T) {
	s := sharedServer(t)
	p := newParcel(t)
	shown := p.add("plan.pdf", media.TypePDF, "%PDF-plan")
	extra := p.ref("extra.bin", media.TypeOctetStream, "nobody sees this")
	p.m.Artifact.BlockFiles = []media.FileRef{extra}
	out, err := s.open(t, p.file(), true)
	if err != nil || out.Status != fileshare.OpenFileOpened {
		t.Fatalf("open: %+v %v", out, err)
	}
	if _, ok := s.Blobs.Get(shown.SHA256); !ok {
		t.Error("the artifact's file is not stored")
	}
	if _, ok := s.Blobs.Get(extra.SHA256); ok {
		t.Error("a file nothing shows is stored")
	}
}

// during runs once while the first file is written.
type during struct {
	fileshare.Blobs
	run func()
}

func (d *during) WriteBlob(ctx context.Context, sha string, size int64, r io.Reader) error {
	if run := d.run; run != nil {
		d.run = nil
		run()
	}
	return d.Blobs.WriteBlob(ctx, sha, size, r)
}

// storesAtOnce is a server where something else can happen while a file is
// being stored, and a member of it.
func storesAtOnce(t *testing.T) (*side, *during, kernel.OwnerID) {
	s := newSide(t, 7)
	s.Public(t)
	blobs := &during{Blobs: s.Blobs}
	s.share = fileshare.NewService(fileshare.Deps{Library: s.Library, Files: s.Files, Blobs: blobs, Settings: s.Store.Settings(),
		Clock: s.Clock, Key: ed25519.NewKeyFromSeed(bytes.Repeat([]byte{7}, 32)), Quota: s.Accounts, TempDir: t.TempDir()})
	bob, _ := s.Member(t, "bob@example.com", account.RoleMember)
	return s, blobs, bob
}

// Two files that each fit in what is left don't both get in when they are
// opened at the same time.
func TestFilesStoredAtOnceStayWithinTheLimit(t *testing.T) {
	s, blobs, bob := storesAtOnce(t)
	const big = 1 << 20
	var in []fileshare.OpenFileInput
	var inner []string
	for i := range 2 {
		p := newParcel(t)
		inner = append(inner, p.add("data.bin", media.TypeOctetStream, strings.Repeat(strconv.Itoa(i), big)).SHA256)
		ref := uploadAs(t, s, bob, "in.cadenza", media.TypeOctetStream, p.file())
		if err := s.Files.Confirm(ctx, bob, []media.FileRef{ref}); err != nil {
			t.Fatal(err)
		}
		in = append(in, fileshare.OpenFileInput{File: ref, Accept: true})
	}
	limit := used(t, s, bob) + big + big/2
	if err := s.Accounts.SetQuota(ctx, s.owner, bob, account.QuotaInput{MaxBytes: limit}); err != nil {
		t.Fatal(err)
	}
	blobs.run = func() {
		if _, err := s.share.Open(ctx, bob, in[1]); err != nil {
			t.Errorf("the one that is done first: %v", err)
		}
	}
	if _, err := s.share.Open(ctx, bob, in[0]); !kernel.Is(err, kernel.KindForbidden) {
		t.Errorf("the other one: %v", err)
	}
	if n := used(t, s, bob); n > limit {
		t.Errorf("%d bytes stored, the limit is %d", n, limit)
	}
	if _, ok := s.Blobs.Get(inner[0]); ok {
		t.Error("the refused file's bytes are still stored")
	}
}

// Exports are held to the limit of the files nothing uses, also two at once.
func TestExportsAtOnceStayWithinTheirLimit(t *testing.T) {
	s, blobs, bob := storesAtOnce(t)
	const big = 1 << 20
	noise := uploadAs(t, s, bob, "noise.bin", media.TypeOctetStream, incompressible(big))
	up, err := s.Library.Upload(ctx, bob, library.UploadArtifactInput{Title: "Noise", Files: []media.FileRef{noise}})
	if err != nil {
		t.Fatal(err)
	}
	stored, err := s.Store.Account().Usage(ctx, bob)
	if err != nil {
		t.Fatal(err)
	}
	limit := stored.KeptBytes + big + big/2 // of the files nothing uses, as exports are
	if err := s.Accounts.SetQuota(ctx, s.owner, bob, account.QuotaInput{MaxBytes: limit}); err != nil {
		t.Fatal(err)
	}
	blobs.run = func() {
		if _, err := s.share.Export(ctx, bob, up.ArtifactID, fileshare.ExportFileInput{SenderName: "One"}); err != nil {
			t.Errorf("the export that is done first: %v", err)
		}
	}
	if _, err := s.share.Export(ctx, bob, up.ArtifactID, fileshare.ExportFileInput{SenderName: "Two"}); !kernel.Is(err, kernel.KindForbidden) {
		t.Errorf("the other export: %v", err)
	}
	if u, err := s.Store.Account().Usage(ctx, bob); err != nil || u.KeptBytes > limit {
		t.Errorf("after the exports %+v is stored, the limit is %d: %v", u, limit, err)
	}
}

func TestDamagedAttachmentHasOneMessage(t *testing.T) {
	for _, stored := range []bool{true, false} {
		s := newSide(t, 2)
		p := newParcel(t)
		ref := p.add("page.pdf", media.TypePDF, "%PDF-whole")
		if stored {
			s.Blobs.Put(ref.SHA256, []byte("%PDF-whole"))
		}
		p.bytes[ref.SHA256] = []byte("%PDF-other")
		_, err := s.open(t, p.file(), true)
		if !kernel.Is(err, kernel.KindInvalid) || err.Error() != "a file isn't in this .cadenza" {
			t.Errorf("stored %t: %v", stored, err)
		}
	}
}
