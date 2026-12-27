//go:build unix

package pairing

import (
	"bufio"
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

const workEnv = "CADENZA_TEST_PAIR_UNTIL_KILLED"

// TestMain also runs as the helper that is killed while it works.
func TestMain(m *testing.M) {
	if dir := os.Getenv(workEnv); dir != "" {
		pairUntilKilled(dir)
		os.Exit(1)
	}
	os.Exit(m.Run())
}

// pairUntilKilled starts, pairs and warns in one new folder after the other,
// and names each before it begins.
func pairUntilKilled(root string) {
	for n := 0; ; n++ {
		dir := filepath.Join(root, fmt.Sprint(n))
		if os.Mkdir(dir, 0o700) != nil { //nolint:gosec // in the test's own folder
			return
		}
		fmt.Println(dir)
		i, err := Load(dir, "dana")
		if err != nil {
			return
		}
		if _, err := i.Pair(home); err != nil {
			return
		}
		for _, a := range []keywire.Admin{keywire.AdminNo, keywire.AdminUnknown, keywire.AdminYes} {
			if _, err := i.RememberAdmin(a); err != nil {
				return
			}
		}
	}
}

func TestKilledAtAnyMoment(t *testing.T) {
	for kill := range 25 {
		root := t.TempDir()
		cmd := exec.Command(os.Args[0]) //nolint:gosec // this test binary itself
		cmd.Env = append(os.Environ(), workEnv+"="+root)
		out, err := cmd.StdoutPipe()
		must(t, err)
		must(t, cmd.Start())
		lines := bufio.NewScanner(out)
		for range 1 + kill%5 {
			if !lines.Scan() {
				t.Fatal("it ended by itself")
			}
		}
		must(t, cmd.Process.Kill())
		_ = cmd.Wait()
		entries, err := os.ReadDir(root)
		must(t, err)
		for _, e := range entries {
			works(t, filepath.Join(root, e.Name()))
		}
	}
}

// works is what must be true of a folder whatever happened to its helper.
func works(t *testing.T, dir string) {
	t.Helper()
	left := names(t, dir)
	i, err := load(dir, "dana")
	if err != nil {
		t.Errorf("with %q it doesn't start: %v", left, err)
		return
	}
	if _, err := i.Pair(home); err != nil {
		t.Errorf("with %q it doesn't pair: %v", left, err)
	}
	if _, err := i.RememberAdmin(keywire.AdminNo); err != nil {
		t.Errorf("with %q it keeps no warning: %v", left, err)
	}
	if got := names(t, dir); got != "admin.json identity.key pairing.json" {
		t.Errorf("with %q it leaves %q", left, got)
	}
}

// Every rest a write can leave: a part of the file, all of it, and all of it
// under both names.
func TestARestIsSweptAway(t *testing.T) {
	good := folder(t)
	i := paired(t, good)
	_, err := i.RememberAdmin(keywire.AdminUnknown)
	must(t, err)
	for _, name := range []string{keyhelper.IdentityFile, keyhelper.PairingFile, keyhelper.AdminFile} {
		whole, err := os.ReadFile(filepath.Join(good, name))
		must(t, err)
		for _, half := range []bool{true, false} {
			for _, placed := range []bool{true, false} {
				dir := folder(t)
				rest := whole
				if half {
					rest = whole[:len(whole)/2]
				}
				if placed {
					for _, n := range []string{keyhelper.IdentityFile, keyhelper.PairingFile, keyhelper.AdminFile} {
						b, err := os.ReadFile(filepath.Join(good, n))
						must(t, err)
						must(t, os.WriteFile(filepath.Join(dir, n), b, 0o600)) //nolint:gosec // in the test's own folder
					}
				}
				for _, n := range []string{"1", "2"} { // two that were ended
					must(t, os.WriteFile(filepath.Join(dir, name+"."+n+unplaced), rest, 0o600)) //nolint:gosec // in the test's own folder
				}
				works(t, dir)
			}
		}
	}
}

// Another part's file is none of its rests.
func TestOnlyItsOwnRestsAreSweptAway(t *testing.T) {
	dir := folder(t)
	must(t, os.WriteFile(filepath.Join(dir, "other"+unplaced), nil, 0o600))
	paired(t, dir)
	if got := names(t, dir); got != "identity.key other.new pairing.json" {
		t.Errorf("left are %q", got)
	}
}

// A write that breaks off half-way, as on a full disk, leaves the old file.
func TestAWriteThatBreaksOff(t *testing.T) {
	const alone = "CADENZA_TEST_SMALL_FILES"
	if os.Getenv(alone) == "" {
		// In a process of its own: the limit is for the whole process, and Go's own test log is a file too.
		again := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestAWriteThatBreaksOff$") //nolint:gosec // this test
		again.Env = append(os.Environ(), alone+"=1")
		if out, err := again.CombinedOutput(); err != nil || !bytes.Contains(out, []byte("PASS")) {
			t.Errorf("%v: %s", err, out)
		}
		return
	}
	dir := folder(t)
	i := paired(t, dir)
	_, err := i.RememberAdmin(keywire.AdminNo)
	must(t, err)
	var limit syscall.Rlimit
	must(t, syscall.Getrlimit(syscall.RLIMIT_FSIZE, &limit))
	small := limit
	small.Cur = 5
	must(t, syscall.Setrlimit(syscall.RLIMIT_FSIZE, &small))
	_, err = i.RememberAdmin(keywire.AdminYes)
	must(t, syscall.Setrlimit(syscall.RLIMIT_FSIZE, &limit))
	if err == nil {
		t.Error("5 bytes were enough")
	}
	if got, err := readAdmin(dir); err != nil || got != keywire.AdminNo {
		t.Errorf("kept %q, %v", got, err)
	}
	if got := names(t, dir); got != "admin.json identity.key pairing.json" {
		t.Errorf("it leaves %q", got)
	}
	works(t, dir)
}

// Whatever the service's umask is, the pairing is for all to read and the rest
// for nobody else.
func TestRights(t *testing.T) {
	for _, umask := range []int{0, 0o077} {
		dir := folder(t)
		old := syscall.Umask(umask)
		i, err := load(dir, "dana")
		if err == nil {
			_, err = i.Pair(home)
		}
		if err == nil {
			_, err = i.RememberAdmin(keywire.AdminYes)
		}
		syscall.Umask(old)
		must(t, err)
		for name, want := range map[string]fs.FileMode{keyhelper.IdentityFile: 0o600, keyhelper.AdminFile: 0o600, keyhelper.PairingFile: 0o644} {
			info, err := os.Lstat(filepath.Join(dir, name))
			must(t, err)
			if info.Mode() != want {
				t.Errorf("umask %04o: %s has %v, want %v", umask, name, info.Mode(), want)
			}
		}
	}
}

// Words reads nothing but the pairing: any account may run it.
func TestWordsNeedNoRights(t *testing.T) {
	dir := folder(t)
	paired(t, dir)
	_, want, err := Words(dir)
	must(t, err)
	must(t, os.Chmod(filepath.Join(dir, keyhelper.IdentityFile), 0))
	full(t, dir)
	if user, words, err := Words(dir); err != nil || user != "dana" || words != want {
		t.Errorf("%q, %v, %v", user, words, err)
	}
}

// changed folders and files, each refused by the start or by the first use.
func TestWhatOthersMayHaveTouchedIsRefused(t *testing.T) {
	swap := func(t *testing.T, dir, name string, with func(path string) error) {
		path := filepath.Join(dir, name)
		must(t, os.Rename(path, path+".old"))
		must(t, with(path))
	}
	other := folder(t)
	paired(t, other)
	cases := map[string]func(t *testing.T, dir string){
		"a folder others may change": func(t *testing.T, dir string) { must(t, os.Chmod(dir, 0o775)) }, //nolint:gosec // on purpose
		"a key others may read": func(t *testing.T, dir string) {
			must(t, os.Chmod(filepath.Join(dir, keyhelper.IdentityFile), 0o640)) //nolint:gosec // on purpose
		},
		"a pairing others may change": func(t *testing.T, dir string) {
			must(t, os.Chmod(filepath.Join(dir, keyhelper.PairingFile), 0o664)) //nolint:gosec // on purpose
		},
		"a key that is a link": func(t *testing.T, dir string) {
			swap(t, dir, keyhelper.IdentityFile, func(path string) error { return os.Symlink(path+".old", path) })
		},
		"a pairing that is a pipe": func(t *testing.T, dir string) {
			swap(t, dir, keyhelper.PairingFile, func(path string) error { return syscall.Mkfifo(path, 0o600) })
		},
		"a key cut short": func(t *testing.T, dir string) {
			must(t, os.Truncate(filepath.Join(dir, keyhelper.IdentityFile), 31))
		},
		"another helper's pairing": func(t *testing.T, dir string) {
			b, err := os.ReadFile(filepath.Join(other, keyhelper.PairingFile))
			must(t, err)
			swap(t, dir, keyhelper.PairingFile, func(path string) error { return os.WriteFile(path, b, 0o600) }) //nolint:gosec // in the test's own folder
		},
		"a pairing over http": func(t *testing.T, dir string) {
			i := start(t, dir)
			s, err := i.statement(keywire.Context{Server: "http://cadenza.example", Account: "o_1", Machine: "m_1"})
			must(t, err)
			swap(t, dir, keyhelper.PairingFile, func(path string) error { return os.WriteFile(path, line(t, s), 0o600) })
		},
		"a pairing changed after it was signed": func(t *testing.T, dir string) {
			s, err := start(t, dir).Pair(home)
			must(t, err)
			s.Sig[0] ^= 1
			swap(t, dir, keyhelper.PairingFile, func(path string) error { return os.WriteFile(path, line(t, s), 0o600) })
		},
		"a pairing cut short": func(t *testing.T, dir string) {
			must(t, os.Truncate(filepath.Join(dir, keyhelper.PairingFile), 100))
		},
		"far too much in a file": func(t *testing.T, dir string) {
			s, err := start(t, dir).Pair(home)
			must(t, err)
			long := append(line(t, s), bytes.Repeat([]byte(" "), maxFile)...) // JSON may end in blanks
			swap(t, dir, keyhelper.PairingFile, func(path string) error { return os.WriteFile(path, long, 0o600) })
		},
		"a pairing without its key": func(t *testing.T, dir string) { must(t, os.Remove(filepath.Join(dir, keyhelper.IdentityFile))) },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			dir := folder(t)
			paired(t, dir)
			change(t, dir)
			left := names(t, dir)
			if _, err := Load(dir, "dana"); err == nil {
				t.Error("it starts")
			}
			if got := names(t, dir); got != left {
				t.Errorf("it made %q of %q", got, left)
			}
		})
	}
}

func TestNothingToStartFrom(t *testing.T) {
	t.Run("a warning without its key", func(t *testing.T) {
		dir := folder(t)
		_, err := start(t, dir).RememberAdmin(keywire.AdminYes)
		must(t, err)
		must(t, os.Remove(filepath.Join(dir, keyhelper.IdentityFile)))
		if _, err := Load(dir, "dana"); err == nil {
			t.Error("a new identity took over an old record")
		}
	})
	t.Run("no folder", func(t *testing.T) {
		if _, err := Load(filepath.Join(folder(t), "none"), "dana"); err == nil {
			t.Error("it starts")
		}
	})
}
