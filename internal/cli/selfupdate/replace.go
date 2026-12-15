package selfupdate

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Probe runs the binary at path and returns the version it reports, so a
// binary that cannot run on this machine never replaces one that can.
type Probe func(ctx context.Context, path string) (string, error)

// Manager is a package manager that owns an installed binary.
type Manager struct {
	Name    string // "Homebrew"
	Command string // how to upgrade through it: "brew upgrade cadenza"
}

// managers are recognised by where they keep the binary (after symlinks).
var managers = []struct {
	marker string
	m      Manager
}{
	{"/Cellar/", Manager{"Homebrew", "brew upgrade cadenza"}},
	{"/homebrew/", Manager{"Homebrew", "brew upgrade cadenza"}},
	{"/linuxbrew/", Manager{"Homebrew", "brew upgrade cadenza"}},
	{"/nix/store/", Manager{"Nix", "update it the way you installed it (nix profile upgrade, or your configuration)"}},
	{"/scoop/apps/", Manager{"Scoop", "scoop update cadenza"}},
}

// ManagedBy returns the package manager that installed exe, if any. Such a
// binary must be upgraded through its manager, which would otherwise undo
// the change or lose track of it.
func ManagedBy(exe string) (Manager, bool) {
	p := filepath.ToSlash(exe)
	for _, k := range managers {
		if strings.Contains(p, k.marker) {
			return k.m, true
		}
	}
	return Manager{}, false
}

// OldSuffix names the previous binary while it is swapped out. It is left
// behind only on Windows, where a running program cannot be deleted, and
// removed by the next upgrade.
const OldSuffix = ".old"

// CheckWritable reports whether a new file can be created next to exe,
// which the swap needs.
func CheckWritable(exe string) error {
	f, err := os.CreateTemp(filepath.Dir(exe), ".cadenza-upgrade-*")
	if err != nil {
		return err
	}
	name := f.Name()
	return errors.Join(f.Close(), os.Remove(name))
}

// Install writes binary next to exe, checks that it runs and reports want,
// then swaps it in. The old binary stays until the new one has run in its
// place; if anything fails, the old one is put back.
func Install(ctx context.Context, exe string, binary []byte, want string, probe Probe) error {
	if err := removeOld(exe); err != nil {
		return err
	}
	tmp, err := writeTemp(exe, binary)
	if err != nil {
		return err
	}
	if err := expect(ctx, probe, tmp, want); err != nil {
		return errors.Join(err, os.Remove(tmp))
	}
	old := exe + OldSuffix
	if err := os.Rename(exe, old); err != nil {
		return errors.Join(fmt.Errorf("move the old cadenza aside: %w", err), os.Remove(tmp))
	}
	if err := os.Rename(tmp, exe); err != nil {
		return errors.Join(fmt.Errorf("put the new cadenza in place: %w", err), os.Rename(old, exe), os.Remove(tmp))
	}
	if err := expect(ctx, probe, exe, want); err != nil {
		return errors.Join(err, os.Rename(old, exe))
	}
	if runtime.GOOS == "windows" {
		return nil // the old program is still running; the next upgrade removes it
	}
	return removeOld(exe)
}

// writeTemp writes binary to a new executable file in exe's folder, so the
// final rename stays on one file system and is atomic.
func writeTemp(exe string, binary []byte) (string, error) {
	f, err := os.CreateTemp(filepath.Dir(exe), ".cadenza-new-*")
	if err != nil {
		return "", fmt.Errorf("write the new cadenza: %w", err)
	}
	name := f.Name()
	_, werr := f.Write(binary)
	if err := errors.Join(werr, f.Close(), os.Chmod(name, 0o755)); err != nil { //nolint:gosec // a program must be executable
		return "", errors.Join(fmt.Errorf("write the new cadenza: %w", err), os.Remove(name))
	}
	return name, nil
}

func expect(ctx context.Context, probe Probe, path, want string) error {
	got, err := probe(ctx, path)
	if err != nil {
		return fmt.Errorf("the new cadenza does not run on this machine: %w", err)
	}
	if strings.TrimPrefix(got, "v") != strings.TrimPrefix(want, "v") {
		return fmt.Errorf("the new cadenza reports version %q, not %q", got, want)
	}
	return nil
}

// removeOld removes the previous binary an earlier upgrade left behind.
func removeOld(exe string) error {
	if err := os.Remove(exe + OldSuffix); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("the previous cadenza left by an earlier upgrade, %s, is still in use or cannot be removed "+
			"(is another cadenza running?); close it or delete that file, then upgrade again: %w", exe+OldSuffix, err)
	}
	return nil
}
