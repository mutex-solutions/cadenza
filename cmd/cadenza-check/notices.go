package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/devtools/licensecheck"
	"github.com/mutex-solutions/cadenza/internal/devtools/notices"
)

// shippedPrograms are the programs a release has, in archives and images.
var shippedPrograms = []string{"./cmd/cadenza", "./cmd/cadenza-server", "./cmd/cadenza-web", "./cmd/cadenza-updates"}

// runNotices checks that THIRD_PARTY_LICENSES and the phone app's file are
// what the dependencies say, or with -update writes them.
func runNotices(args []string, out io.Writer) error {
	fl := flag.NewFlagSet("notices", flag.ContinueOnError)
	update := fl.Bool("update", false, "write "+notices.File+" and "+notices.PhoneFile)
	if err := fl.Parse(args); err != nil {
		return err
	}
	goParts, err := goComponents()
	if err != nil {
		return err
	}
	npmParts, err := npmComponents()
	if err != nil {
		return err
	}
	phoneParts, err := phoneComponents()
	if err != nil {
		return err
	}
	programs, err := notices.Render(append(goParts, npmParts...))
	if err != nil {
		return err
	}
	phone, err := notices.RenderPhone(phoneParts)
	if err != nil {
		return err
	}
	current := true
	for _, f := range []struct {
		name string
		want []byte
	}{{notices.File, programs}, {notices.PhoneFile, phone}} {
		if *update {
			if err := os.WriteFile(f.name, f.want, 0o644); err != nil { //nolint:gosec // a public file of the repository
				return err
			}
		}
		have, err := os.ReadFile(f.name)
		if err != nil {
			return err
		}
		if !bytes.Equal(have, f.want) {
			current = false
			fmt.Fprintf(out, "FAIL %s is not what the dependencies say: run `go run ./cmd/cadenza-check notices -update` and commit it\n", f.name)
		}
	}
	if !current {
		return errChecksFailed
	}
	fmt.Fprintf(out, "notices: %d Go modules and %d npm packages credited, and %d parts of the phone app\n", len(goParts), len(npmParts), len(phoneParts))
	return nil
}

// goComponents lists the modules the shipped programs link, and Go itself.
func goComponents() ([]notices.Component, error) {
	pkgs, err := linkedPackages(shippedPrograms...)
	if err != nil {
		return nil, err
	}
	raw, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		return nil, fmt.Errorf("go env GOROOT: %w", err)
	}
	root := strings.TrimSpace(string(raw))
	texts, err := notices.Texts(root, root)
	if err != nil {
		return nil, err
	}
	parts := []notices.Component{{Ecosystem: "go", Name: "Go standard library and runtime", License: "BSD-3-Clause", Texts: texts}}
	at := map[string]int{}
	for _, p := range pkgs {
		i, ok := at[p.Module.Path]
		if !ok {
			i = len(parts)
			at[p.Module.Path] = i
			parts = append(parts, notices.Component{Ecosystem: "go", Name: p.Module.Path, Version: p.Module.Version, License: moduleLicence(p.Module.Dir)})
		}
		texts, err := notices.Texts(p.Module.Dir, p.Dir)
		if err != nil {
			return nil, err
		}
		parts[i].Texts = append(parts[i].Texts, texts...)
	}
	return parts, nil
}

// npmComponents lists the packages, fonts and words the web app is built from.
func npmComponents() ([]notices.Component, error) {
	raw, err := pnpmLicences("--filter", "@cadenza/web...")
	if err != nil {
		return nil, err
	}
	deps, err := licensecheck.ParsePnpm(raw)
	if err != nil {
		return nil, err
	}
	var parts []notices.Component
	for _, d := range deps {
		if d.Dir == "" {
			return nil, fmt.Errorf("pnpm does not say where %s@%s is", d.Name, d.Version)
		}
		dir := filepath.Clean(d.Dir)
		texts, err := notices.Texts(dir, dir)
		if err != nil {
			return nil, err
		}
		if d.License == licensecheck.Unknown && len(texts) > 0 {
			d.License = licensecheck.Classify(texts[0].Body)
		}
		parts = append(parts, notices.Component{Ecosystem: d.Ecosystem, Name: d.Name, Version: d.Version, License: d.License, Texts: texts})
	}
	words, err := wordList.component()
	if err != nil {
		return nil, err
	}
	return append(parts, words), nil
}

// runContents checks that each packaged output holds the licences of what is
// in it.
func runContents(args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New("name the release archives or exported images to check")
	}
	want := map[string][]byte{}
	for _, f := range notices.Files {
		body, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		want[f] = body
	}
	failed := false
	for _, archive := range args {
		problems, err := notices.Check(archive, want)
		if err != nil {
			return err
		}
		for _, p := range problems {
			failed = true
			fmt.Fprintf(out, "FAIL %s: %s\n", filepath.Base(archive), p)
		}
		if len(problems) == 0 {
			fmt.Fprintf(out, "contents: %s has the licences of what is in it\n", filepath.Base(archive))
		}
	}
	if failed {
		return errChecksFailed
	}
	return nil
}
