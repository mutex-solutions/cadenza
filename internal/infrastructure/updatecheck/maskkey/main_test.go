package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const showkey = `package main

import (
	"os"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/updatecheck"
)

func main() { updatecheck.Describe(os.Stdout, "0.4.0") }
`

// The way a release takes: the script derives the key, maskkey writes it, and
// a program built with it signs, with neither key readable in it. The checks
// of the release find a program without the key, with another and with one
// that can be read.
func TestAReleaseHoldsItsKeyMasked(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("no python3")
	}
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	const master = "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff" // of testdata/request.json
	script := func(master, tag, command, target string) (string, error) {
		cmd := exec.Command("python3", "-I", "scripts/update-check-key.py", command, target)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "UPDATE_CHECK_MASTER="+master, "GITHUB_REF_NAME="+tag, "GITHUB_OUTPUT="+filepath.Join(dir, "output"))
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	build := func(name string, source []byte) string {
		t.Helper()
		return buildWith(t, root, filepath.Join(dir, name), source)
	}
	file := filepath.Join(dir, "key")
	if out, err := script(master, "v0.4.0", "derive", file); err != nil {
		t.Fatal(out)
	}
	text, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	key, err := parseKey(text)
	if err != nil {
		t.Fatal(err)
	}
	if output, _ := os.ReadFile(filepath.Join(dir, "output")); string(output) != "secret=update_check_key="+file+"\n" {
		t.Errorf("step output %q", output)
	}
	first := source(key)
	if bytes.Equal(first, source(key)) {
		t.Error("two builds have the same bytes")
	}
	masked, none := build("masked", first), build("none", nil)
	plain := build("plain", []byte("package updatecheck\n\nfunc init() { signingKey = func() []byte { return []byte(plain) } }\n\nvar plain = "+
		quoted(key)+"\n"))
	for _, c := range []struct{ what, program, master, tag, problem string }{
		{"the release", masked, master, "v0.4.0", ""},
		{"a release without the secret", none, "", "v0.4.0", ""},
		{"the build lost the key", none, master, "v0.4.0", "does not sign with the key of this release"},
		{"another version", masked, master, "v0.4.1", "another version than the tag"},
		{"a key nobody asked for", masked, "", "v0.4.0", "must have no signing key"},
		{"a key that can be read", plain, master, "v0.4.0", "the key of the release as bytes is readable"},
	} {
		out, err := script(c.master, c.tag, "program", c.program)
		if (err == nil) != (c.problem == "") || !strings.Contains(out, c.problem) {
			t.Errorf("%s: %v\n%s", c.what, err, out)
		}
	}
}

// Without the secret a release goes on, ours too: it warns in the log and on
// the run's page, and has no key.
func TestAReleaseWithoutTheSecretGoesOn(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("no python3")
	}
	for _, repo := range []string{"mutex-solutions/cadenza", "somebody/cadenza"} {
		dir := t.TempDir()
		key, summary := filepath.Join(dir, "key"), filepath.Join(dir, "summary")
		cmd := exec.Command("python3", "-I", "../../../../scripts/update-check-key.py", "derive", key)
		cmd.Env = append(os.Environ(), "UPDATE_CHECK_MASTER=", "GITHUB_REF_NAME=v0.4.0", "GITHUB_REPOSITORY="+repo,
			"GITHUB_OUTPUT="+filepath.Join(dir, "output"), "GITHUB_STEP_SUMMARY="+summary)
		out, err := cmd.CombinedOutput()
		page, _ := os.ReadFile(summary)
		if err != nil || !strings.Contains(string(out), "::warning title=This release has no update check::") ||
			!strings.Contains(string(page), "the servers of v0.4.0 never ask") {
			t.Errorf("%s: %v\n%s\non the page: %s", repo, err, out, page)
		}
		if _, err := os.Stat(key); !os.IsNotExist(err) {
			t.Errorf("%s: there is a key file: %v", repo, err)
		}
	}
}

// quoted writes b as a Go string that the program keeps as it is.
func quoted(b []byte) string {
	var s strings.Builder
	s.WriteByte('"')
	for _, c := range b {
		s.WriteString(`\x`)
		s.WriteByte("0123456789abcdef"[c>>4])
		s.WriteByte("0123456789abcdef"[c&15])
	}
	s.WriteByte('"')
	return s.String()
}

// buildWith builds showkey at program, with source as its key file.
func buildWith(t *testing.T, root, program string, source []byte) string {
	t.Helper()
	write := func(file string, content []byte) string {
		path := program + "-" + file
		if err := os.WriteFile(path, content, 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	// The files exist in the overlay only: a main package must be inside the module to import an internal one.
	pkg := filepath.Join(root, "internal/infrastructure/updatecheck")
	files := map[string]string{filepath.Join(pkg, "showkey/main.go"): write("main.go", []byte(showkey))}
	if source != nil {
		files[filepath.Join(pkg, "key_release.go")] = write("key.go", source)
	}
	overlay, err := json.Marshal(map[string]any{"Replace": files})
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "build", "-trimpath", "-ldflags=-s -w", "-overlay", write("overlay.json", overlay), //nolint:gosec // builds this repository
		"-o", program, "./internal/infrastructure/updatecheck/showkey")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return program
}
