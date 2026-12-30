package cli

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/pkg/filelock"
)

func TestDownloadWithoutLinks(t *testing.T) {
	t.Run("folder", func(t *testing.T) { testDownloadWithoutLinks(t, tryDownloadLock) })
	t.Run("cache", func(t *testing.T) {
		testDownloadWithoutLinks(t, func(string) (*os.File, error) { return tryDownloadCacheLock() })
	})
}

func testDownloadWithoutLinks(t *testing.T, tryLock func(string) (*os.File, error)) {
	for _, tc := range []struct{ name, body, want string }{
		{"same", "one", "note-2.txt"},
		{"different", "two", "note-3.txt"},
		{"empty", "", "note-3.txt"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			cache := t.TempDir()
			t.Setenv("LocalAppData", cache)
			t.Setenv("XDG_CACHE_HOME", cache)
			t.Setenv("HOME", cache)
			write := func(name, body string) string {
				path := filepath.Join(dir, name)
				if err := os.WriteFile(path, []byte(body), 0600); err != nil {
					t.Fatal(err)
				}
				return path
			}
			original := write("note.txt", "old")
			first, second := write("a", "one"), write("b", tc.body)
			reserved, resume, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
			noLink := func(string, string) error { return errors.ErrUnsupported }
			go func() {
				defer close(done)
				publisher := downloadPublisher{noLink, func(src, dst string) error {
					close(reserved)
					<-resume
					return os.Rename(src, dst)
				}, tryLock}
				got, err := publisher.save(dir, "note.txt", first, 3)
				if err != nil || got != (downloaded{path: filepath.Join(dir, "note-2.txt"), created: true}) {
					t.Errorf("first: %+v, %v", got, err)
				}
			}()
			select {
			case <-reserved:
			case <-done:
				t.Fatal("first download did not reserve a name")
			}
			// Let the first writer finish only once the second has seen its lock.
			waited := false
			publisher := downloadPublisher{noLink, os.Rename, func(dir string) (*os.File, error) {
				f, err := tryLock(dir)
				if !waited {
					waited = true
					if !errors.Is(err, filelock.ErrLocked) {
						t.Errorf("reservation not locked: %v", err)
					}
					close(resume)
				}
				return f, err
			}}
			got, err := publisher.save(dir, "note.txt", second, int64(len(tc.body)))
			if !waited {
				close(resume)
				t.Error("did not wait for publication")
			}
			<-done
			want := downloaded{path: filepath.Join(dir, tc.want), created: tc.body != "one"}
			if err != nil || got != want {
				t.Errorf("second: %+v, %v; want %+v", got, err, want)
			}
			checkDownloadBytes(t, original, "old")
			checkDownloadBytes(t, filepath.Join(dir, "note-2.txt"), "one")
			checkDownloadBytes(t, got.path, tc.body)
			if tc.body == "one" {
				if _, err := os.Stat(filepath.Join(dir, "note-3.txt")); !os.IsNotExist(err) {
					t.Error("duplicate download")
				}
			}
		})
	}
}

func checkDownloadBytes(t *testing.T, path, want string) {
	t.Helper()
	if b, err := os.ReadFile(path); err != nil || string(b) != want {
		t.Errorf("%s: %q, %v; want %q", path, b, err, want)
	}
}
