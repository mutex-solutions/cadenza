package licensecheck

import (
	"strings"
	"testing"
)

func allow(ids ...string) func(string) bool {
	set := map[string]bool{}
	for _, id := range ids {
		set[id] = true
	}
	return func(id string) bool { return set[id] }
}

func TestSatisfies(t *testing.T) {
	cases := []struct {
		expr string
		want bool
	}{
		{"MIT", true},
		{"GPL-2.0", false},
		{"(BSD-3-Clause OR GPL-2.0)", true},
		{"(GPL-2.0 OR LGPL-2.1)", false},
		{"MIT AND GPL-3.0", false},
		{"MIT AND (Apache-2.0 OR GPL-3.0)", true},
		{"Apache-2.0 WITH LLVM-exception", true},
		{"Apache-2.0+", true},
		{"Unknown", false},
	}
	for _, c := range cases {
		got, err := Satisfies(c.expr, allow("MIT", "Apache-2.0", "BSD-3-Clause"))
		if err != nil || got != c.want {
			t.Errorf("Satisfies(%q) = %v, %v; want %v", c.expr, got, err, c.want)
		}
	}
	for _, bad := range []string{"", "(MIT", "MIT OR", "MIT )"} {
		if _, err := Satisfies(bad, allow("MIT")); err == nil {
			t.Errorf("Satisfies(%q): want an error", bad)
		}
	}
}

func TestClassify(t *testing.T) {
	cases := map[string]string{
		"Apache License\n  Version 2.0, January 2004":                                              "Apache-2.0",
		"MIT License\n\nPermission is hereby granted, free of charge, to any person":               "MIT",
		"Redistribution and use in source and binary forms ... Neither the name of Google":         "BSD-3-Clause",
		"Redistribution and use in source and binary forms, with or without modification":          "BSD-2-Clause",
		"Permission to use, copy, modify, and/or distribute this software for any purpose with or": "ISC",
		"GNU GENERAL PUBLIC LICENSE\nVersion 3":                                                    "GPL",
		"GNU AFFERO GENERAL PUBLIC LICENSE":                                                        "AGPL",
		"Mozilla Public License Version 2.0":                                                       "MPL-2.0",
		"This is free and unencumbered software released into the public domain.":                  "Unlicense",
		"All rights reserved.": Unknown,
	}
	for text, want := range cases {
		if got := Classify(text); got != want {
			t.Errorf("Classify(%q) = %q, want %q", text, got, want)
		}
	}
	if got := LicenceFile([]string{"README.md", "LICENSE-3RD-PARTY.md", "LICENSE"}); got != "LICENSE" {
		t.Errorf("LicenceFile = %q, want LICENSE", got)
	}
	if got := LicenceFile([]string{"go.mod"}); got != "" {
		t.Errorf("LicenceFile = %q, want none", got)
	}
}

func TestPolicyCheck(t *testing.T) {
	policy, err := ParsePolicy(strings.NewReader(`# comment
allow MIT
allow Apache-2.0
exception npm khroma MIT: LICENSE file is MIT, package.json has none
exception go example.com/gone MIT: no longer used
`))
	if err != nil {
		t.Fatal(err)
	}
	problems := policy.Check([]Dep{
		{Ecosystem: "go", Name: "example.com/ok", Version: "v1.0.0", License: "MIT"},
		{Ecosystem: "go", Name: "example.com/gpl", Version: "v1.0.0", License: "GPL"},
		{Ecosystem: "npm", Name: "khroma", Version: "2.1.0", License: Unknown},
		{Ecosystem: "npm", Name: "dual", Version: "1.0.0", License: "(MIT OR GPL-2.0)"},
	})
	if len(problems) != 2 {
		t.Fatalf("problems = %q, want the GPL module and the unused exception", problems)
	}
	if !strings.Contains(problems[0], `exception "go example.com/gone"`) || !strings.Contains(problems[1], "go example.com/gpl@v1.0.0") {
		t.Errorf("problems = %q", problems)
	}
	if !strings.Contains(problems[1], "add `exception go example.com/gpl") {
		t.Errorf("a problem should say how to fix it: %s", problems[1])
	}
}

func TestParsePolicyErrors(t *testing.T) {
	for _, src := range []string{"allow\n", "exception pip x MIT\n", "deny GPL\n"} {
		if _, err := ParsePolicy(strings.NewReader(src)); err == nil {
			t.Errorf("ParsePolicy(%q): want an error", src)
		}
	}
}

func TestParsePnpm(t *testing.T) {
	deps, err := ParsePnpm([]byte(`{"MIT":[{"name":"a","versions":["1.0.0","2.0.0"]}],"ISC":[{"name":"b","versions":["3.0.0"]}]}`))
	if err != nil || len(deps) != 3 {
		t.Fatalf("deps = %v, %v", deps, err)
	}
	if _, err := ParsePnpm([]byte("not json")); err == nil {
		t.Error("want an error for bad input")
	}
}
