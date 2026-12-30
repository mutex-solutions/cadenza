// After an upgrade restarts the service: whether the new version runs, and
// what to do when it doesn't.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/app"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// startWait is how long an upgrade waits for the new version to answer.
const startWait = 30 * time.Second

// serviceVersion asks the server the installer's settings describe for its
// version. Settings in this shell are for servers started by hand, so they
// don't count.
func serviceVersion(ctx context.Context) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	f, err := openServiceSettings(runtime.GOOS, home)
	if err != nil {
		return "", err
	}
	if f == nil {
		return "", errors.New("the settings install-server.sh wrote are not there")
	}
	defer f.Close()
	settings, err := readSettings(f)
	if err != nil {
		return "", err
	}
	if err := absoluteData(settings, f.Name()); err != nil {
		return "", err
	}
	cfg, err := app.LoadConfig(func(key string) string { return settings[key] })
	if err != nil {
		return "", err
	}
	cfg.SavedListen()
	if cfg.Addr == "" {
		return "", errors.New("the server has no port yet")
	}
	v, err := httpVersion(ctx, "http://"+loopbackAddr(cfg.Addr))
	return v.Server, err
}

// awaitVersion waits until version want answers. Another version that answers
// is not it: the old server may still be there.
func (u upgrader) awaitVersion(ctx context.Context, want string) error {
	fmt.Fprintf(u.out, "Waiting up to %d seconds for cadenza-server v%s to answer.\n", int(startWait.Seconds()), want)
	ctx, cancel := context.WithTimeout(ctx, startWait)
	defer cancel()
	for {
		got, err := u.answering(ctx)
		if err == nil {
			if strings.TrimPrefix(got, "v") == want {
				return nil
			}
			err = fmt.Errorf("%s answers instead", answered(got))
		} else {
			err = fmt.Errorf("cannot tell which version is running: %w", err)
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(250 * time.Millisecond):
		}
	}
}

// answered names the version a server gave as its own. Anything may answer at
// that address, so only a version is printed.
func answered(v string) string {
	switch {
	case v == "dev":
		return "a development build"
	case spec.ValidVersion(spec.ReleaseOf(v)):
		return "v" + strings.TrimPrefix(v, "v")
	}
	return "another version"
}

// notRunning says that version want didn't answer (why), where the log is and
// how to go back to version old. sameData says that want changes nothing in
// old's database, so that isn't why.
func (u upgrader) notRunning(old, want string, sameData bool, why error) error {
	log, stop, start := "journalctl --user -u cadenza-server", "systemctl --user stop cadenza-server", "systemctl --user start cadenza-server"
	if u.goos == "darwin" {
		log = filepath.Join(u.home, "Library", "Logs", "cadenza-server.log")
		stop = "launchctl bootout " + launchdDomain() + "/" + launchdLabel
		start = u.launchdStart()
	}
	if name, _ := u.serviceRestart(); name == "" && u.background() != "" {
		script := u.background()
		log, stop, start = filepath.Join(filepath.Dir(script), "log"), "sh "+shellWord(script)+" stop", restartLine(script)
	}
	maybe := "It may still be updating the database. "
	switch {
	case sameData:
		maybe = ""
	case olderThan(want, old):
		maybe = refuses(old, want) + ". "
	}
	msg := fmt.Sprintf("cadenza-server v%s is installed and was restarted, but it did not answer within %d seconds (%v)\n"+
		"%sIts log says more: %s", want, int(startWait.Seconds()), why, maybe, log)
	if !spec.ValidVersion(old) {
		return errors.New(msg)
	}
	back := "cadenza-server upgrade --version " + old
	if !spec.ReleaseOlder(old, want) {
		return errors.New(msg + fmt.Sprintf("\nTo go back to v%s: %s", old, back))
	}
	// Only this version's program knows open-links, so it stays beside the old one's.
	kept := u
	kept.exe = u.exe + "-v" + want
	msg += fmt.Sprintf("\nTo go back to v%s, keep this version's program first:\n  cp %s %s\n  %s\n"+
		"If v%s already updated the database, v%[1]s also needs the backup you made before. Restoring it opens again the links and accounts people closed and can let people back into shared artifacts. "+
		"Keep the list private and close access before the server starts", old, shellWord(u.exe), shellWord(kept.exe), back, want)
	links := "<full path for open-links.json>"
	if restore := u.restoreCommand(); restore != "" {
		msg += ":\n  " + strings.Join([]string{stop, kept.withServiceSettings(`open-links save "$3"`, links), restore,
			kept.withServiceSettings(`open-links close "$3"`, links), start}, "\n  ") + "\nEach step is explained in " + goBackDoc
	} else {
		msg += ": " + goBackDoc + "\nAbout backups: " + backupsDoc
	}
	return errors.New(msg)
}

// restoreCommand restores a backup into the service's own data. It is ""
// without the service's settings.
func (u upgrader) restoreCommand() string {
	return u.withServiceSettings(`restore "$3" --force`, "<full path of the backup>")
}

// backupCommand backs up the data of the server that is upgraded: the
// service's own, or without a service for this binary the data this shell's
// settings name, as for the server started from it.
func (u upgrader) backupCommand() string {
	if u.installed() {
		if c := u.withServiceSettings(`backup "$3"`, "<full path for the backup>"); c != "" {
			return c
		}
	}
	return "cadenza-server backup <file>"
}

// withServiceSettings runs this binary with args, whose "$3" is file, on the
// service's own data: it starts with nothing of this shell or folder, which may
// be for another server, and takes the settings the service has, in the folder
// the service runs in. It is "" without those settings.
func (u upgrader) withServiceSettings(args, file string) string {
	f, err := openServiceSettings(u.goos, u.home)
	if err != nil || f == nil {
		return ""
	}
	defer f.Close()
	settings, err := filepath.Abs(f.Name())
	if err != nil {
		return ""
	}
	folder := `"$HOME"`
	if u.goos == "darwin" {
		folder = "/"
	}
	return fmt.Sprintf(`env -i HOME="$HOME" PATH="$PATH" sh -c 'cd %s && set -a && . "$1" && exec "$2" %s' sh %s %s %s`,
		folder, args, shellWord(settings), shellWord(u.exe), shellWord(file))
}

// shellWord quotes s as one word for sh.
func shellWord(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
