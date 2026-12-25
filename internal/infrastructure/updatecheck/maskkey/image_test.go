package main

import (
	"archive/tar"
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeDocker answers as docker does for an image with two platforms and an
// attestation. $FIXTURE holds the server it runs, an archive per digest and
// the provenance. It fails when it gets the master key.
const fakeDocker = `#!/bin/sh
[ -z "${UPDATE_CHECK_MASTER:-}" ] || { echo "docker got the master key" >&2; exit 9; }
echo "$*" >>"$FIXTURE/calls"
case "$*" in
  "run --rm --network none reg/server@sha256:index update-check") exec "$FIXTURE/server" ;;
  "buildx imagetools inspect reg/server@sha256:index --raw") cat <<'JSON'
{"manifests": [
  {"digest": "sha256:amd", "platform": {"os": "linux", "architecture": "amd64"}},
  {"digest": "sha256:arm", "platform": {"os": "linux", "architecture": "arm64"}},
  {"digest": "sha256:att", "platform": {"os": "unknown", "architecture": "unknown"}}]}
JSON
    ;;
  "buildx imagetools inspect reg/server@sha256:index --format {{json .Provenance}}") cat "$FIXTURE/provenance" ;;
  "pull --quiet --platform linux/amd64 reg/server@sha256:amd"|"pull --quiet --platform linux/arm64 reg/server@sha256:arm") ;;
  "save -o "*) cp "$FIXTURE/${4#*sha256:}.tar" "$3" ;;
  *) echo "unexpected: docker $*" >&2; exit 8 ;;
esac
`

// saveImage writes a docker save with one layer that holds program.
func saveImage(t *testing.T, path string, program []byte) {
	t.Helper()
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	if err := w.WriteHeader(&tar.Header{Name: "blobs/sha256/layer", Mode: 0o600, Size: int64(len(program))}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(program); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

// The check of a pushed image runs it and searches every platform of it and
// its provenance; what it starts never has the master key.
func TestAPushedImageIsSearchedOnEveryPlatform(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("no python3")
	}
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	const master = "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff" // of testdata/request.json
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(fakeDocker), 0o700); err != nil { //nolint:gosec // a program
		t.Fatal(err)
	}
	image := func() string {
		cmd := exec.Command("python3", "-I", "scripts/update-check-key.py", "image", "reg/server@sha256:index")
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "FIXTURE="+dir, "UPDATE_CHECK_MASTER="+master, "GITHUB_REF_NAME=v0.4.0")
		out, err := cmd.CombinedOutput()
		if (err == nil) == strings.Contains(string(out), "::error::") {
			t.Errorf("ended with %v: %s", err, out)
		}
		return string(out)
	}
	mac := hmac.New(sha256.New, []byte(master)) // as the script derives it, which TestAReleaseHoldsItsKeyMasked checks
	mac.Write([]byte("0.4.0"))
	key := mac.Sum(nil)
	program := buildWith(t, root, filepath.Join(dir, "server"), source(key))
	masked, err := os.ReadFile(program)
	if err != nil {
		t.Fatal(err)
	}
	leaks := append(bytes.Clone(masked), key...)
	for _, c := range []struct {
		what, provenance, problem string
		amd, arm                  []byte
	}{
		{"a good image", "{}", "", masked, masked},
		{"a key in the arm64 image", "{}", "linux/arm64: the key of the release as bytes is readable", masked, leaks},
		{"a key in the amd64 image", "{}", "linux/amd64: the key of the release as bytes is readable", leaks, masked},
		{"an arm64 image without a server", "{}", "linux/arm64: the search did not find", masked, []byte("nothing")},
		{"the master key in the provenance", master, "the text of the master key is readable in the provenance", masked, masked},
	} {
		saveImage(t, filepath.Join(dir, "amd.tar"), c.amd)
		saveImage(t, filepath.Join(dir, "arm.tar"), c.arm)
		if err := os.WriteFile(filepath.Join(dir, "provenance"), []byte(c.provenance), 0o600); err != nil {
			t.Fatal(err)
		}
		out := image()
		if strings.Contains(out, "::error::") != (c.problem != "") || !strings.Contains(out, c.problem) {
			t.Errorf("%s: want %q\n%s", c.what, c.problem, out)
		}
	}
}
