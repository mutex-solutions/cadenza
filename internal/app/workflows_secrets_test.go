package app

import (
	"io/fs"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
)

// secretPrefixes are the starts of the secrets the server makes, as its code
// names them.
func secretPrefixes(t *testing.T) map[string]bool {
	t.Helper()
	literal := regexp.MustCompile(`"(cz_[a-z]+_)"`)
	found := map[string]bool{}
	code := os.DirFS("..")
	err := fs.WalkDir(code, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		body, err := fs.ReadFile(code, path)
		for _, m := range literal.FindAllSubmatch(body, -1) {
			found[string(m[1])] = true
		}
		return err
	})
	if err != nil || len(found) < 11 {
		t.Fatalf("found only %v: %v", found, err)
	}
	return found
}

// The secret scan knows every kind of secret the server makes, by how it
// starts.
func TestTheSecretScanKnowsEverySecretWeMake(t *testing.T) {
	config, err := os.ReadFile("../../.gitleaks.toml")
	if err != nil {
		t.Fatal(err)
	}
	rule := regexp.MustCompile(`id = "cadenza-key"\ndescription = ".*"\nregex = '''(.+)'''\nkeywords = \["(\w+)"\]\n`).FindSubmatch(config)
	if rule == nil {
		t.Fatal(".gitleaks.toml has no rule cadenza-key with one keyword")
	}
	secret, keyword := regexp.MustCompile(string(rule[1])), string(rule[2])
	for prefix := range secretPrefixes(t) {
		made := prefix + strings.Repeat("aB3-_xY", 6) + "Z" // as long as kernel.NewSecret's
		if !strings.Contains(made, keyword) || secret.FindString("Authorization: Bearer "+made+"\n") != made {
			t.Errorf("the secret scan does not find %s…", prefix)
		}
	}
	if secret.MatchString("cz_mk_short cz_setup_token_needed") {
		t.Error("the secret scan finds what is no secret")
	}
}

// Posts hide every kind of secret the server makes, except the invitations,
// which people pass on.
func TestPostsHideEverySecretWeMake(t *testing.T) {
	passedOn := map[string]bool{"cz_in_": true, "cz_inv_": true, "cz_join_": true}
	for prefix := range secretPrefixes(t) {
		text := "it is " + prefix + strings.Repeat("aB3-_xY", 6) + "Z here" // as long as kernel.NewSecret's
		want := "it is [redacted cadenza-key] here"
		if passedOn[prefix] {
			want = text
		}
		if got := media.Redact(text); got != want {
			t.Errorf("%s… in a post shows as %q, want %q", prefix, got, want)
		}
	}
}
