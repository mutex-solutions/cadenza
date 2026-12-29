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

// managers are recognised by where they keep the binary (after symlinks);
// %s in a command is the program.
var managers = []struct {
	marker, name, command string
}{
	{"/Cellar/", "Homebrew", "brew upgrade %s"},
	{"/homebrew/", "Homebrew", "brew upgrade %s"},
	{"/linuxbrew/", "Homebrew", "brew upgrade %s"},
	{"/nix/store/", "Nix", "update it the way you installed it (nix profile upgrade, or your configuration)"},
	{"/scoop/apps/", "Scoop", "scoop update %s"},
}

// ManagedBy returns the package manager that installed exe, if any. Such a
// binary must be upgraded through its manager, which would otherwise undo
// the change or lose track of it.
func ManagedBy(exe, program string) (Manager, bool) {
	p := filepath.ToSlash(exe)
	for _, k := range managers {
		if strings.Contains(p, k.marker) {
			cmd := k.command
			if strings.Contains(cmd, "%s") {
				cmd = fmt.Sprintf(cmd, program)
			}
			return Manager{k.name, cmd}, true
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
	f, err := os.CreateTemp(filepath.Dir(exe), "."+name(exe)+"-upgrade-*")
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
	if err := expect(ctx, probe, tmp, want, name(exe)); err != nil {
		return errors.Join(err, os.Remove(tmp))
	}
	old := exe + OldSuffix
	if err := os.Rename(exe, old); err != nil {
		return errors.Join(fmt.Errorf("move the old %s aside: %w", name(exe), err), os.Remove(tmp))
	}
	if err := os.Rename(tmp, exe); err != nil {
		return errors.Join(fmt.Errorf("put the new %s in place: %w", name(exe), err), os.Rename(old, exe), os.Remove(tmp))
	}
	if err := expect(ctx, probe, exe, want, name(exe)); err != nil {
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
	f, err := os.CreateTemp(filepath.Dir(exe), fmt.Sprintf(".%s%s%d-*", name(exe), newFilePart, os.Getpid()))
	if err != nil {
		return "", fmt.Errorf("write the new %s: %w", name(exe), err)
	}
	tmp := f.Name()
	_, werr := f.Write(binary)
	if err := errors.Join(werr, f.Close(), os.Chmod(tmp, 0o755)); err != nil { //nolint:gosec // a program must be executable
		return "", errors.Join(fmt.Errorf("write the new %s: %w", name(exe), err), os.Remove(tmp))
	}
	return tmp, nil
}

func expect(ctx context.Context, probe Probe, path, want, program string) error {
	got, err := probe(ctx, path)
	if err != nil {
		return fmt.Errorf("the new %s does not run on this machine: %w", program, err)
	}
	if strings.TrimPrefix(got, "v") != strings.TrimPrefix(want, "v") {
		return fmt.Errorf("the new %s reports version %q, not %q", program, got, want)
	}
	return nil
}

// name is the program exe is: "cadenza" or "cadenza-server".
func name(exe string) string {
	return strings.TrimSuffix(filepath.Base(exe), ".exe")
}

// removeOld removes the previous binary an earlier upgrade left behind.
func removeOld(exe string) error {
	if err := os.Remove(exe + OldSuffix); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("the previous %s left by an earlier upgrade, %s, is still in use or cannot be removed "+
			"(is another %s running?); close it or delete that file, then upgrade again: %w", name(exe), exe+OldSuffix, name(exe), err)
	}
	return nil
}
