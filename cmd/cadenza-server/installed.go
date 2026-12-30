// Console commands can use the settings written by install-server.sh.
package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func consoleEnv() (func(string) string, error) {
	if os.Getenv("CADENZA_DATA_DIR") != "" || os.Getenv("CADENZA_DATABASE") != "" {
		return os.Getenv, nil
	}
	// Don't redirect commands meant for a server started here by hand.
	if _, err := os.Stat("data/cadenza.db"); !errors.Is(err, os.ErrNotExist) {
		return os.Getenv, err
	}
	f, err := openSettings()
	if f == nil {
		return os.Getenv, err
	}
	defer f.Close()
	settings, err := readSettings(f)
	if err != nil {
		return nil, err
	}
	if err := absoluteData(settings, f.Name()); err != nil {
		return nil, err
	}
	return func(key string) string {
		if v := os.Getenv(key); v != "" {
			return v
		}
		return settings[key]
	}, nil
}

// settingsDirs are the folders the installer's settings may be in.
func settingsDirs() []string {
	var dirs []string
	if dir := os.Getenv("CADENZA_CONFIG_DIR"); dir != "" {
		dirs = append(dirs, dir)
	}
	base := os.Getenv("XDG_CONFIG_HOME")
	if home, err := os.UserHomeDir(); base == "" && err == nil {
		base = filepath.Join(home, ".config")
	}
	if base != "" {
		dirs = append(dirs, filepath.Join(base, "cadenza-server"))
	}
	return dirs
}

// openSettings opens the installer's settings file, nil when there is none.
// CADENZA_CONFIG_DIR may be set for the CLI alone, so the usual place is
// tried after it.
func openSettings() (*os.File, error) {
	for _, dir := range settingsDirs() {
		f, err := os.OpenInRoot(dir, "env")
		if !errors.Is(err, os.ErrNotExist) {
			return f, err
		}
	}
	return nil, nil
}

// openServiceSettings opens the settings file the installed service reads. This
// shell may name another server's, so it only counts when the service's file
// names none.
func openServiceSettings(goos, home string) (*os.File, error) {
	if path := serviceSettings(goos, home); path != "" {
		return os.Open(path)
	}
	return openSettings()
}

// serviceSettings is the settings file named in the service file
// install-server.sh wrote, "" without a full path there.
func serviceSettings(goos, home string) string {
	b, err := os.ReadFile(serviceFile(goos, home))
	if err != nil {
		return ""
	}
	from, to := "\nEnvironmentFile=", "\n"
	if goos == "darwin" {
		// sh gets it as the argument after the command it runs.
		from, to = `exec "$1" serve</string>`, "</string>\n"
	}
	_, rest, _ := strings.Cut(string(b), from)
	path, _, ok := strings.Cut(rest, to)
	if goos == "darwin" {
		path = strings.TrimPrefix(strings.TrimSpace(path), "<string>")
		// install-server.sh writes these three as XML (plist_text).
		path = strings.NewReplacer("&amp;", "&", "&lt;", "<", "&gt;", ">").Replace(path)
	} else {
		path = strings.ReplaceAll(strings.TrimSpace(path), "%%", "%")
	}
	if !ok || !filepath.IsAbs(path) {
		return ""
	}
	return path
}

func readSettings(f *os.File) (map[string]string, error) {
	settings := make(map[string]string)
	s := bufio.NewScanner(f)
	for line := 1; s.Scan(); line++ {
		text := strings.TrimSpace(s.Text())
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		key, value, ok := strings.Cut(text, "=")
		if !ok {
			return nil, fmt.Errorf("%s:%d: expected NAME=value", f.Name(), line)
		}
		value = strings.TrimSpace(value)
		if strings.HasPrefix(value, "'") || strings.HasPrefix(value, `"`) {
			if len(value) < 2 || value[len(value)-1] != value[0] {
				return nil, fmt.Errorf("%s:%d: unmatched quote", f.Name(), line)
			}
			value = value[1 : len(value)-1]
		}
		settings[strings.TrimSpace(key)] = value
	}
	if err := s.Err(); err != nil {
		return nil, err
	}
	if settings["CADENZA_DATA_DIR"] == "" {
		return nil, fmt.Errorf("%s: missing CADENZA_DATA_DIR", f.Name())
	}
	return settings, nil
}

// absoluteData resolves a relative data folder or SQLite path in the settings
// as the running service does, never from the folder the command runs in:
// that could hold another server's data.
func absoluteData(settings map[string]string, file string) error {
	for key, prefix := range map[string]string{"CADENZA_DATA_DIR": "", "CADENZA_DATABASE": "sqlite:"} {
		path, ok := strings.CutPrefix(settings[key], prefix)
		if !ok || path == "" || filepath.IsAbs(path) {
			continue
		}
		base, err := serviceDir(runtime.GOOS)
		if err != nil {
			return err
		}
		if base == "" {
			return fmt.Errorf("%s has a relative path in %s (%s), so this command can't tell which data to open; write the full path there", file, key, path)
		}
		settings[key] = prefix + filepath.Join(base, path)
	}
	return nil
}

// serviceDir is the folder the service install-server.sh set up runs in: home
// for a systemd user service, / for a launchd agent. It is "" without one.
func serviceDir(goos string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := home
	if goos == "darwin" {
		dir = "/"
	}
	if _, err := os.Stat(serviceFile(goos, home)); errors.Is(err, os.ErrNotExist) {
		return "", nil
	} else if err != nil {
		return "", err
	}
	return dir, nil
}
