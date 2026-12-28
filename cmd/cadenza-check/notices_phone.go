package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/devtools/licensecheck"
	"github.com/mutex-solutions/cadenza/internal/devtools/notices"
)

// aCopy is something of others in our own files, with the files that hold its
// licence.
type aCopy struct {
	part  notices.Component
	texts []string
}

// wordList is what the web and the phone app compare a computer by
// (client/packages/key-card/src/wordlist.ts).
var wordList = aCopy{
	notices.Component{Ecosystem: "words", Name: "BIP-39 English word list", License: "MIT", Source: "https://github.com/bitcoin/bips"},
	[]string{"internal/pkg/keywire/words.LICENSE"},
}

// phoneCopies are the fonts, icons and words of others in the phone app's own
// files.
var phoneCopies = []aCopy{
	wordList,
	{notices.Component{
		Ecosystem: "fonts", Name: "Geist, IBM Plex, JetBrains Mono, Fira, Atkinson Hyperlegible Next, Spline Sans Mono, Instrument Sans, Manrope, Plus Jakarta Sans",
		License: "OFL-1.1", Source: "https://fonts.google.com/",
	}, []string{"client/apps/mobile/assets/fonts/OFL.txt"}},
	// Some shapes in src/ui/icons.ts. Lucide has some of its own from Feather.
	{notices.Component{Ecosystem: "icons", Name: "Lucide", License: "ISC AND MIT", Source: "https://github.com/lucide-icons/lucide"},
		[]string{notices.PhoneLists + "/texts/lucide.txt", notices.PhoneLists + "/texts/feather.txt"}},
}

// phoneComponents lists what is in the phone app: the packages in its code and
// linked into it, the note editor's, the native libraries, the fonts and icons.
func phoneComponents() ([]notices.Component, error) {
	raw, err := exec.Command("node", notices.PhoneLists+"/linked.mjs").Output() //nolint:gosec // our own script
	if err != nil {
		return nil, fmt.Errorf("list the packages linked into the phone app: %w", err)
	}
	var linked struct {
		Packages []struct{ Name, Version, Dir string }
		Pods     []string
	}
	if err := json.Unmarshal(raw, &linked); err != nil {
		return nil, err
	}
	code, err := os.ReadFile(notices.PhoneLists + "/code.txt")
	if err != nil {
		return nil, err
	}
	shipped := notices.Lines(code)
	reactNative := ""
	for _, p := range linked.Packages {
		shipped = append(shipped, p.Name+"@"+p.Version)
		if p.Name == "react-native" {
			reactNative = p.Dir
		}
	}
	parts, err := phonePackages(shipped)
	if err != nil {
		return nil, err
	}
	catalog, err := os.ReadFile(filepath.Join(reactNative, "gradle", "libs.versions.toml"))
	if err != nil {
		return nil, err
	}
	libraries, err := notices.Native(notices.PhoneLists, linked.Pods, string(catalog))
	if err != nil {
		return nil, err
	}
	parts = append(parts, libraries...)
	for _, c := range phoneCopies {
		part, err := c.component()
		if err != nil {
			return nil, err
		}
		parts = append(parts, part)
	}
	return parts, nil
}

// component is the copy with the text of its licence.
func (c aCopy) component() (notices.Component, error) {
	part := c.part
	for _, file := range c.texts {
		body, err := os.ReadFile(file)
		if err != nil {
			return part, err
		}
		part.Texts = append(part.Texts, notices.Text{File: filepath.Base(file), Body: string(body)})
	}
	return part, nil
}

// phonePackages finds the shipped packages (name@version) and the note
// editor's among the installed ones, with their licences.
func phonePackages(shipped []string) ([]notices.Component, error) {
	installed, err := installedPackages("@cadenza/mobile...")
	if err != nil {
		return nil, err
	}
	editor, err := installedPackages("@cadenza/note-editor...")
	if err != nil {
		return nil, err
	}
	for id := range editor {
		shipped = append(shipped, id)
	}
	slices.Sort(shipped)
	var parts []notices.Component
	repositories := map[string][]notices.Text{}
	var bare []int
	for _, id := range slices.Compact(shipped) {
		d, ok := installed[id]
		if !ok {
			return nil, fmt.Errorf("%s/code.txt names %s, which is not installed: run node apps/mobile/licences/update.mjs in client/", notices.PhoneLists, id)
		}
		c := notices.Component{Ecosystem: "npm", Name: d.Name, Version: d.Version, License: d.License}
		if c.Texts, err = notices.AllTexts(d.Dir); err != nil {
			return nil, err
		}
		if own := slices.IndexFunc(c.Texts, func(t notices.Text) bool { return !strings.Contains(t.File, "/") }); own >= 0 {
			repositories[repositoryOf(d.Dir)+" "+c.License] = []notices.Text{{File: "the licence of its repository", Body: c.Texts[own].Body}}
		} else {
			bare = append(bare, len(parts))
		}
		parts = append(parts, c)
	}
	// A package published without its licence is under the one of its repository,
	// which another package from there carries.
	var problems []error
	for _, i := range bare {
		texts, ok := repositories[repositoryOf(installed[parts[i].Name+"@"+parts[i].Version].Dir)+" "+parts[i].License]
		if !ok {
			problems = append(problems, fmt.Errorf("npm %s@%s has no licence text, and no other package of its repository has one", parts[i].Name, parts[i].Version))
		}
		parts[i].Texts = append(slices.Clone(texts), parts[i].Texts...)
	}
	return parts, errors.Join(problems...)
}

// installedPackages are the packages a workspace package needs to run, by name@version.
func installedPackages(filter string) (map[string]licensecheck.Dep, error) {
	raw, err := pnpmLicences("--filter", filter)
	if err != nil {
		return nil, err
	}
	deps, err := licensecheck.ParsePnpm(raw)
	if err != nil {
		return nil, err
	}
	byID := map[string]licensecheck.Dep{}
	for _, d := range deps {
		if d.Dir == "" {
			return nil, fmt.Errorf("pnpm does not say where %s@%s is", d.Name, d.Version)
		}
		byID[d.Name+"@"+d.Version] = d
	}
	return byID, nil
}

// repositoryOf is where a package says its source is, or its own folder.
func repositoryOf(dir string) string {
	raw, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return dir
	}
	var p struct{ Repository json.RawMessage }
	var full struct{ URL string }
	if json.Unmarshal(raw, &p) != nil || (json.Unmarshal(p.Repository, &full.URL) != nil && json.Unmarshal(p.Repository, &full) != nil) || full.URL == "" {
		return dir
	}
	return strings.TrimSuffix(strings.TrimPrefix(full.URL, "git+"), ".git")
}
