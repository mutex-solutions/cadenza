package app

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// LoadConfig reads exactly the variables in EnvVars: the generated
// configuration reference lists every one and nothing else.
func TestEnvVarsAreWhatLoadConfigReads(t *testing.T) {
	read := map[string]bool{}
	if _, err := LoadConfig(func(k string) string { read[k] = true; return "" }); err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{}
	for _, v := range EnvVars {
		if listed[v.Name] {
			t.Errorf("%s is listed twice", v.Name)
		}
		listed[v.Name] = true
		if !read[v.Name] {
			t.Errorf("%s is in EnvVars but LoadConfig never reads it", v.Name)
		}
	}
	for k := range read {
		if !listed[k] {
			t.Errorf("LoadConfig reads %s, which is not in EnvVars (add it to config_vars.go)", k)
		}
	}
}

// Every CADENZA_* name the server's code spells out is in EnvVars, so a
// variable read outside LoadConfig's happy path is listed too.
func TestEveryVariableInTheCodeIsListed(t *testing.T) {
	// Not a server setting: it says where the installer put the settings
	// file, and the reference lists it with the CLI's variables.
	const installer = "CADENZA_CONFIG_DIR"
	literal := regexp.MustCompile(`"(CADENZA_[A-Z0-9_]+)"`)
	for _, dir := range []string{".", filepath.Join("..", "..", "cmd", "cadenza-server")} {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range literal.FindAllStringSubmatch(string(src), -1) {
				if m[1] != installer && !slices.ContainsFunc(EnvVars, func(v EnvVar) bool { return v.Name == m[1] }) {
					t.Errorf("%s reads %s, which is not in EnvVars", f, m[1])
				}
			}
		}
	}
}

func TestEnvVarsAreDocumented(t *testing.T) {
	groups := []string{GroupServer, GroupStorage, GroupPush, GroupAccounts, GroupSignIn, GroupHosted, GroupApps, GroupOps}
	for _, v := range EnvVars {
		if v.About == "" || !strings.HasSuffix(v.About, ".") {
			t.Errorf("%s needs a description ending in a full stop", v.Name)
		}
		if v.Mode != InAnyMode && v.Mode != InLocalMode && v.Mode != InPublicMode {
			t.Errorf("%s: mode %q", v.Name, v.Mode)
		}
		if !slices.Contains(groups, v.Group) {
			t.Errorf("%s: group %q", v.Name, v.Group)
		}
	}
	if envDefault("CADENZA_S3_REGION") != "us-east-1" || envDefault("CADENZA_NOT_A_SETTING") != "" {
		t.Error("envDefault")
	}
}

func TestFairUseSetting(t *testing.T) {
	if _, err := LoadConfig(env(map[string]string{"CADENZA_FAIR_USE": "maybe"})); err == nil {
		t.Error("invalid fair use setting accepted")
	}
	for _, v := range []string{"", "on", "off"} {
		c := containerConfig(t, map[string]string{"CADENZA_FAIR_USE": v})
		if usecaseSettings(c).Account.FairUseOff != (v == "off") {
			t.Errorf("unexpected policy for %q", v)
		}
	}
}
