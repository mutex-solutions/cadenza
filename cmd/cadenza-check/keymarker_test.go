package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestKeyMarkerFailsOnlyWhereTheKeyIs(t *testing.T) {
	const key = "npm_MADEUP0marker0of0a0key0that0opens0nothing"
	dir := t.TempDir()
	for name, text := range map[string]string{"key": key + "\n", "log/clean": "nothing", "bad/log": "it was " + key} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	at := func(name string) string { return filepath.Join(dir, name) }
	if err := os.Mkdir(at("empty"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args []string
		code int
	}{
		{[]string{"-key", at("key"), at("log")}, 0},
		{[]string{"-key", at("key"), at("log"), at("bad")}, 1},
		{[]string{"-key", at("key"), at("empty")}, 1},
		{[]string{"-key", at("key")}, 1},
		{[]string{at("log")}, 1},
	} {
		var out, errOut bytes.Buffer
		if code := run(append([]string{"key-marker"}, c.args...), &out, &errOut); code != c.code || strings.Contains(out.String()+errOut.String(), key[:20]) {
			t.Errorf("%q: exit %d, want %d: %s%s", c.args, code, c.code, &out, &errOut)
		}
	}
}
