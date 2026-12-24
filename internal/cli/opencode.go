// The OpenCode plugin `cadenza setup` installs. OpenCode tells the commands
// its agent runs that they run in OpenCode, but not in which session; its
// plugins can add variables to them.

package cli

import (
	_ "embed"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

const (
	// opencodeEnv is set for every command OpenCode runs.
	opencodeEnv = "OPENCODE"
	// opencodeSessionEnv is what the plugin adds.
	opencodeSessionEnv = "CADENZA_OPENCODE_SESSION"

	opencodeSetup = "cadenza setup --agent opencode"
)

//go:embed opencode.js
var opencodePlugin string

// opencodePluginMark is the start of every version of the plugin. A file
// without it is not Cadenza's.
const opencodePluginMark = "// cadenza setup wrote this file"

// errNotOurs keeps setup away from a file of the same name it did not write.
var errNotOurs = errors.New("this file is not one Cadenza wrote, so it was left alone")

// opencodeConfig is OpenCode's own folder: the user's, or the project's.
func (a *App) opencodeConfig(dir string) string {
	if dir != "" {
		return filepath.Join(dir, ".opencode")
	}
	if d := a.Getenv("XDG_CONFIG_HOME"); d != "" {
		return filepath.Join(d, "opencode")
	}
	return filepath.Join(a.Home, ".config", "opencode")
}

func (a *App) opencodePluginPath(dir string) string {
	return filepath.Join(a.opencodeConfig(dir), "plugins", "cadenza.js")
}

// usesOpencode reports whether OpenCode is set up here: it runs this
// command, or it made its folder.
func (a *App) usesOpencode(dir string) bool {
	return a.Getenv(opencodeEnv) != "" || exists(a.opencodeConfig("")) || dir != "" && exists(a.opencodeConfig(dir))
}

// placePlugin writes the plugin to path unless another file is there.
func placePlugin(path string) (bool, error) {
	old, err := readIfExists(path)
	if err != nil {
		return false, err
	}
	if old != "" && !isOurPlugin(old) {
		return false, errNotOurs
	}
	return writeIfChanged(path, opencodePlugin)
}

// removePlugin deletes the plugin, never another file.
func removePlugin(path string) (bool, error) {
	text, err := readIfExists(path)
	if err != nil || !isOurPlugin(text) {
		return false, err
	}
	return true, os.Remove(path)
}

func isOurPlugin(text string) bool { return strings.HasPrefix(text, opencodePluginMark) }
