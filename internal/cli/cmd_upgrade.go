package cli

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/cli/prepare"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/selfupdate"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Self is what `cadenza upgrade` needs from the machine: where releases
// are, which binary is running, and how to run a binary to ask its version.
// Tests point it at a fake release and a fake binary.
type Self struct {
	Releases   selfupdate.Source
	Executable func() (string, error)
	Probe      selfupdate.Probe
	GOOS       string
	GOARCH     string
}

// probeTimeout bounds running the new binary's `version`.
const probeTimeout = 30 * time.Second

// noGuideRefreshEnv, set to 1, keeps a run from refreshing installed
// guides. The upgrade's probe sets it: if the new binary is then rolled
// back, the guides still match the one that stays.
const noGuideRefreshEnv = "CADENZA_NO_GUIDE_REFRESH"

func defaultSelf() Self {
	return Self{
		Releases: selfupdate.Source{HTTP: &http.Client{Timeout: 5 * time.Minute}, BaseURL: selfupdate.DefaultReleases, Signer: selfupdate.ReleaseSigner()},
		Executable: func() (string, error) {
			p, err := os.Executable()
			if err != nil {
				return "", err
			}
			return filepath.EvalSymlinks(p)
		},
		Probe: runVersion, GOOS: runtime.GOOS, GOARCH: runtime.GOARCH,
	}
}

// runVersion runs `<path> version`, which releases print as
// {"cadenza": "<version>"} or, for a person, as "cadenza <version>".
func runVersion(ctx context.Context, path string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "version")
	cmd.Env = append(os.Environ(), noGuideRefreshEnv+"=1")
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return selfupdate.ParseVersion(out)
}

func cmdUpgrade(ctx context.Context, a *App, args []string) error {
	f, err := parseCommandFlags("upgrade", args)
	if err != nil {
		return err
	}
	if err := noArgs(f, "upgrade"); err != nil {
		return err
	}
	exe, err := a.Self.Executable()
	if err != nil {
		return kernel.Internal(err, "find the running cadenza")
	}
	if m, ok := selfupdate.ManagedBy(exe, "cadenza"); ok {
		return kernel.Conflict("cadenza was installed by %s, so %s upgrades it", m.Name, m.Name).WithFix("%s", m.Command)
	}
	if !f.bool("check") {
		selfupdate.RemoveLeftovers(exe)
	}
	want, err := a.wantedRelease(ctx, f.str("version"))
	if err != nil {
		return err
	}
	available := spec.ReleaseOlder(a.Version, want)
	out := map[string]any{"cadenza": a.Version, "latest": want, "update_available": available}
	if f.bool("check") || !available {
		out["upgraded"] = false
		if !available {
			a.whyNoUpgrade(out, exe, want, f.str("version") != "")
		}
		return a.print(out)
	}
	if err := selfupdate.CheckWritable(exe); err != nil {
		return kernel.Forbidden("cannot replace %s: %v", exe, err).
			WithFix("run it as a user who may write to %s (for example: sudo cadenza upgrade), or reinstall: %s", filepath.Dir(exe), spec.ReinstallHint)
	}
	binary, err := a.fetchRelease(ctx, want)
	if err != nil {
		return err
	}
	if err := selfupdate.Install(ctx, exe, binary, want, a.Self.Probe); err != nil {
		return kernel.Internal(err, "install cadenza %s", want).WithFix("your cadenza was left as it was; reinstall: %s", spec.ReinstallHint)
	}
	return a.print(map[string]any{"cadenza": want, "upgraded": true, "from": a.Version, "path": exe})
}

// wantedRelease is the release --version names, or else the latest one.
func (a *App) wantedRelease(ctx context.Context, named string) (string, error) {
	if want := strings.TrimPrefix(named, "v"); want != "" {
		if !spec.ValidVersion(want) {
			return "", kernel.Invalid("--version %q is not a release version", named).WithFix("pass a version such as 0.2.1")
		}
		return want, nil
	}
	want, err := a.Self.Releases.Latest(ctx)
	if err != nil {
		return "", releasesUnreachable(err)
	}
	return want, nil
}

