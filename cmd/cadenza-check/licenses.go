package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/devtools/licensecheck"
)

// defaultPolicy is the licence policy, relative to the repository root.
const defaultPolicy = "scripts/licenses.txt"

// shippedOSes are the systems the release builds for; each can link
// different modules.
var shippedOSes = []string{"linux", "darwin", "windows"}

// runLicenses checks the licences of the Go modules linked into the binaries
// and of the npm packages the apps ship.
func runLicenses(args []string, out io.Writer) error {
	fl := flag.NewFlagSet("licenses", flag.ContinueOnError)
	policyPath := fl.String("policy", defaultPolicy, "licence policy file")
	if err := fl.Parse(args); err != nil {
		return err
	}
	raw, err := os.ReadFile(*policyPath)
	if err != nil {
		return err
	}
	policy, err := licensecheck.ParsePolicy(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	goDeps, err := goModules()
	if err != nil {
		return err
	}
	npmDeps, err := npmPackages()
	if err != nil {
		return err
	}
	problems := policy.Check(append(goDeps, npmDeps...))
	for _, p := range problems {
		fmt.Fprintln(out, "FAIL", p)
	}
	fmt.Fprintf(out, "licenses: %d Go modules and %d npm packages checked, %d problems\n",
		len(goDeps), len(npmDeps), len(problems))
	if len(problems) > 0 {
		return errChecksFailed
	}
	return nil
}

// goModules lists the modules linked into the programs on every shipped OS,
// with the licence read from each module's licence file.
func goModules() ([]licensecheck.Dep, error) {
	pkgs, err := linkedPackages("./cmd/...")
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var deps []licensecheck.Dep
	for _, p := range pkgs {
		if seen[p.Module.Path] {
			continue
		}
		seen[p.Module.Path] = true
		deps = append(deps, licensecheck.Dep{Ecosystem: "go", Name: p.Module.Path, Version: p.Module.Version, License: moduleLicence(p.Module.Dir)})
	}
	return deps, nil
}

// linkedPackage is a package of another module that a program links.
type linkedPackage struct {
	Dir    string
	Module struct{ Path, Version, Dir string }
}

// linkedPackages lists the packages of other modules that programs link on
// any shipped OS, each folder once.
func linkedPackages(programs ...string) ([]linkedPackage, error) {
	const format = `{{if and .Module (not .Module.Main)}}{{.Module.Path}} {{.Module.Version}} {{.Module.Dir}} {{.Dir}}{{end}}`
	seen := map[string]bool{}
	var pkgs []linkedPackage
	for _, goos := range shippedOSes {
		cmd := exec.Command("go", append([]string{"list", "-deps", "-tags", "nodynamic", "-f", format}, programs...)...) //nolint:gosec // our own programs
		cmd.Env = append(os.Environ(), "GOOS="+goos, "CGO_ENABLED=0")
		raw, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("go list for %s: %w", goos, err)
		}
		sc := bufio.NewScanner(bytes.NewReader(raw))
		for sc.Scan() {
			f := strings.Fields(sc.Text())
			if len(f) != 4 || seen[f[3]] {
				continue
			}
			seen[f[3]] = true
			p := linkedPackage{Dir: f[3]}
			p.Module.Path, p.Module.Version, p.Module.Dir = f[0], f[1], f[2]
			pkgs = append(pkgs, p)
		}
	}
	return pkgs, nil
}

// moduleLicence classifies the licence file in a module directory.
func moduleLicence(dir string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return licensecheck.Unknown
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	file := licensecheck.LicenceFile(names)
	if file == "" {
		return licensecheck.Unknown
	}
	text, err := os.ReadFile(filepath.Join(dir, file))
	if err != nil {
		return licensecheck.Unknown
	}
	return licensecheck.Classify(string(text))
}

// npmPackages lists the production npm packages of the client workspace.
func npmPackages() ([]licensecheck.Dep, error) {
	raw, err := pnpmLicences("--recursive")
	if err != nil {
		return nil, err
	}
	return licensecheck.ParsePnpm(raw)
}

// pnpmLicences lists the production packages of the projects that which
// selects: since pnpm 11 it covers one project unless told otherwise.
func pnpmLicences(which ...string) ([]byte, error) {
	cmd := exec.Command("pnpm", append(which, "licenses", "list", "--json", "--prod")...) //nolint:gosec // our own arguments
	cmd.Dir = "client"
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	raw, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("pnpm licenses (run `cd client && pnpm install` first): %w: %s", err, stderr.String())
	}
	return raw, nil
}
