package cli

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Config is this machine's pairings, in <config dir>/config.json. Each
// server URL has its own pairing and its key in keys/<hash>.key, readable
// only by the user. The top-level fields name the most recent login and
// machine.key keeps its key for older CLIs.
type Config struct {
	Server      string             `json:"server,omitempty"`
	MachineID   string             `json:"machine_id,omitempty"`
	MachineName string             `json:"machine_name,omitempty"`
	Pairings    map[string]Pairing `json:"pairings,omitempty"`
}

// Pairing is one server's machine identity.
type Pairing struct {
	MachineID   string `json:"machine_id"`
	MachineName string `json:"machine_name"`
}

func (a *App) configDir() (string, error) {
	if a.ConfigDir != "" {
		return a.ConfigDir, nil
	}
	if d := a.Getenv("CADENZA_CONFIG_DIR"); d != "" {
		return d, nil
	}
	if d := a.Getenv("XDG_CONFIG_HOME"); d != "" {
		return filepath.Join(d, "cadenza"), nil
	}
	if a.Home != "" {
		return filepath.Join(a.Home, ".config", "cadenza"), nil
	}
	return "", kernel.Invalid("no config directory: HOME is not set").
		WithFix("set HOME, or set CADENZA_CONFIG_DIR to a directory you can write to")
}

func normalizeServer(server string) string {
	return strings.TrimRight(server, "/")
}

func serverKeyPath(dir, server string) string {
	return filepath.Join(dir, "keys", kernel.HashSecret(normalizeServer(server))[:32]+".key")
}

func readConfigFile(dir string) (*Config, error) {
	b, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

// loadConfig returns the pairing and machine key for the server picked by
// --server, CADENZA_SERVER or the last login. A server this machine is not
// paired with gets a clear error, never another pairing's keys.
func (a *App) loadConfig(serverOverride string) (*Config, string, error) {
	dir, err := a.configDir()
	if err != nil {
		return nil, "", err
	}
	raw, err := readConfigFile(dir)
	if err != nil {
		return nil, "", kernel.Invalid("%s is damaged", filepath.Join(dir, "config.json")).WithFix("run `cadenza login <server-url>` again")
	}
	if raw == nil {
		target := a.requestedServer(serverOverride)
		fix := "run `cadenza login <server-url>`"
		if target != "" {
			fix = "run `cadenza login " + target + "`"
		}
		return nil, "", kernel.Unauthorized("this machine is not paired with a Cadenza server").WithFix("%s", fix)
	}
	legacy := len(raw.Pairings) == 0
	pairings := raw.Pairings
	if legacy {
		pairings = map[string]Pairing{}
		if raw.Server != "" {
			pairings[normalizeServer(raw.Server)] = Pairing{MachineID: raw.MachineID, MachineName: raw.MachineName}
		}
	}
	target := a.requestedServer(serverOverride)
	if target == "" {
		target = normalizeServer(raw.Server)
	}
	pairing, ok := pairings[target]
	if !ok || target == "" {
		what := "a Cadenza server"
		fix := "run `cadenza login <server-url>`"
		if target != "" {
			what = target
			fix = "run `cadenza login " + target + "`"
		}
		return nil, "", kernel.Unauthorized("this machine is not paired with %s", what).WithFix("%s", fix)
	}
	var key []byte
	if legacy {
		key, err = os.ReadFile(filepath.Join(dir, "machine.key"))
	} else {
		key, err = os.ReadFile(serverKeyPath(dir, target))
	}
	if err != nil {
		return nil, "", kernel.Unauthorized("this machine's key for %s is missing", target).WithFix("run `cadenza login %s` again", target)
	}
	return &Config{Server: target, MachineID: pairing.MachineID, MachineName: pairing.MachineName},
		strings.TrimSpace(string(key)), nil
}

func (a *App) requestedServer(override string) string {
	if s := normalizeServer(override); s != "" {
		return s
	}
	return normalizeServer(a.Getenv("CADENZA_SERVER"))
}

func (a *App) writeServerKey(dir, server, key string) error {
	p := serverKeyPath(dir, server)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	return writeFileAtomic(p, []byte(strings.TrimSpace(key)+"\n"), 0o600)
}

func (a *App) saveConfig(c *Config, machineKey string) error {
	dir, err := a.configDir()
	if err != nil {
		return err
	}
	pairings := map[string]Pairing{}
	if old, err := readConfigFile(dir); err == nil && old != nil {
		if len(old.Pairings) > 0 {
			for server, p := range old.Pairings {
				pairings[normalizeServer(server)] = p
			}
		} else if old.Server != "" {
			oldServer := normalizeServer(old.Server)
			pairings[oldServer] = Pairing{MachineID: old.MachineID, MachineName: old.MachineName}
			if key, err := os.ReadFile(filepath.Join(dir, "machine.key")); err == nil {
				if err := a.writeServerKey(dir, oldServer, string(key)); err != nil {
					return err
				}
			}
		}
	}
	target := normalizeServer(c.Server)
	pairings[target] = Pairing{MachineID: c.MachineID, MachineName: c.MachineName}
	c.Server, c.Pairings = target, pairings
	if err := os.MkdirAll(filepath.Join(dir, "sessions"), 0o700); err != nil {
		return err
	}
	if err := a.writeServerKey(dir, target, machineKey); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := writeFileAtomic(filepath.Join(dir, "config.json"), b, 0o600); err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(dir, "machine.key"), []byte(strings.TrimSpace(machineKey)+"\n"), 0o600)
}

var unsafeChars = regexp.MustCompile(`[^A-Za-z0-9._-]`)

func (a *App) sessionKeyPath(server, agent, id string) (string, error) {
	dir, err := a.configDir()
	if err != nil {
		return "", err
	}
	name := unsafeChars.ReplaceAllString(agent+"__"+id, "_")
	if len(name) > 150 {
		name = name[:150] + "_" + kernel.HashSecret(name)[:16]
	}
	serverTag := kernel.HashSecret(normalizeServer(server))[:16]
	return filepath.Join(dir, "sessions", serverTag+"__"+name+".key"), nil
}

func (a *App) loadSessionKey(server, agent, id string) string {
	p, err := a.sessionKeyPath(server, agent, id)
	if err != nil {
		return ""
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func (a *App) saveSessionKey(server, agent, id, key string) error {
	p, err := a.sessionKeyPath(server, agent, id)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	return writeFileAtomic(p, []byte(key+"\n"), 0o600)
}

// writeFileAtomic writes via a temp file and rename, so a crash never leaves
// a half-written key.
func writeFileAtomic(path string, data []byte, perm fs.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
