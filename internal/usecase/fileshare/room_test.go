package fileshare_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"io"
	"strings"
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/cadenzafile"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/fileshare"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// samePage is a .cadenza file with one page in n places.
func samePage(t *testing.T, n int, md string) []byte {
	t.Helper()
	text, _ := json.Marshal(md)
	raw := []byte(`{"template":"note","data":{},"view":{"template":"note","version":1,"slots":[{"name":"body","block":"text","label":"","value":{"md":` + string(text) + `}}]}}`)
	view := oldRef("block.json", media.TypeOctetStream, raw)
	a := cadenzafile.Artifact{ID: "t_1", Title: "Plan", Kind: "post", Version: 1}
	for i := range n {
		a.Blocks = append(a.Blocks, cadenzafile.Block{Index: i, View: view})
	}
	var file bytes.Buffer
	err := cadenzafile.Write(ctx, &file, cadenzafile.Manifest{Sender: cadenzafile.Sender{Name: "Alex"}, Artifact: a}, cadenzafile.Content{Body: "words"},
		ed25519.NewKeyFromSeed(bytes.Repeat([]byte{1}, 32)), func(context.Context, string) (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(raw)), nil })
	if err != nil {
		t.Fatal(err)
	}
	return file.Bytes()
}

// A small file that unfolds to more than an artifact holds isn't opened.
func TestAFileThatUnfoldsTooFarIsRefused(t *testing.T) {
	mai := newSide(t, 2)
	if out, err := mai.open(t, samePage(t, 20, strings.Repeat("> a\n\n", 175_000)), true); !kernel.Is(err, kernel.KindInvalid) {
		t.Errorf("opened: %+v %v", out, err)
	}
}

// What a file unfolds to takes room of the account, each time it is opened, and
// gives it back with the artifact. Without the room nothing is stored.
func TestWhatAFileUnfoldsToTakesRoom(t *testing.T) {
	mai := sharedServer(t)
	bob, _ := mai.Member(t, "bob@example.com", account.RoleMember)
	ref := uploadAs(t, mai, bob, "in.cadenza", media.TypeOctetStream, samePage(t, 10, strings.Repeat("a", 100_000)))
	open := func(room int64) error {
		t.Helper()
		if err := mai.Accounts.SetQuota(ctx, mai.owner, bob, account.QuotaInput{MaxBytes: room}); err != nil {
			t.Fatal(err)
		}
		_, err := mai.share.Open(ctx, bob, fileshare.OpenFileInput{File: ref, Accept: true})
		return err
	}
	used := func() account.Usage {
		t.Helper()
		u, err := mai.Accounts.Usage(ctx, bob)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	if err := open(1 << 20); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("opened without the room: %v", err)
	}
	if u := used(); u.Bytes != ref.Size || u.Artifacts != 0 {
		t.Fatalf("refused, the account has %+v", u)
	}
	if err := open(100 << 20); err != nil {
		t.Fatal(err)
	}
	once := used().Bytes - ref.Size
	if once < 2_000_000 {
		t.Fatalf("ten pages of 100,000 letters and their HTML take %d bytes", once)
	}
	// Exactly the room it takes is enough, one byte less isn't.
	if err := open(ref.Size + 2*once - 1); !kernel.Is(err, kernel.KindForbidden) {
		t.Errorf("a second time without the room: %v", err)
	}
	if err := open(ref.Size + 2*once); err != nil {
		t.Errorf("a second time with just the room: %v", err)
	}
	if got := used().Bytes; got != ref.Size+2*once {
		t.Errorf("opened twice it takes %d bytes, want %d", got, ref.Size+2*once)
	}
}

func TestOpenedTextCountsUntilPurge(t *testing.T) {
	mai := sharedServer(t)
	bob, _ := mai.Member(t, "bob@example.com", account.RoleMember)
	ref := uploadAs(t, mai, bob, "in.cadenza", media.TypeOctetStream, samePage(t, 2, "plan"))
	open := func() (fileshare.OpenFileOutput, error) {
		return mai.share.Open(ctx, bob, fileshare.OpenFileInput{File: ref, Accept: true})
	}
	first, err := open()
	if err != nil {
		t.Fatal(err)
	}
	once := used(t, mai, bob)
	if once <= ref.Size {
		t.Fatalf("first open: %d bytes", once)
	}
	if err := mai.Library.Delete(ctx, bob, first.ArtifactID); err != nil {
		t.Fatal(err)
	}
	checkRoom(t, mai, bob, once)
	// Two opens compete for the space for one more copy of the text.
	limit := 2*once - ref.Size
	if err := mai.Accounts.SetQuota(ctx, mai.owner, bob, account.QuotaInput{MaxBytes: limit}); err != nil {
		t.Fatal(err)
	}
	openTwiceForOnePlace(t, open)
	checkRoom(t, mai, bob, limit)
	// Undo needs an artifact place, but the text is already paid for.
	if err := mai.Accounts.SetQuota(ctx, mai.owner, bob, account.QuotaInput{MaxBytes: limit, MaxArtifacts: 1}); err != nil {
		t.Fatal(err)
	}
	if err := mai.Library.Restore(ctx, bob, first.ArtifactID); !kernel.Is(err, kernel.KindForbidden) || !strings.Contains(err.Error(), "artifact limit") {
		t.Fatalf("restore without a place: %v", err)
	}
	if err := mai.Accounts.SetQuota(ctx, mai.owner, bob, account.QuotaInput{MaxBytes: limit, MaxArtifacts: 2}); err != nil {
		t.Fatal(err)
	}
	if err := mai.Library.Restore(ctx, bob, first.ArtifactID); err != nil {
		t.Fatal(err)
	}
	checkRoom(t, mai, bob, limit)
	if err := mai.Library.Delete(ctx, bob, first.ArtifactID); err != nil {
		t.Fatal(err)
	}
	mai.Clock.Advance(library.DeleteGrace)
	checkRoom(t, mai, bob, limit)
	if res, err := mai.Library.Sweep(ctx); err != nil || res.Purged != 1 {
		t.Fatalf("sweep: %+v, %v", res, err)
	}
	checkRoom(t, mai, bob, once)
}

