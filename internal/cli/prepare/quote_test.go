package prepare

import (
	"strings"
	"testing"
)

// A command shown on Windows has to mean the same in PowerShell and in cmd: a
// path either would read as more than a name isn't put into one.
func TestPathsInWindowsCommands(t *testing.T) {
	for path, want := range map[string]string{
		`clip.mkv`:               `clip.mkv`,
		`C:\my clips\a.mkv`:      `"C:\my clips\a.mkv"`,
		`C:\it's; R&D (1)\a.mkv`: `"C:\it's; R&D (1)\a.mkv"`,
		`C:\Vidéos\a.mkv`:        `"C:\Vidéos\a.mkv"`,
		`C:\a$(b)\a.mkv`:         "",
		"C:\\a`b\\a.mkv":         "",
		`C:\%TEMP%\a.mkv`:        "",
		"C:\\a\u201d;b\\a.mkv":   "",
		`C:\a!b!\a.mkv`:          "",
		"C:\\a\nb.mkv":           "",
	} {
		word, ok := QuotePath("windows", path)
		if ok != (want != "") || ok && word != want {
			t.Errorf("%q: got %s, %v; want %s", path, word, ok, want)
		}
		fix := ffmpegFix("windows", path, convertedName(path))
		if want != "" && !strings.Contains(fix, " -i "+want+" ") {
			t.Errorf("%q: the command is %s", path, fix)
		}
		if want == "" && (strings.Contains(fix, path) || strings.Contains(fix, "ffmpeg -i") || !strings.Contains(fix, "rename")) {
			t.Errorf("%q: the advice is %s", path, fix)
		}
	}
	if word, ok := QuotePath("linux", "it's $5.mkv"); !ok || word != `'it'\''s $5.mkv'` {
		t.Errorf("on Linux: %s, %v", word, ok)
	}
}
