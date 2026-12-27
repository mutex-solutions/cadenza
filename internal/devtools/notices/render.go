package notices

import (
	"bytes"
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// Component is one thing that ships inside a program.
type Component struct {
	Ecosystem string // "go" or "npm", and in the phone app "android", "ios" or "native"
	Name      string
	Version   string // "" when it follows the toolchain, or nothing in the repository says it
	License   string // an SPDX expression
	Source    string // where its source is, when the name doesn't say it
	Texts     []Text
}

// Text is a licence or notice file of a component.
type Text struct {
	File string
	Body string
}

// line names the component the way the file credits it, so that a program's
// build information can be looked up in it.
func (c Component) line() string {
	name := c.Name
	if c.Version != "" {
		name += "@" + c.Version
	}
	return c.Ecosystem + " " + name
}

// source is where the component's source code can be had, which the MPL and
// the EPL ask to say.
func (c Component) source() string {
	switch {
	case c.Source != "":
		return c.Source
	case c.Version == "":
		return "https://go.dev/"
	case c.Ecosystem == "go":
		return "https://pkg.go.dev/" + c.Name + "@" + c.Version
	default:
		return "https://www.npmjs.com/package/" + c.Name + "/v/" + c.Version
	}
}

// The apps show these texts, so a paragraph is one line that wraps where the screen ends.
const header = `Third-party software and fonts in Cadenza

Cadenza is under the Apache License 2.0. Its programs also carry the components below, unmodified, under their own licences. Not every program carries every one: the web app's packages and fonts ("npm") are in cadenza-server and cadenza-web, the Go modules ("go") in the programs that use them. The source code of each is at the address beside it.
`

const phoneHeader = `Third-party software and fonts in the Cadenza phone app

Cadenza is under the Apache License 2.0. The app for Android and iPhone also carries the components below under their own licences: packages in its code or linked into it ("npm"), libraries in the Android app ("android") and in the iPhone app ("ios"), libraries inside those ("native"), fonts and icons. The source code of each is at the address beside it.
`

const rule = "\n================================================================================\n"

// For whoever works on the repository: last, out of a reader's way.
const footer = rule + "This file is generated: go run ./cmd/cadenza-check notices -update\n"

// Render writes File, for the programs and the web app.
func Render(components []Component) ([]byte, error) {
	all := slices.Clone(components)
	for i, c := range all {
		all[i].Texts = webTexts(c)
	}
	return render(header, all)
}

// RenderPhone writes PhoneFile, for the phone app.
func RenderPhone(components []Component) ([]byte, error) { return render(phoneHeader, components) }

// render writes every component with its licence and source, then each licence
// text once with the components it belongs to.
func render(header string, components []Component) ([]byte, error) {
	all := slices.Clone(components)
	slices.SortFunc(all, func(a, b Component) int { return cmp.Compare(a.line(), b.line()) })
	var out bytes.Buffer
	out.WriteString(header + "\n")
	type group struct {
		text  string
		users []string
	}
	var groups []*group
	byText := map[string]*group{}
	for _, c := range all {
		if len(c.Texts) == 0 {
			return nil, fmt.Errorf("%s (%s) has no licence file to pass on: add its text to the notices", c.line(), c.License)
		}
		fmt.Fprintf(&out, "%s\n    %s, %s\n", c.line(), c.License, c.source())
		for _, t := range c.Texts {
			body := tidy(t.Body)
			key := strings.Join(strings.Fields(body), " ")
			g := byText[key]
			if g == nil {
				g = &group{text: body}
				byText[key] = g
				groups = append(groups, g)
			}
			if user := c.line() + " (" + t.File + ")"; !slices.Contains(g.users, user) {
				g.users = append(g.users, user)
			}
		}
	}
	for _, g := range groups {
		out.WriteString(rule)
		out.WriteString(strings.Join(g.users, "\n"))
		out.WriteString("\n\n" + g.text + "\n")
	}
	out.WriteString(footer)
	return out.Bytes(), nil
}

// tidy gives a text plain line ends, without spaces at the end of its lines
// or empty lines around it.
func tidy(s string) string {
	s = strings.TrimPrefix(strings.ReplaceAll(s, "\r", ""), "\ufeff")
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t\f")
	}
	return strings.Trim(strings.Join(lines, "\n"), "\n")
}
