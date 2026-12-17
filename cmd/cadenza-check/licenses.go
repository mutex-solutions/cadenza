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
	const format = `{{if and .Module (not .Module.Main)}}{{.Module.Path}} {{.Module.Version}} {{.Module.Dir}}{{end}}`
	seen := map[string]bool{}
	var deps []licensecheck.Dep
	for _, goos := range shippedOSes {
		cmd := exec.Command("go", "list", "-deps", "-tags", "nodynamic", "-f", format, "./cmd/...")
		cmd.Env = append(os.Environ(), "GOOS="+goos, "CGO_ENABLED=0")
		raw, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("go list for %s: %w", goos, err)
		}
		sc := bufio.NewScanner(bytes.NewReader(raw))
		for sc.Scan() {
			f := strings.Fields(sc.Text())
			if len(f) != 3 || seen[f[0]] {
				continue
			}
			seen[f[0]] = true
			deps = append(deps, licensecheck.Dep{Ecosystem: "go", Name: f[0], Version: f[1], License: moduleLicence(f[2])})
		}
	}
	return deps, nil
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
	// Since pnpm 11, `licenses list` covers only the current project unless
	// it runs recursively over the workspace.
	cmd := exec.Command("pnpm", "--recursive", "licenses", "list", "--json", "--prod")
	cmd.Dir = "client"
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	raw, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("pnpm licenses (run `cd client && pnpm install` first): %w: %s", err, stderr.String())
	}
	return licensecheck.ParsePnpm(raw)
}
