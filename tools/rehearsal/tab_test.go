package main

import (
	"os"
	"regexp"
	"testing"
)

// The script opens the web app of whichever release the upgrade starts from,
// so it has to know what each of them calls the text of a note.
func TestOldTabFindsTheNoteOfEveryRelease(t *testing.T) {
	read := func(path, find string) string {
		t.Helper()
		text, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		found := regexp.MustCompile(find).FindSubmatch(text)
		if found == nil {
			t.Fatalf("%s has nothing like %s", path, find)
		}
		return string(found[1])
	}
	today := read("../../client/packages/strings/src/screens/noteEditor.ts", `"([^"]+ text)"`)
	name := read("../../client/e2e/src/rehearsal/old-tab.ts", `const note = .*\{ name: (.+) \}\);`)
	field := regexp.MustCompile("^" + regexp.QuoteMeta(name[1:len(name)-1]) + "$")
	if name[0] == '/' {
		field = regexp.MustCompile(name[1 : len(name)-1])
	}
	for release, label := range map[string]string{"v0.3.7 to v0.3.14": "Canvas text", "today": today} {
		if !field.MatchString(label) {
			t.Errorf("%s: the script looks for %s, the field is called %q", release, name, label)
		}
	}
}
