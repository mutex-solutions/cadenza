package sizecheck

import (
	"path"
	"strings"
)

// Metric names what a Measure counts.
type Metric string

// The metrics the guidelines limit (§4).
const (
	FileLines Metric = "file-lines"
	FuncLines Metric = "func-lines"
	Args      Metric = "args"
)

// Limit is a soft limit (a warning) and a hard limit (a failure).
type Limit struct {
	Soft, Hard int
}

// Limits are the size limits from the code guidelines, §4.
type Limits struct {
	SourceFile Limit
	TestFile   Limit
	Func       Limit
	Component  Limit
	Args       Limit
}

// DefaultLimits returns the limits in the code guidelines.
func DefaultLimits() Limits {
	return Limits{
		SourceFile: Limit{Soft: 300, Hard: 500},
		TestFile:   Limit{Soft: 600, Hard: 900},
		Func:       Limit{Soft: 50, Hard: 80},
		Component:  Limit{Soft: 150, Hard: 250},
		Args:       Limit{Soft: 4, Hard: 6},
	}
}

// Language is the language of a checked file.
type Language int

// The languages the check understands.
const (
	Unknown Language = iota
	Go
	TypeScript
)

// LanguageOf returns the language of a file from its name.
func LanguageOf(name string) Language {
	switch path.Ext(name) {
	case ".go":
		return Go
	case ".ts", ".tsx":
		if strings.HasSuffix(name, ".d.ts") {
			return Unknown
		}
		return TypeScript
	}
	return Unknown
}

// testDirs are directory names whose files are tests.
var testDirs = map[string]bool{"test": true, "tests": true, "e2e": true, "__tests__": true}

// IsTest reports whether a file is a test, which gets the larger file limit.
func IsTest(name string) bool {
	base := path.Base(name)
	if strings.HasSuffix(base, "_test.go") {
		return true
	}
	for _, marker := range []string{".test.", ".spec."} {
		if strings.Contains(base, marker) {
			return true
		}
	}
	for _, dir := range strings.Split(path.Dir(name), "/") {
		if testDirs[dir] {
			return true
		}
	}
	return false
}

// fileLimit returns the line limit for a file.
func (l Limits) fileLimit(name string) Limit {
	if IsTest(name) {
		return l.TestFile
	}
	return l.SourceFile
}

// funcLimit returns the line limit for a function: React components (a
// capitalised function in a .tsx file) get the component limit.
func (l Limits) funcLimit(file, fn string) Limit {
	if path.Ext(file) == ".tsx" && fn != "" && fn[0] >= 'A' && fn[0] <= 'Z' {
		return l.Component
	}
	return l.Func
}