func checkRoom(t *testing.T, mai *side, bob kernel.OwnerID, want int64) {
	t.Helper()
	if got := used(t, mai, bob); got != want {
		t.Errorf("account: %d bytes, want %d", got, want)
	}
	all, err := mai.Store.Account().AllUsage(ctx)
	if err != nil || all[bob].Bytes != want {
		t.Errorf("admin list: %d bytes, want %d: %v", all[bob].Bytes, want, err)
	}
}

func openTwiceForOnePlace(t *testing.T, open func() (fileshare.OpenFileOutput, error)) {
	t.Helper()
	var ready sync.WaitGroup
	ready.Add(2)
	done := make(chan error, 2)
	for range 2 {
		go func() {
			ready.Done()
			ready.Wait()
			_, err := open()
			done <- err
		}()
	}
	a, b := <-done, <-done
	if a != nil {
		a, b = b, a
	}
	if a != nil || !kernel.Is(b, kernel.KindForbidden) || !strings.Contains(b.Error(), "storage limit") {
		t.Fatalf("want one open and one storage refusal: %v, %v", a, b)
	}
}

// tables draws every text as the table that makes the most HTML of what a page
// holds: 24,000 rows of two empty cells. The real renderer takes long for it.
type tables struct{}

func (tables) Render(string) string {
	return strings.Repeat("<tr>\n<td align=\"center\"></td>\n<td align=\"center\"></td>\n</tr>\n", 24_000)
}

// drawsTables gives the server that renderer.
func (s *side) drawsTables(t *testing.T, seed byte) { s.draws(t, seed, tables{}) }

// draws gives the server a renderer.
func (s *side) draws(t *testing.T, seed byte, r library.Renderer) {
	s.Library = library.NewService(library.Deps{Store: s.Store.Library(), Files: s.Files, Templates: s.Catalog, Renderer: r,
		Clock: s.Clock, Publisher: s.Bus, Permissions: s.Permission, Sessions: s.Access, Quota: s.Accounts, BaseURL: s.BaseURL})
	s.share = fileshare.NewService(fileshare.Deps{Library: s.Library, Files: s.Files, Blobs: s.Blobs, Settings: s.Store.Settings(),
		Clock: s.Clock, Key: ed25519.NewKeyFromSeed(bytes.Repeat([]byte{seed}, 32)), TempDir: t.TempDir()})
}

// As much as Cadenza itself puts into one artifact opens: as many pages as one
// has, each as long as one can be and of the text that makes the most HTML.
func TestAsMuchAsAnArtifactHoldsOpens(t *testing.T) {
	mai := newSide(t, 2)
	mai.drawsTables(t, 2)
	page := "|a|b|\n|:-:|:-:|\n" + strings.Repeat("|||\n", 24_000)
	if out, err := mai.open(t, samePage(t, library.MaxAttachments, page), true); err != nil || out.Status != fileshare.OpenFileOpened {
		t.Errorf("%+v %v", out, err)
	}
	if u, err := mai.Accounts.Usage(ctx, mai.owner); err != nil || u.Bytes < 28_000_000 {
		t.Errorf("it takes %d bytes, %v", u.Bytes, err)
	}
}

// counted counts the texts the server draws.
type counted struct{ n *int }

func (c counted) Render(md string) string {
	*c.n++
	return "<p>" + md + "</p>"
}

// Each text of a file is drawn once when it is opened: its Markdown and each
// of its pages, not once to check it and again to store it.
func TestAFilesTextIsDrawnOnce(t *testing.T) {
	mai := newSide(t, 2)
	drawn := 0
	mai.draws(t, 2, counted{&drawn})
	if out, err := mai.open(t, samePage(t, 3, "plan"), true); err != nil || out.Status != fileshare.OpenFileOpened {
		t.Fatalf("%+v %v", out, err)
	}
	if drawn != 4 {
		t.Errorf("drew %d texts, want 4: the Markdown and three pages", drawn)
	}
}
