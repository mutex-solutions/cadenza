package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/selfupdate"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

const upgradeHelp = `usage: cadenza-server upgrade [--check] [--version V]

Replaces this cadenza-server with the latest release (or --version V) after
checking the release's signature and the download's checksum, then restarts
the server install-server.sh set up. --check only reports, and names the
command that backs up this server and the one that updates it. A version older
than this one is installed only when --version names it. Releases before
v0.3.5 have no signature and install on their checksum alone. A new version may update the
database when it starts, so back up first. Homebrew and Docker installs print
the commands that upgrade them instead.
`

// backupsDoc explains backups; an upgrade's database changes are one-way.
const backupsDoc = "https://mutex.solutions/docs/cadenza/self-host/backups-and-restore/"

// reinstall installs the latest cadenza-server over this one.
const reinstall = "curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install-server.sh | sh"

// image is the server's container image.
const image = "ghcr.io/mutex-solutions/cadenza"

// launchdLabel is the agent install-server.sh writes on macOS.
const launchdLabel = "solutions.mutex.cadenza-server"

// upgrader is what `cadenza-server upgrade` needs from the machine; tests
// replace each part.
type upgrader struct {
	version  string
	releases selfupdate.Source
	exe      string
	goos     string
	goarch   string
	probe    selfupdate.Probe
	// schemas are the database schemas the program at path has, "" when it
	// does not tell.
	schemas  func(ctx context.Context, path string) string
	home     string // where the user's service files live
	inDocker bool
	run      func(ctx context.Context, name string, args ...string) error
	// answering is the version of the server that answers for the service.
	answering func(ctx context.Context) (string, error)
	out       io.Writer
}

func defaultUpgrader() (upgrader, error) {
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		return upgrader{}, fmt.Errorf("find the running cadenza-server: %w", err)
	}
	home, _ := os.UserHomeDir()
	return upgrader{
		version:  Version,
		releases: selfupdate.Source{HTTP: &http.Client{Timeout: 5 * time.Minute}, BaseURL: selfupdate.DefaultReleases, Signer: selfupdate.ReleaseSigner()},
		exe:      exe, goos: runtime.GOOS, goarch: runtime.GOARCH, probe: binaryVersion, schemas: binarySchemas, home: home,
		inDocker: inContainer(exe), answering: serviceVersion, out: os.Stdout,
		run: func(ctx context.Context, name string, args ...string) error {
			return exec.CommandContext(ctx, name, args...).Run()
		},
	}, nil
}

// inContainer reports whether this server runs in a container: Docker and
// Podman leave a marker file, and the image keeps the binary at the root.
func inContainer(exe string) bool {
	for _, p := range []string{"/.dockerenv", "/run/.containerenv"} {
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	return exe == "/cadenza-server"
}

// binaryVersion runs `<path> version`: "cadenza-server <version>".
func binaryVersion(ctx context.Context, path string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "version").Output()
	if err != nil {
		return "", err
	}
	return selfupdate.ParseVersion(out)
}

type upgradeFlags struct {
	check   bool
	version string
}

func parseUpgradeFlags(args []string) (upgradeFlags, error) {
	var f upgradeFlags
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--check":
			f.check = true
		case a == "--version" && i+1 < len(args):
			i++
			f.version = args[i]
		case strings.HasPrefix(a, "--version="):
			f.version = strings.TrimPrefix(a, "--version=")
		default:
			return f, errors.New("usage: cadenza-server upgrade [--check] [--version V]")
		}
	}
	if f.version != "" && !spec.ValidVersion(f.version) {
		return f, fmt.Errorf("--version %q is not a release version; pass one such as 0.3.0", f.version)
	}
	f.version = strings.TrimPrefix(f.version, "v")
	return f, nil
}

// upgradeCommand needs no configuration: it replaces the binary, not the data.
func upgradeCommand(args []string) error {
	if wantsHelp(args) {
		fmt.Print(upgradeHelp)
		return nil
	}
	u, err := defaultUpgrader()
	if err != nil {
		return err
	}
	return runUpgrade(context.Background(), u, args)
}

func runUpgrade(ctx context.Context, u upgrader, args []string) error {
	err := u.upgrade(ctx, args)
	var cert *tls.CertificateVerificationError
	if errors.As(err, &cert) {
		return fmt.Errorf("check this computer’s clock and trusted certificates before trying again: %w", err)
	}
	return err
}

