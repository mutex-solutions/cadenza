package diskblob

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

func listFolder(t *testing.T, dir string) []files.StoredObject {
	t.Helper()
	var out []files.StoredObject
	err := Folder(dir).ListStored(context.Background(), func(o files.StoredObject) error {
		out = append(out, o)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// The folder lists what the store wrote, with size and time, and nothing of
// the proofs, the temporary files or names that are no hash.
func TestFolderListsStoredFiles(t *testing.T) {
	e := newEnv(t, 0)
	if got := listFolder(t, e.dir); len(got) != 0 {
		t.Fatalf("an empty folder lists %v", got)
	}
	data := []byte("hello")
	e.upload(t, data, "application/octet-stream")
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	sha := shaHex(data)
	if err := os.Chtimes(filepath.Join(e.dir, "sha256", sha[:2], sha[2:]), at, at); err != nil {
		t.Fatal(err)
	}
	split := strings.Repeat("c", 64) // a hash, but not where the store looks for it
	for _, odd := range []string{"sha256/zz/notes.txt", "sha256/top", "sha256/to", "sha256/" + split[:1] + "/" + split[1:],
		"sha256/" + split[:3] + "/" + split[3:], "sha256/ab/cd/" + strings.Repeat("a", 60), "tmp/put-1"} {
		p := filepath.Join(e.dir, filepath.FromSlash(odd))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got := listFolder(t, e.dir)
	if len(got) != 1 || got[0].SHA256 != sha || got[0].Size != 5 || !got[0].Modified.Equal(at) || got[0].UploadID != "" {
		t.Fatalf("listed %+v", got)
	}
}

// The server makes its folder at every start: one that isn't there is a disk
// that isn't mounted or a wrong setting, not a server without files.
func TestFolderListFailsWithoutTheFolder(t *testing.T) {
	err := Folder(filepath.Join(t.TempDir(), "missing")).ListStored(context.Background(), func(files.StoredObject) error { return nil })
	if !kernel.Is(err, kernel.KindUnavailable) {
		t.Fatalf("a folder that isn't there: %v, want an error", err)
	}
}

// The store reads and writes through links, for example when a full disk made
// somebody move the files: the listing names the same files.
func TestFolderListsBehindLinks(t *testing.T) {
	data := []byte("moved to a bigger disk")
	sha := shaHex(data)
	for name, linked := range map[string]string{
		"the folder": ".", "the whole tree": "sha256", "one folder": filepath.Join("sha256", sha[:2]), "one file": filepath.Join("sha256", sha[:2], sha[2:]),
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t, 0)
			e.upload(t, data, "application/octet-stream")
			from, to := filepath.Join(e.dir, linked), filepath.Join(t.TempDir(), "moved")
			if err := os.Rename(from, to); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(to, from); err != nil {
				t.Skipf("no links here: %v", err)
			}
			if _, ok, err := e.store.Stat(context.Background(), sha); !ok || err != nil {
				t.Fatalf("the store itself: %v %v", ok, err)
			}
			if got := listFolder(t, e.dir); len(got) != 1 || got[0].SHA256 != sha || got[0].Size != int64(len(data)) {
				t.Fatalf("listed %+v, want the stored file", got)
			}
			// The other disk is gone: nothing can be said about its files.
			if err := os.Rename(to, to+"-unmounted"); err != nil {
				t.Fatal(err)
			}
			if err := Folder(e.dir).ListStored(context.Background(), func(files.StoredObject) error { return nil }); err == nil {
				t.Fatal("a link to nowhere listed as empty")
			}
		})
	}
}

// A folder that can't be read is an error, not an empty list.
func TestFolderListFailsOnUnreadable(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads everything")
	}
	dir := t.TempDir()
	sub := filepath.Join(dir, "sha256", "ab")
	if err := os.MkdirAll(sub, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(sub, 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(sub, 0o700) //nolint:errcheck,gosec // lets the test folder be removed
	if err := Folder(dir).ListStored(context.Background(), func(files.StoredObject) error { return nil }); err == nil {
		t.Fatal("an unreadable folder listed as empty")
	}
}
