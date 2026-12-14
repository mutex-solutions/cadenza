package licensecheck

import "strings"

// Unknown is the licence of a text that matches no known licence.
const Unknown = "Unknown"

// signatures identify a licence by phrases from its text. The copyleft ones
// come before the permissive ones, so a GPL text that mentions Apache (or a
// file offering both) is judged by its strongest terms and needs a reviewed
// exception. MPL-2.0 comes first because its own text names the GPL family.
var signatures = []struct {
	id      string
	phrases []string
}{
	{"MPL-2.0", []string{"mozilla public license", "2.0"}},
	{"AGPL", []string{"gnu affero general public license"}},
	{"LGPL", []string{"gnu lesser general public license"}},
	{"LGPL", []string{"gnu library general public license"}},
	{"GPL", []string{"gnu general public license"}},
	{"Apache-2.0", []string{"apache license", "version 2.0"}},
	{"MIT", []string{"permission is hereby granted, free of charge"}},
	{"BSD-3-Clause", []string{"redistribution and use in source and binary forms", "neither the name"}},
	{"BSD-3-Clause", []string{"redistribution and use in source and binary forms", "names of its contributors"}},
	{"BSD-2-Clause", []string{"redistribution and use in source and binary forms"}},
	{"ISC", []string{"permission to use, copy, modify, and/or distribute this software for any purpose"}},
	{"ISC", []string{"permission to use, copy, modify, and distribute this software for any purpose"}},
	{"Unlicense", []string{"this is free and unencumbered software released into the public domain"}},
}

// Classify returns the SPDX id of a licence text, or Unknown.
func Classify(text string) string {
	norm := strings.Join(strings.Fields(strings.ToLower(text)), " ")
	for _, s := range signatures {
		if containsAll(norm, s.phrases) {
			return s.id
		}
	}
	return Unknown
}

func containsAll(s string, phrases []string) bool {
	for _, p := range phrases {
		if !strings.Contains(s, p) {
			return false
		}
	}
	return true
}

// licenceFiles are the names a module's licence goes by, preferred first.
var licenceFiles = []string{"LICENSE", "LICENSE.txt", "LICENSE.md", "LICENCE", "COPYING", "LICENSE-MIT", "LICENSE-APACHE"}

// LicenceFile picks the main licence file from a directory listing, or "".
func LicenceFile(names []string) string {
	have := map[string]bool{}
	for _, n := range names {
		have[n] = true
	}
	for _, want := range licenceFiles {
		if have[want] {
			return want
		}
	}
	return ""
}
