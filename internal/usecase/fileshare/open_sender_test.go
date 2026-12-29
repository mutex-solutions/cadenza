package fileshare_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/cadenzafile"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/fileshare"
)

// A file from an earlier version may have a text direction mark in its sender
// name: it opens, and the mark is never shown or kept. A name with control
// characters, or with nothing to see, is still refused.
func TestOpenTakesDirectionMarksOutOfTheSenderName(t *testing.T) {
	for name, want := range map[string]string{
		"محمد\u200f (Dev)": "محمد (Dev)",
		"Alex\u202e Le":    "Alex Le",
		"Alex\nLe":         "",
		"\u200f":           "",
		strings.Repeat("a", fileshare.MaxSenderName+1): "",
	} {
		mai := newSide(t, 2)
		file, _ := signedPlan(t, name, "")
		asked, err := mai.open(t, file, false)
		if want == "" {
			if !kernel.Is(err, kernel.KindInvalid) || !strings.Contains(err.Error(), "sender name") {
				t.Errorf("%q: not refused: %+v %v", name, asked, err)
			}
			continue
		}
		if err != nil || asked.Sender.Name != want {
			t.Errorf("%q: asked about %q, want %q: %v", name, asked.Sender.Name, want, err)
			continue
		}
		out, err := mai.open(t, file, true)
		if err != nil {
			t.Fatal(err)
		}
		origin, err := mai.Store.Settings().GetSetting(ctx, "file_origin:"+string(mai.owner)+":"+out.ArtifactID)
		if err != nil || !strings.Contains(origin, `"`+want+`"`) {
			t.Errorf("%q: kept as %s, want %q: %v", name, origin, want, err)
		}
	}
}

// The title is shown beside who sent the file, before the owner accepts them:
// on one line, without marks that turn text around, and no longer than an
// artifact's may be.
func TestOpenShowsATitleOnOneLine(t *testing.T) {
	for title, want := range map[string]string{
		"Launch plan":                "Launch plan",
		"Plan\n\nB\u2028C":           "Plan B C",
		"Plan\u202e B\r\t":           "Plan B",
		"\n\u202e":                   "Untitled",
		strings.Repeat("ế", 200):     strings.Repeat("ế", 200),
		strings.Repeat("🇻🇳", 200):    strings.Repeat("🇻🇳", 200),
		strings.Repeat("a", 201):     "",
		strings.Repeat("a\n", 1<<16): "",
	} {
		mai := newSide(t, 2)
		file, _ := signedFile(t, "Alex", "", title)
		asked, err := mai.open(t, file, false)
		if want == "" {
			if !kernel.Is(err, kernel.KindInvalid) || !strings.Contains(err.Error(), "title is too long") || asked.Title != "" {
				t.Errorf("%.20q: not refused: %.100q %v", title, asked.Title, err)
			}
			continue
		}
		if err != nil || asked.Title != want {
			t.Errorf("%q: asked about %q, want %q: %v", title, asked.Title, want, err)
			continue
		}
		out, err := mai.open(t, file, true)
		if err != nil {
			t.Fatal(err)
		}
		if o, err := mai.share.Origin(ctx, mai.owner, out.ArtifactID); err != nil || o == nil || o.Title != want {
			t.Errorf("%q: kept as %+v, want %q: %v", title, o, want, err)
		}
	}
}

func signedPlan(t *testing.T, name, lang string) ([]byte, media.FileRef) {
	t.Helper()
	return signedFile(t, name, lang, "Launch plan")
}

func signedFile(t *testing.T, name, lang, title string) ([]byte, media.FileRef) {
	t.Helper()
	data := []byte("<p>launch</p>")
	sum := sha256.Sum256(data)
	inner := media.FileRef{SHA256: hex.EncodeToString(sum[:]), Size: int64(len(data)), Type: media.TypeHTML, Name: "plan.html"}
	m := cadenzafile.Manifest{Artifact: cadenzafile.Artifact{ID: "t_1", Lang: lang, Title: title, Kind: "upload", Version: 1,
		Files: []media.FileRef{inner}}, Sender: cadenzafile.Sender{Name: name}}
	var file bytes.Buffer
	if err := cadenzafile.Write(ctx, &file, m, cadenzafile.Content{}, ed25519.NewKeyFromSeed(bytes.Repeat([]byte{1}, 32)),
		func(context.Context, string) (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(data)), nil }); err != nil {
		t.Fatal(err)
	}
	return file.Bytes(), inner
}

func TestOpenRefusesInvalidLanguageBeforeStoringFiles(t *testing.T) {
	mai := newSide(t, 2)
	file, inner := signedPlan(t, "Mai", "vi_VN")
	for _, accept := range []bool{false, true} {
		out, err := mai.open(t, file, accept)
		if !kernel.Is(err, kernel.KindInvalid) || !strings.Contains(err.Error(), "BCP 47") {
			t.Errorf("accept %v: got %s, %v", accept, out.Status, err)
		}
	}
	if _, ok := mai.Blobs.Get(inner.SHA256); ok {
		t.Error("stored the refused attachment")
	}
	if err := mai.Files.Confirm(ctx, mai.owner, []media.FileRef{inner}); err == nil {
		t.Error("adopted the refused attachment")
	}
}
