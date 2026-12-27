// A server install-server.sh runs without a service manager, in a container or
// WSL: an upgrade restarts it with the script the installer left for that.
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// backgroundMark is the line of server.sh that says install-server.sh wrote it.
const backgroundMark = "# Written by install-server.sh for a cadenza-server without a service manager.\n"

// background is the server.sh that starts and stops this binary, "" without one.
func (u upgrader) background() string {
	for _, dir := range settingsDirs() {
		path, err := filepath.Abs(filepath.Join(dir, "background", "server.sh"))
		if err != nil {
			continue
		}
		text, err := os.ReadFile(path)
		if err == nil && strings.Contains(string(text), backgroundMark) && u.startedBy(string(text)) {
			return path
		}
	}
	return ""
}

// startedBy reports whether script, a server.sh, starts this binary.
func (u upgrader) startedBy(script string) bool {
	_, rest, _ := strings.Cut(script, "\nserver='")
	word, _, ok := strings.Cut(rest, "'\n")
	exe := strings.ReplaceAll(word, `'\''`, "'")
	if full, err := filepath.EvalSymlinks(exe); err == nil {
		exe = full
	}
	return ok && exe == u.exe
}

// installed reports whether install-server.sh set up what runs this binary.
func (u upgrader) installed() bool {
	name, _ := u.serviceRestart()
	return name != "" || u.background() != ""
}

// runsInBackground reports whether script started a server that still runs.
func (u upgrader) runsInBackground(ctx context.Context, script string) bool {
	return u.run(ctx, "sh", "-c", `[ -n "$(sh "$1" pid)" ]`, "sh", script) == nil
}

// restartLine is the command that starts the server again with script.
func restartLine(script string) string { return "sh " + shellWord(script) + " restart" }

// sayRestart says how to run version want when no server was found that this
// command may restart: one started by hand is left alone.
func (u upgrader) sayRestart(ctx context.Context, want, script string) {
	line := ""
	if script != "" {
		line = restartLine(script)
	} else if _, err := os.Stat(serviceFile(u.goos, u.home)); err != nil {
		line = u.startByHand()
	}
	ctx, cancel := context.WithTimeout(ctx, startWait)
	defer cancel()
	if got, err := u.answering(ctx); line != "" && err == nil && strings.TrimPrefix(got, "v") != want {
		fmt.Fprintf(u.out, "v%s still runs, and this command did not start it: stop it first.\n", strings.TrimPrefix(got, "v"))
	}
	fmt.Fprintf(u.out, "Restart cadenza-server to run v%s.\n", want)
	if line != "" {
		fmt.Fprintf(u.out, "Start it with:\n  %s\n", line)
	}
}

// startByHand is the command install-server.sh gives to start a server that
// is no service, "" without its settings.
func (u upgrader) startByHand() string {
	f, err := openSettings()
	if err != nil || f == nil {
		return ""
	}
	defer f.Close()
	settings, err := filepath.Abs(f.Name())
	if err != nil {
		return ""
	}
	return fmt.Sprintf("(set -a; . %s; set +a; exec %s)", shellWord(settings), shellWord(u.exe))
}
