// Opening a file of an artifact the account already has, and keeping where a saved copy came from.

package fileshare_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"io"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/cadenzafile"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/fileshare"
)

// fileOf is a signed file of artifact id at a version, from the sender whose key grows from seed.
func fileOf(t *testing.T, seed byte, id string, version int) []byte {
	t.Helper()
	m := cadenzafile.Manifest{Artifact: cadenzafile.Artifact{ID: id, Title: "Launch plan", Kind: "canvas", Version: version},
		Sender: cadenzafile.Sender{Name: "Alex Le"}}
	var file bytes.Buffer
	err := cadenzafile.Write(ctx, &file, m, cadenzafile.Content{Body: "launch"}, ed25519.NewKeyFromSeed(bytes.Repeat([]byte{seed}, 32)),
		func(context.Context, string) (io.ReadCloser, error) { return nil, kernel.NotFound("no files") })
	if err != nil {
		t.Fatal(err)
	}
	return file.Bytes()
}

func (s *side) openIn(t *testing.T, owner kernel.OwnerID, file []byte, in fileshare.OpenFileInput) fileshare.OpenFileOutput {
	t.Helper()
	in.File = s.Upload("in.cadenza", media.TypeOctetStream, file)
	in.Accept = true
	if err := s.Files.Adopt(ctx, owner, []media.FileRef{in.File}); err != nil {
		t.Fatal(err)
	}
	out, err := s.share.Open(ctx, owner, in)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func (s *side) delete(t *testing.T, id string) {
	t.Helper()
	if err := s.Library.Delete(ctx, s.owner, id); err != nil {
		t.Fatal(err)
	}
}

var check = fileshare.OpenFileInput{Check: true}

// Checked, a file opened before names that artifact and adds nothing, whatever version it holds; the same version
// comes before a later opened one. Unchecked (Add anyway, and apps that don't know the answer), it opens again.
func TestOpenSaysYouHaveIt(t *testing.T) {
	mai := newSide(t, 2)
	v3, v5 := fileOf(t, 1, "t_1", 3), fileOf(t, 1, "t_1", 5)
	first := mai.openIn(t, mai.owner, v3, check)
	if first.Status != fileshare.OpenFileOpened || first.Have != nil {
		t.Fatalf("the first time: %+v", first)
	}
	want := fileshare.HaveFile{ArtifactID: first.ArtifactID, Title: "Launch plan", Version: 3}
	for _, file := range [][]byte{v3, v5} {
		out := mai.openIn(t, mai.owner, file, check)
		if out.Status != fileshare.OpenFileHaveIt || out.ArtifactID != "" || out.Have == nil || *out.Have != want {
			t.Fatalf("already here: %+v have %+v", out, out.Have)
		}
	}
	second := mai.openIn(t, mai.owner, v5, fileshare.OpenFileInput{})
	if second.Status != fileshare.OpenFileOpened || second.ArtifactID == first.ArtifactID {
		t.Fatalf("add anyway: %+v", second)
	}
	if out := mai.openIn(t, mai.owner, v3, check); out.Have == nil || *out.Have != want {
		t.Fatalf("the same version first: %+v", out.Have)
	}
}

type beforeStore struct {
	fileshare.Files
	openAnother func()
}

func (f beforeStore) LockFiles(hashes []string) func() {
	f.openAnother()
	return f.Files.LockFiles(hashes)
}

func TestOpeningTwoVersionsRemembersBoth(t *testing.T) {
	mai := newSide(t, 2)
	v3, v5 := fileOf(t, 1, "t_1", 3), fileOf(t, 1, "t_1", 5)
	var first fileshare.OpenFileOutput
	files := beforeStore{mai.Files, func() {
		first = mai.openIn(t, mai.owner, v3, fileshare.OpenFileInput{})
	}}
	other := &side{mai.Env, mai.owner, fileshare.NewService(fileshare.Deps{
		Library: mai.Library, Files: files, Blobs: mai.Blobs, Settings: mai.Store.Settings(),
		Clock: mai.Clock, Key: ed25519.NewKeyFromSeed(bytes.Repeat([]byte{2}, 32)), TempDir: t.TempDir(),
	})}
	second := other.openIn(t, mai.owner, v5, fileshare.OpenFileInput{})
	for _, v := range []struct {
		file []byte
		want string
	}{{v3, first.ArtifactID}, {v5, second.ArtifactID}} {
		if out := mai.openIn(t, mai.owner, v.file, check); out.Have == nil || out.Have.ArtifactID != v.want {
			t.Errorf("remembered %+v, want %s", out.Have, v.want)
		}
	}
}

// A deleted artifact doesn't count: what is left is named, and with nothing left the file opens.
func TestHaveItForgetsWhatYouDeleted(t *testing.T) {
	mai := newSide(t, 2)
	v3 := fileOf(t, 1, "t_1", 3)
	first := mai.openIn(t, mai.owner, v3, check)
	second := mai.openIn(t, mai.owner, fileOf(t, 1, "t_1", 5), fileshare.OpenFileInput{})
	mai.delete(t, first.ArtifactID)
	if out := mai.openIn(t, mai.owner, v3, check); out.Have == nil || out.Have.ArtifactID != second.ArtifactID || out.Have.Version != 5 {
		t.Fatalf("the one that is left: %+v", out.Have)
	}
	mai.delete(t, second.ArtifactID)
	if out := mai.openIn(t, mai.owner, v3, check); out.Status != fileshare.OpenFileOpened {
		t.Fatalf("both deleted: %+v", out)
	}
}

// Only the same sender's file counts, and only in the account that opened it: neither another sender who names the
// same id nor another account on the server learns of it.
func TestHaveItNeedsTheSameSenderAndAccount(t *testing.T) {
	mai := newSide(t, 2)
	file := fileOf(t, 1, "t_1", 3)
	mai.openIn(t, mai.owner, file, check)
	if out := mai.openIn(t, mai.owner, fileOf(t, 9, "t_1", 3), check); out.Status != fileshare.OpenFileOpened {
		t.Fatalf("another sender's file with the same id: %+v", out)
	}
	if out := mai.openIn(t, mai.owner, fileOf(t, 1, "t_2", 3), check); out.Status != fileshare.OpenFileOpened {
		t.Fatalf("another artifact of the sender: %+v", out)
	}
	testkit.AddAccounts(t, mai.Store, "o_other")
	if out := mai.openIn(t, "o_other", file, check); out.Status != fileshare.OpenFileOpened {
		t.Fatalf("another account: %+v", out)
	}
}

// A file you exported names the original while you have it. A file from someone else that names your artifact's id
// does not.
func TestHaveItFindsYourOriginal(t *testing.T) {
	alex := newSide(t, 1)
	file := alex.exportPage(t, "Alex")
	list, err := alex.Library.Inbox(ctx, alex.owner, true)
	if err != nil || len(list.Threads) != 1 {
		t.Fatalf("%+v %v", list, err)
	}
	id := list.Threads[0].ID
	out := alex.openIn(t, alex.owner, file, check)
	if out.Status != fileshare.OpenFileHaveIt || out.Have == nil || *out.Have != (fileshare.HaveFile{ArtifactID: id, Title: "Launch plan", Version: 1}) {
		t.Fatalf("your original: %+v have %+v", out, out.Have)
	}
	if out := alex.openIn(t, alex.owner, fileOf(t, 9, id, 1), check); out.Status != fileshare.OpenFileOpened {
		t.Fatalf("someone else's file with your id: %+v", out)
	}
	alex.delete(t, id)
	if out := alex.openIn(t, alex.owner, file, check); out.Status != fileshare.OpenFileOpened {
		t.Fatalf("the original is deleted: %+v", out)
	}
}

// A copy an app saves from another server keeps that server's address and the original's id; a file opened by hand
// keeps neither, and an address that isn't one is refused before anything is added.
func TestSavedCopyKeepsWhereItCameFrom(t *testing.T) {
	mai := newSide(t, 2)
	file := fileOf(t, 1, "t_1", 3)
	saved := mai.openIn(t, mai.owner, file, fileshare.OpenFileInput{Source: "https://work.example:8443/"})
	o, err := mai.share.Origin(ctx, mai.owner, saved.ArtifactID)
	if err != nil || o.Source != "https://work.example:8443" || o.ArtifactID != "t_1" || o.Version != 3 {
		t.Fatalf("origin: %+v %v", o, err)
	}
	byHand := mai.openIn(t, mai.owner, file, fileshare.OpenFileInput{})
	if o, err = mai.share.Origin(ctx, mai.owner, byHand.ArtifactID); err != nil || o.Source != "" || o.ArtifactID != "" {
		t.Fatalf("opened by hand: %+v %v", o, err)
	}
	ref := mai.Upload("in.cadenza", media.TypeOctetStream, file)
	for _, bad := range []string{"work.example", "javascript:alert(1)", "https://me:pw@work.example", "https://" + strings.Repeat("a", 300)} {
		if _, err := mai.share.Open(ctx, mai.owner, fileshare.OpenFileInput{File: ref, Accept: true, Source: bad}); !kernel.Is(err, kernel.KindInvalid) {
			t.Fatalf("%q: %v", bad, err)
		}
	}
}
