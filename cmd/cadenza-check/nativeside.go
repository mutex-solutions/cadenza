package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/devtools/patchrules"
)

// nativeSides reads the native side of two commits. Tests replace it: the real
// one installs the phone app's packages.
var nativeSides = generateNativeSides

// generateNativeSides reads both sides at once, each from a copy of its commit
// with that commit's packages, and both with the script of this checkout.
func generateNativeSides(before, after string) (b, a patchrules.Side, err error) {
	root, err := git("rev-parse", "--show-toplevel")
	if err != nil {
		return nil, nil, err
	}
	root = strings.TrimSpace(root)
	dir, err := os.MkdirTemp("", "cadenza-native-")
	if err != nil {
		return nil, nil, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	var beforeErr error
	done := make(chan struct{})
	go func() {
		defer close(done)
		b, beforeErr = generateNativeSide(root, before, filepath.Join(dir, "before"))
	}()
	a, err = generateNativeSide(root, after, filepath.Join(dir, "after"))
	<-done
	return b, a, errors.Join(beforeErr, err)
}

func generateNativeSide(root, commit, dir string) (patchrules.Side, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, err
	}
	archive := filepath.Join(dir, "client.tar")
	client := filepath.Join(dir, "client")
	app := filepath.Join(client, "apps/mobile")
	if _, err := output(commit, root, "git", "archive", "--output", archive, commit, "client"); err != nil {
		return nil, err
	}
	if _, err := output(commit, dir, "tar", "-xf", archive); err != nil {
		return nil, err
	}
	// Only what the phone app is built from: no test packages, and none runs a script of its own.
	if _, err := output(commit, client, "pnpm", "install", "--frozen-lockfile", "--prod", "--ignore-scripts", "--filter", "@cadenza/mobile..."); err != nil {
		return nil, err
	}
	text, err := output(commit, app, "node", filepath.Join(root, "client/apps/mobile/scripts/native-side.mjs"), app)
	if err != nil {
		return nil, err
	}
	side, err := patchrules.ReadSide(text)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", commit, err)
	}
	return side, nil
}

// output runs a program in dir and returns what it prints; an error names the
// commit it was for and has everything the program said.
func output(commit, dir, name string, args ...string) ([]byte, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(name, args...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = dir, &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("%s: %s: %w\n%s%s", commit, name, err, stdout.Bytes(), stderr.Bytes())
	}
	return stdout.Bytes(), nil
}