func (u upgrader) upgrade(ctx context.Context, args []string) error {
	f, err := parseUpgradeFlags(args)
	if err != nil {
		return err
	}
	if m, ok := selfupdate.ManagedBy(u.exe, "cadenza-server"); ok {
		return fmt.Errorf("cadenza-server was installed by %s, so %s upgrades it. A new version may update the database when it starts: back up first (%s), then run: %s", m.Name, m.Name, backupsDoc, managedCommand(m))
	}
	if !f.check {
		selfupdate.RemoveLeftovers(u.exe)
	}
	want := f.version
	if want == "" {
		if want, err = u.releases.Latest(ctx); err != nil {
			return fmt.Errorf("the release page is unreachable (%w); check the network and try again", err)
		}
	}
	current := strings.TrimPrefix(u.version, "v")
	switch {
	case current == want:
		fmt.Fprintf(u.out, "cadenza-server v%s is the latest release.\n", current)
		return nil
	case f.version == "" && spec.ValidVersion(current) && spec.ReleaseOlder(want, current):
		fmt.Fprintf(u.out, "cadenza-server v%s is newer than the latest release (v%s); pass --version to install an older one.\n", current, want)
		return nil
	case u.inDocker && !u.installed():
		return dockerUpgrade(u.out, current, want, f.check)
	case f.check:
		u.sayHow(current, want, f.version != "")
		return nil
	}
	return u.install(ctx, current, want)
}

// sayHow is what --check prints when release want can be installed: the backup
// comes before the upgrade. named says that --version asked for want.
func (u upgrader) sayHow(current, want string, named bool) {
	can, then := "can be updated to", "Then update"
	if olderThan(want, current) {
		can, then = "can be replaced with the older", "Then replace it"
	}
	fmt.Fprintf(u.out, "cadenza-server v%s %s v%s.\n", current, can, want)
	u.sayBackup(current, want, "may update")
	command := "cadenza-server upgrade"
	if named {
		command += " --version " + want
	}
	fmt.Fprintf(u.out, "%s: %s\n", then, command)
}

// sayBackup says what want does to the database and names the command that
// backs up this server. An older version updates nothing: it doesn't start on
// a database that the newer one updated.
func (u upgrader) sayBackup(current, want, does string) {
	if olderThan(want, current) {
		fmt.Fprintf(u.out, "%s To keep what is there now, back it up first: %s (%s)\n", noWayBack(current, want), u.backupCommand(), backupsDoc)
		return
	}
	fmt.Fprintf(u.out, "v%s %s the database when it starts. Back it up first if you have not: %s (%s)\n", want, does, u.backupCommand(), backupsDoc)
}

// olderThan reports whether release want is older than current, which may be a
// build from a commit after a release: that release is older than it too.
func olderThan(want, current string) bool {
	last := spec.ReleaseOf(current)
	return spec.ValidVersion(last) && (spec.ReleaseOlder(want, last) || last != current && want == strings.TrimPrefix(last, "v"))
}

// refuses says that the older version want doesn't start on current's data.
func refuses(current, want string) string {
	return fmt.Sprintf("v%s is older than v%s: it will not start on a database v%[2]s has already updated", want, current)
}

// noWayBack is the same, with what to do about it.
func noWayBack(current, want string) string {
	return fmt.Sprintf("%s; restore a backup v%s made instead (%s).", refuses(current, want), want, goBackDoc)
}

// install downloads release want, swaps it in and restarts the service.
func (u upgrader) install(ctx context.Context, current, want string) error {
	if err := selfupdate.CheckWritable(u.exe); err != nil {
		return fmt.Errorf("cannot replace %s (%w); run it as a user who may write to %s, for example with sudo", u.exe, err, filepath.Dir(u.exe))
	}
	binary, err := fetchServer(ctx, u.releases, want, u.goos, u.goarch)
	if err != nil {
		return err
	}
	sameData := false
	if err := selfupdate.Install(ctx, u.exe, binary, want, u.sayingChanges(current, want, &sameData)); err != nil {
		return fmt.Errorf("install cadenza-server v%s: %w (your cadenza-server was left as it was)", want, err)
	}
	fmt.Fprintf(u.out, "Updated cadenza-server v%s → v%s\n", current, want)
	return u.restart(ctx, current, want, sameData)
}

// fetchServer returns the cadenza-server program of release want once the
// release's signature and the archive's checksum are right.
func fetchServer(ctx context.Context, rel selfupdate.Source, want, goos, goarch string) ([]byte, error) {
	name := selfupdate.AssetName("cadenza-server", goos, goarch)
	sums, err := rel.SignedChecksums(ctx, "v"+want)
	if err != nil {
		return nil, checksumsError(rel, want, err)
	}
	archive, err := rel.Download(ctx, "v"+want, name)
	if errors.Is(err, selfupdate.ErrNotFound) {
		return nil, fmt.Errorf("release v%s has no cadenza-server for %s/%s", want, goos, goarch)
	}
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", name, err)
	}
	if err := selfupdate.Verify(archive, name, sums); err != nil {
		return nil, fmt.Errorf("the download does not match the release's checksums.txt (%w); nothing was changed", err)
	}
	return selfupdate.Extract(archive, "cadenza-server", goos)
}

