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
		Releases: selfupdate.Source{HTTP: &http.Client{Timeout: 5 * time.Minute}, BaseURL: selfupdate.DefaultReleases},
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
	exe, err := a.Self.Executable()
	if err != nil {
		return kernel.Internal(err, "find the running cadenza")
	}
	if m, ok := selfupdate.ManagedBy(exe, "cadenza"); ok {
		return kernel.Conflict("cadenza was installed by %s, so %s upgrades it", m.Name, m.Name).WithFix("%s", m.Command)
	}
	want := strings.TrimPrefix(f.str("version"), "v")
	if want != "" && !spec.ValidVersion(want) {
		return kernel.Invalid("--version %q is not a release version", f.str("version")).WithFix("pass a version such as 0.2.1")
	}
	if want == "" {
		if want, err = a.Self.Releases.Latest(ctx); err != nil {
			return releasesUnreachable(err)
		}
	}
	current, _, pre := strings.Cut(strings.TrimPrefix(a.Version, "v"), "-")
	target, _, _ := strings.Cut(want, "-")
	available := spec.VersionOlder(current, target) || (pre && current == want)
	out := map[string]any{"cadenza": a.Version, "latest": want, "update_available": available}
	if f.bool("check") || !available {
		out["upgraded"] = false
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

// fetchRelease fetches release want's archive for this machine and returns the
// program inside it, once the archive matches the release's checksums.
func (a *App) fetchRelease(ctx context.Context, want string) ([]byte, error) {
	name := selfupdate.AssetName("cadenza", a.Self.GOOS, a.Self.GOARCH)
	sums, err := a.Self.Releases.Download(ctx, want, "checksums.txt")
	if errors.Is(err, selfupdate.ErrNotFound) {
		return nil, kernel.NotFound("there is no release %s", want).WithFix("pick a version from %s", a.Self.Releases.BaseURL)
	}
	if err != nil {
		return nil, releasesUnreachable(err)
	}
	archive, err := a.Self.Releases.Download(ctx, want, name)
	if errors.Is(err, selfupdate.ErrNotFound) {
		return nil, kernel.NotFound("release %s has no build for %s/%s", want, a.Self.GOOS, a.Self.GOARCH)
	}
	if err != nil {
		return nil, releasesUnreachable(err)
	}
	if err := selfupdate.Verify(archive, name, selfupdate.Checksums(sums)); err != nil {
		return nil, kernel.Conflict("the download does not match the release's checksums.txt (%v); nothing was changed", err).
			WithFix("try again later; if it keeps failing, report it at https://github.com/mutex-solutions/cadenza/issues")
	}
	binary, err := selfupdate.Extract(archive, "cadenza", a.Self.GOOS)
	if err != nil {
		return nil, kernel.Internal(err, "unpack cadenza %s", want)
	}
	return binary, nil
}

func releasesUnreachable(err error) error {
	return &kernel.Error{Kind: kernel.KindUnavailable, Msg: "the release page is unreachable", Err: err,
		Fix: "check the network and try again, or reinstall: " + spec.ReinstallHint}
}