// whyNoUpgrade adds to out why release want isn't installed over this one,
// and for an older one that was named how to get it in place of the program exe.
func (a *App) whyNoUpgrade(out map[string]any, exe, want string, named bool) {
	have := strings.TrimPrefix(a.Version, "v")
	switch {
	case have == want:
		out["reason"] = "this cadenza is already " + want
	case !spec.ReleaseOlder(want, a.Version):
		out["reason"] = "this cadenza (" + have + ") is not a release, so upgrade can't tell if " + want + " is newer"
	default:
		out["reason"] = want + " is older than this cadenza (" + have + "), and upgrade installs only newer ones"
		if named {
			install, name := installOlder(a.Self.GOOS, filepath.Dir(exe), want)
			out["next"] = "run `" + install + "` to install " + want + " anyway, as " + filepath.Join(filepath.Dir(exe), name)
		}
	}
}

// powerShellQuotes doubles every character that ends a 'string' in PowerShell,
// which takes the curly quotes for it too.
var powerShellQuotes = strings.NewReplacer("'", "''", "\u2018", "\u2018\u2018", "\u2019", "\u2019\u2019", "\u201a", "\u201a\u201a", "\u201b", "\u201b\u201b")

// installOlder is the command that installs release version into dir, and the
// name its program gets there. Without dir the installer may choose another
// cadenza; on Windows the settings last as long as the shell, so they are put back.
func installOlder(goos, dir, version string) (command, program string) {
	const repo = "https://raw.githubusercontent.com/mutex-solutions/cadenza/main/"
	if goos != "windows" {
		return "curl -fsSL " + repo + "install.sh | CADENZA_VERSION=v" + version + " CADENZA_INSTALL_DIR=" + prepare.ShellQuote(dir) + " sh", "cadenza"
	}
	return `& { $v, $d = $env:CADENZA_VERSION, $env:CADENZA_INSTALL_DIR; try { $env:CADENZA_VERSION = 'v` + version +
		`'; $env:CADENZA_INSTALL_DIR = '` + powerShellQuotes.Replace(dir) + `'; irm ` + repo +
		`install.ps1 | iex } finally { $env:CADENZA_VERSION, $env:CADENZA_INSTALL_DIR = $v, $d } }`, "cadenza.exe"
}

// fetchRelease fetches release want's archive for this machine and returns the
// program inside it, once the release's signature and the archive's checksum
// are right.
func (a *App) fetchRelease(ctx context.Context, want string) ([]byte, error) {
	name := selfupdate.AssetName("cadenza", a.Self.GOOS, a.Self.GOARCH)
	sums, err := a.Self.Releases.SignedChecksums(ctx, want)
	if err != nil {
		return nil, a.checksumsError(want, err)
	}
	archive, err := a.Self.Releases.Download(ctx, want, name)
	if errors.Is(err, selfupdate.ErrNotFound) {
		return nil, kernel.NotFound("release %s has no build for %s/%s", want, a.Self.GOOS, a.Self.GOARCH)
	}
	if err != nil {
		return nil, releasesUnreachable(err)
	}
	if err := selfupdate.Verify(archive, name, sums); err != nil {
		return nil, kernel.Conflict("the download does not match the release's checksums.txt (%v); nothing was changed", err).
			WithFix("try again later; if it keeps failing, report it at https://github.com/mutex-solutions/cadenza/issues")
	}
	binary, err := selfupdate.Extract(archive, "cadenza", a.Self.GOOS)
	if err != nil {
		return nil, kernel.Internal(err, "unpack cadenza %s", want)
	}
	return binary, nil
}

// checksumsError says why release want's checksums could not be trusted.
func (a *App) checksumsError(want string, err error) error {
	const report = "do not install it another way; report it at https://github.com/mutex-solutions/cadenza/issues"
	switch {
	case errors.Is(err, selfupdate.ErrNotFound):
		return kernel.NotFound("there is no release %s", want).WithFix("pick a version from %s", a.Self.Releases.BaseURL)
	case errors.Is(err, selfupdate.ErrUnsigned):
		return kernel.Conflict("release %s has no signature (%s); nothing was changed", want, selfupdate.SignatureName).WithFix(report)
	case errors.Is(err, selfupdate.ErrUnknownSigner):
		return kernel.Conflict("this cadenza is too old to check the signature of release %s; nothing was changed", want).
			WithFix("reinstall: %s", spec.ReinstallHint)
	case errors.Is(err, selfupdate.ErrBadSignature):
		return kernel.Conflict("the signature of release %s is wrong (%v); nothing was changed", want, err).WithFix(report)
	}
	return releasesUnreachable(err)
}

func releasesUnreachable(err error) error {
	return &kernel.Error{Kind: kernel.KindUnavailable, Msg: "the release page is unreachable", Err: err,
		Fix: "check the network and try again, or reinstall: " + spec.ReinstallHint}
}
