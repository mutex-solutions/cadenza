package notices

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	// PhoneFile has the licences of what is in the phone app, which shows it.
	PhoneFile = "client/apps/mobile/assets/licences.txt"
	// PhoneLists is the folder that says what is in the phone app: code.txt
	// and android.txt come from builds, native.json and texts/ are kept by hand.
	PhoneLists = "client/apps/mobile/licences"
)

// native is native.json: what no package manager says about native libraries.
type native struct {
	// Licences are the SPDX names of the licences Android libraries name.
	Licences map[string]string `json:"licences"`
	// Android has what a library's own licence needs, by group or group:name.
	// One whose text is the same for all, such as Apache's, needs nothing: the
	// text has the licence's name.
	Android map[string]part `json:"android"`
	// Inside are libraries built into others, which no list names.
	Inside []part `json:"inside"`
	// Pods are the iPhone libraries that don't come with an npm package.
	Pods map[string]part `json:"pods"`
	// NotInApp are pods and React Native's native dependencies that the app
	// doesn't have, and why.
	NotInApp map[string]string `json:"notInApp"`
}

type part struct {
	Name    string   `json:"name"`
	Catalog string   `json:"catalog"` // its key among React Native's native dependencies, which gives the version
	Version string   `json:"version"`
	Licence string   `json:"licence"`
	Source  string   `json:"source"`
	Texts   []string `json:"texts"`
}

// Native lists the native libraries in the phone app. dir is PhoneLists, pods
// what the linked packages ask CocoaPods for, and catalog React Native's
// libs.versions.toml. A library nothing is known about is an error that names it.
func Native(dir string, pods []string, catalog string) ([]Component, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "native.json"))
	if err != nil {
		return nil, err
	}
	var known native
	if err := json.Unmarshal(raw, &known); err != nil {
		return nil, fmt.Errorf("native.json: %w", err)
	}
	texts, err := namedTexts(filepath.Join(dir, "texts"))
	if err != nil {
		return nil, err
	}
	android, err := os.ReadFile(filepath.Join(dir, "android.txt"))
	if err != nil {
		return nil, err
	}
	l := &list{texts: texts}
	for _, line := range Lines(android) {
		p, err := known.androidPart(line)
		if err != nil {
			l.problems = append(l.problems, err)
			continue
		}
		l.add("android", p)
	}
	known.inside(l, catalogVersions(catalog))
	for _, pod := range pods {
		_, listed := known.Pods[pod]
		if _, left := known.NotInApp[pod]; !listed && !left {
			l.problems = append(l.problems, fmt.Errorf("a package asks for the pod %s, which native.json does not name", pod))
		}
	}
	for name, p := range known.Pods {
		p.Name = name
		l.add("ios", p)
	}
	return l.parts, errors.Join(l.problems...)
}

// list collects components and what is missing for them.
type list struct {
	texts    map[string]string
	parts    []Component
	problems []error
}

func (l *list) add(ecosystem string, p part) {
	c := Component{Ecosystem: ecosystem, Name: p.Name, Version: p.Version, License: p.Licence, Source: p.Source}
	names := p.Texts
	if _, same := l.texts[p.Licence]; same && len(names) == 0 {
		names = []string{p.Licence}
	}
	for _, n := range names {
		body, ok := l.texts[n]
		if !ok {
			l.problems = append(l.problems, fmt.Errorf("%s: no licence text texts/%s.txt", p.Name, n))
		}
		c.Texts = append(c.Texts, Text{File: n, Body: body})
	}
	if c.License == "" || c.Source == "" || len(c.Texts) == 0 {
		l.problems = append(l.problems, fmt.Errorf("%s %s needs a licence, a source and a text in native.json", ecosystem, p.Name))
	}
	l.parts = append(l.parts, c)
}

// inside adds the libraries built into others. versions are those React Native
// is built with: each of them has to be known.
func (n native) inside(l *list, versions map[string]string) {
	for _, p := range n.Inside {
		if p.Catalog != "" {
			p.Version = versions[p.Catalog]
			delete(versions, p.Catalog)
		}
		l.add("native", p)
	}
	for name := range versions {
		if _, left := n.NotInApp[name]; !left {
			l.problems = append(l.problems, fmt.Errorf("the app's React Native is built with %s, which native.json does not name", name))
		}
	}
}

// androidPart reads a line of android.txt: group:name@version, a tab, and the
// licences its POM names.
func (n native) androidPart(line string) (part, error) {
	id, named, _ := strings.Cut(line, "\t")
	name, version, ok := strings.Cut(id, "@")
	group, artifact, ok2 := strings.Cut(name, ":")
	if !ok || !ok2 {
		return part{}, fmt.Errorf("android.txt: not a library: %q", line)
	}
	p, ok := n.Android[name]
	if !ok {
		p = n.Android[group]
	}
	p.Name, p.Version = name, version
	if p.Licence == "" {
		if p.Licence = n.Licences[named]; p.Licence == "" {
			return part{}, fmt.Errorf("android %s has a licence native.json does not know: %q", id, named)
		}
	}
	if p.Source == "" {
		p.Source = "https://mvnrepository.com/artifact/" + group + "/" + artifact + "/" + version
	}
	return p, nil
}

// catalogVersions reads the versions of the libraries React Native itself is
// built with: the last part of [versions] in its libs.versions.toml.
func catalogVersions(catalog string) map[string]string {
	_, rest, _ := strings.Cut(catalog, "\n# Native Dependencies\n")
	section, _, _ := strings.Cut(rest, "\n[")
	found := map[string]string{}
	for _, m := range regexp.MustCompile(`(?m)^(\w+)\s*=\s*"([^"]+)"`).FindAllStringSubmatch(section, -1) {
		found[m[1]] = m[2]
	}
	return found
}

func namedTexts(dir string) (map[string]string, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.txt"))
	if err != nil {
		return nil, err
	}
	texts := map[string]string{}
	for _, f := range files {
		body, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		texts[strings.TrimSuffix(filepath.Base(f), ".txt")] = string(body)
	}
	return texts, nil
}

// Lines are the lines of a list, without empty ones.
func Lines(list []byte) []string {
	return slices.DeleteFunc(strings.Split(string(list), "\n"), func(l string) bool { return l == "" })
}

// AllTexts reads the licence files anywhere in an npm package: one with native
// code can carry the code of others, each with its licence beside it.
func AllTexts(root string) ([]Text, error) {
	var out []Text
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return err
		}
		if d.Name() == "node_modules" {
			return filepath.SkipDir
		}
		here, err := textsIn(root, path)
		out = append(out, here...)
		return err
	})
	return out, err
}
