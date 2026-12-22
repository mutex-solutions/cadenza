// Console commands can use the settings written by install-server.sh.
package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
	dir := os.Getenv("CADENZA_CONFIG_DIR")
	if dir == "" {
		base := os.Getenv("XDG_CONFIG_HOME")
		if base == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return os.Getenv, nil
			}
			base = filepath.Join(home, ".config")
		}
		dir = filepath.Join(base, "cadenza-server")
	}
	f, err := os.OpenInRoot(dir, "env")
	if errors.Is(err, os.ErrNotExist) {
		return os.Getenv, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	settings, err := readSettings(f)
	if err != nil {
		return nil, err
	}
	return func(key string) string {
		if v := os.Getenv(key); v != "" {
			return v
		}
		return settings[key]
	}, nil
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
