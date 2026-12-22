package media

import (
	"encoding/json"
	"os"
	"testing"
)

// The names in testdata/secretnames.json are checked here and by the apps'
// own copy of the rule, so the two cannot drift apart.
func TestSecretFileName(t *testing.T) {
	raw, err := os.ReadFile("testdata/secretnames.json")
	if err != nil {
		t.Fatal(err)
	}
	var names struct{ Secret, Plain []string }
	if err := json.Unmarshal(raw, &names); err != nil {
		t.Fatal(err)
	}
	if len(names.Secret) == 0 || len(names.Plain) == 0 {
		t.Fatal("testdata/secretnames.json has no names")
	}
	for _, name := range names.Secret {
		if !SecretFileName(name) {
			t.Errorf("SecretFileName(%q) = false, want true", name)
		}
	}
	for _, name := range names.Plain {
		if SecretFileName(name) {
			t.Errorf("SecretFileName(%q) = true, want false", name)
		}
	}
}

func TestNormalName(t *testing.T) {
	for in, want := range map[string]string{
		"Plan.PDF": "plan.pdf", "\uff21\uff22\uff23.txt": "abc.txt", "a\u200bb\u2060c": "abc", "notes. . ": "notes",
		"dir/sub/File.md": "file.md", `dir\file.md`: "file.md", "\u3000x\u3000": "x",
		"a\u00a0.": "a", "x\ufe0f\u0301": "x", "\u2024a\u3164": ".a", "dir/": "dir", "\u0130.md": "i.md",
	} {
		if got := NormalName(in); got != want {
			t.Errorf("NormalName(%q) = %q, want %q", in, got, want)
		}
	}
}