// checksumsError says why release want's checksums could not be trusted.
func checksumsError(rel selfupdate.Source, want string, err error) error {
	const report = "nothing was changed. Do not install it another way; report it at https://github.com/mutex-solutions/cadenza/issues"
	switch {
	case errors.Is(err, selfupdate.ErrNotFound):
		return fmt.Errorf("there is no release v%s; pick one from %s", want, rel.BaseURL)
	case errors.Is(err, selfupdate.ErrUnsigned):
		return fmt.Errorf("release v%s has no signature (%s); %s", want, selfupdate.SignatureName, report)
	case errors.Is(err, selfupdate.ErrUnknownSigner):
		return fmt.Errorf("this cadenza-server is too old to check the signature of release v%s; nothing was changed. Install it again: %s", want, reinstall)
	case errors.Is(err, selfupdate.ErrBadSignature):
		return fmt.Errorf("the signature of release v%s is wrong (%w); %s", want, err, report)
	}
	return fmt.Errorf("the release page is unreachable (%w); check the network and try again", err)
}

// restart restarts what install-server.sh started with this binary and waits
// until version want answers, or says how to restart the server. sameData says
// that want changes nothing in current's database.
func (u upgrader) restart(ctx context.Context, current, want string, sameData bool) error {
	name, args := u.serviceRestart()
	what, command := "the cadenza-server service", name+" "+strings.Join(args, " ")
	if name == "" {
		script := u.background()
		if script == "" || !u.runsInBackground(ctx, script) {
			u.sayRestart(ctx, want, script)
			return nil
		}
		name, args = "sh", []string{script, "restart"}
		what, command = "the server in the background", restartLine(script)
	}
	err := u.run(ctx, name, args...)
	if err != nil && name == "launchctl" && u.run(ctx, name, "print", launchdDomain()+"/"+launchdLabel) != nil {
		// It was stopped with "launchctl bootout", and launchd no longer knows it.
		err = u.run(ctx, name, "bootstrap", launchdDomain(), serviceFile(u.goos, u.home))
		command = u.launchdStart()
	}
	if err != nil {
		return fmt.Errorf("cadenza-server v%s is installed, but restarting %s failed (%w); run: %s", want, what, err, command)
	}
	if err := u.awaitVersion(ctx, want); err != nil {
		return u.notRunning(current, want, sameData, err)
	}
	fmt.Fprintf(u.out, "Restarted %s: v%s is running.\n", what, want)
	return nil
}

// serviceRestart is the command that restarts the service running this
// binary: the systemd user unit or launchd agent install-server.sh wrote.
func (u upgrader) serviceRestart() (string, []string) {
	if !runsThis(serviceFile(u.goos, u.home), u.exe) {
		return "", nil
	}
	if u.goos == "darwin" {
		return "launchctl", []string{"kickstart", "-k", launchdDomain() + "/" + launchdLabel}
	}
	return "systemctl", []string{"--user", "restart", "cadenza-server.service"}
}

// launchdDomain is where launchd keeps this user's agents.
func launchdDomain() string { return fmt.Sprintf("gui/%d", os.Getuid()) }

// launchdStart is the command that starts the agent after a bootout.
func (u upgrader) launchdStart() string {
	return "launchctl bootstrap " + launchdDomain() + " " + shellWord(serviceFile(u.goos, u.home))
}

// serviceFile is where install-server.sh writes the user service.
func serviceFile(goos, home string) string {
	if goos == "darwin" {
		return filepath.Join(home, "Library", "LaunchAgents", launchdLabel+".plist")
	}
	cfg := os.Getenv("XDG_CONFIG_HOME")
	if cfg == "" {
		cfg = filepath.Join(home, ".config")
	}
	return filepath.Join(cfg, "systemd", "user", "cadenza-server.service")
}

// runsThis reports whether the service file at path starts exe.
func runsThis(path, exe string) bool {
	b, err := os.ReadFile(path)
	return err == nil && strings.Contains(string(b), exe)
}

func managedCommand(m selfupdate.Manager) string {
	if m.Name == "Homebrew" {
		return m.Command + " && brew services restart cadenza-server"
	}
	return m.Command
}

// dockerUpgrade explains how to upgrade a server in a container: the image
// is replaced, not the binary inside it.
func dockerUpgrade(w io.Writer, current, want string, check bool) error {
	data := fmt.Sprintf("v%s may update the database when it starts: back up first (%s).", want, backupsDoc)
	if olderThan(want, current) {
		data = noWayBack(current, want)
	}
	fmt.Fprintf(w, `cadenza-server runs in a container, so the image is updated, not this binary.
%[2]s
With Docker Compose (deploy/compose), in the folder with your compose file:
  sed -i 's/^CADENZA_VERSION=.*/CADENZA_VERSION=v%[1]s/' .env   # only if .env pins a version
  docker compose pull && docker compose up -d
With docker run:
  docker pull %[3]s:v%[1]s
  then remove the container and start it again from that image with the same options and volume.
`, want, data, image)
	if check {
		return nil
	}
	return errors.New("nothing was changed here; run the commands above on the host")
}
