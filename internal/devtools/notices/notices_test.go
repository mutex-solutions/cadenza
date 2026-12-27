package notices

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
)

func TestRenderCreditsEachComponentAndWritesEachTextOnce(t *testing.T) {
	mit := func(who string) []Text {
		return []Text{{File: "LICENSE", Body: "Copyright " + who + "\r\n\r\nDo what you like.  \n"}}
	}
	parts := []Component{
		{Ecosystem: "npm", Name: "b", Version: "2.0.0", License: "MIT", Texts: mit("Ann")},
		{Ecosystem: "npm", Name: "a", Version: "1.0.0", License: "MIT", Texts: mit("Ann")},
		{Ecosystem: "go", Name: "example.org/c", Version: "v1.2.3", License: "MIT", Texts: mit("Bo")},
	}
	got, err := Render(parts)
	if err != nil {
		t.Fatal(err)
	}
	slices.Reverse(parts)
	if again, err := Render(parts); err != nil || !bytes.Equal(again, got) {
		t.Errorf("the order the parts come in must not matter: %v", err)
	}
	for _, want := range []string{
		"\ngo example.org/c@v1.2.3\n    MIT, https://pkg.go.dev/example.org/c@v1.2.3\n",
		"\nnpm a@1.0.0\n    MIT, https://www.npmjs.com/package/a/v/1.0.0\n",
		"\nnpm a@1.0.0 (LICENSE)\nnpm b@2.0.0 (LICENSE)\n\nCopyright Ann\n\nDo what you like.\n",
	} {
		if !strings.Contains(string(got), want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	if strings.Count(string(got), "Copyright Ann") != 1 {
		t.Error("a text two packages share is written once")
	}
	if _, err := Render([]Component{{Ecosystem: "npm", Name: "bare", Version: "1.0.0"}}); err == nil || !strings.Contains(err.Error(), "npm bare@1.0.0") {
		t.Errorf("a component without a licence text must fail by name: %v", err)
	}
}

// The apps show the text on narrow screens, where a line ended by hand breaks a sentence in two.
func TestTheOpeningIsForReaders(t *testing.T) {
	for name, render := range map[string]func([]Component) ([]byte, error){"programs": Render, "phone": RenderPhone} {
		got, err := render([]Component{{Ecosystem: "npm", Name: "a", Version: "1.0.0", License: "MIT", Texts: []Text{{File: "LICENSE", Body: "Do what you like."}}}})
		if err != nil {
			t.Fatal(err)
		}
		opening, rest, _ := strings.Cut(string(got), "\nnpm a@1.0.0\n")
		for _, p := range strings.Split(strings.TrimSpace(opening), "\n\n")[1:] {
			if strings.Contains(p, "\n") || !strings.HasSuffix(p, ".") {
				t.Errorf("%s: a paragraph of the opening is one line of whole sentences: %q", name, p)
			}
		}
		if note := "This file is generated: go run ./cmd/cadenza-check notices -update\n"; strings.Contains(opening, "generated") || !strings.HasSuffix(rest, note) {
			t.Errorf("%s: how the file is made stands at its end, not in the opening", name)
		}
	}
}

func TestTextsFindsTheLicencesBesideACopiedPackage(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{
		"LICENSE": "own", "NOTICE.txt": "notice", "license.go": "package p", "README.md": "no", "LICENSE-APACHE": "second",
		"copied/LICENSE": "copied", "copied/deep/code.go": "package q", "other/LICENSE": "not linked",
	} {
		file := filepath.Join(root, name)
		if err := errors.Join(os.MkdirAll(filepath.Dir(file), 0o700), os.WriteFile(file, []byte(body), 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	texts, err := Texts(root, filepath.Join(root, "copied", "deep"))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, x := range texts {
		got = append(got, x.File+"="+x.Body)
	}
	want := []string{"copied/LICENSE=copied", "LICENSE=own", "LICENSE-APACHE=second", "NOTICE.txt=notice"}
	if !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
}

// packed writes files as an archive of the kind its name says.
func packed(t *testing.T, name string, files map[string][]byte) string {
	t.Helper()
	var buf bytes.Buffer
	var errs []error
	if strings.HasSuffix(name, ".zip") {
		z := zip.NewWriter(&buf)
		for f, body := range files {
			w, err := z.Create(f)
			if err != nil {
				t.Fatal(err)
			}
			_, err = w.Write(body)
			errs = append(errs, err)
		}
		errs = append(errs, z.Close())
	} else {
		tw := tar.NewWriter(&buf)
		for f, body := range files {
			errs = append(errs, tw.WriteHeader(&tar.Header{Name: f, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg}))
			_, err := tw.Write(body)
			errs = append(errs, err)
		}
		errs = append(errs, tw.Close())
	}
	body := buf.Bytes()
	if strings.HasSuffix(name, ".gz") {
		var small bytes.Buffer
		gz := gzip.NewWriter(&small)
		_, err := gz.Write(body)
		errs = append(errs, err, gz.Close())
		body = small.Bytes()
	}
	file := filepath.Join(t.TempDir(), name)
	if err := errors.Join(append(errs, os.WriteFile(file, body, 0o600))...); err != nil {
		t.Fatal(err)
	}
	return file
}

// The running test is a Go program like any other, so it stands in for one.
func TestCheckReadsWhatWasPackaged(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	program, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]byte{"LICENSE": []byte("apache"), "NOTICE": []byte("us"), File: []byte("all of it")}
	with := func(folder, name string, body []byte) map[string][]byte {
		files := map[string][]byte{name: body, "share/LICENSE": []byte("somebody else's")}
		for f, b := range want {
			files[folder+f] = b
		}
		return files
	}
	for _, c := range []struct {
		name  string
		files map[string][]byte
		want  []string
	}{
		{"cadenza_linux_amd64.tar.gz", with("", "cadenza", program), nil},
		{"cadenza_windows_amd64.zip", with("", "cadenza.exe", program), nil},
		{"image.tar", with("licenses/", "cadenza-server", program), nil},
		{"cadenza-compose.tar.gz", map[string][]byte{"up.sh": nil, "LICENSE": want["LICENSE"], "NOTICE": want["NOTICE"]}, nil},
		{"bare-compose.tar.gz", map[string][]byte{"up.sh": nil}, []string{"LICENSE is missing", "NOTICE is missing"}},
		{"bare-image.tar", map[string][]byte{"cadenza-web": program}, []string{"LICENSE is missing", "NOTICE is missing", File + " is missing"}},
	} {
		got, err := Check(packed(t, c.name, c.files), want)
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s: %q %v, want %q", c.name, got, err, c.want)
		}
	}
	old := with("", "cadenza", program)
	old[File] = []byte("an older one")
	if got, err := Check(packed(t, "old.tar.gz", old), want); err != nil || !slices.Equal(got, []string{File + " is not the repository's"}) {
		t.Errorf("an old file: %q %v", got, err)
	}
	if _, err := Check(packed(t, "odd.tar", with("", "cadenza", []byte("#!/bin/sh"))), want); err == nil {
		t.Error("a program that can't be read must fail the check")
	}
}

func TestAModuleNobodyCreditsIsNamed(t *testing.T) {
	credits := []byte("Third party\n\ngo example.org/a@v1.0.0\n    MIT\ngo example.org/b/v2@v2.1.0\n    MIT\n")
	deps := []*debug.Module{
		{Path: "example.org/a", Version: "v1.0.0"},
		{Path: "example.org/b/v2", Version: "v2.1.1"},
		{Path: "example.org/fork", Version: "v1.0.0", Replace: &debug.Module{Path: "example.org/a", Version: "v1.0.0"}},
		{Path: "example.org/new", Version: "v0.1.0"},
	}
	want := []string{"go example.org/b/v2@v2.1.1", "go example.org/new@v0.1.0"}
	if got := uncredited(deps, credits); !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
}

func TestWebCreditsEditorAndFonts(t *testing.T) {
	text, err := Render([]Component{{Ecosystem: "npm", Name: "@excalidraw/excalidraw", Version: "0.18.1", License: "MIT"}, {Ecosystem: "npm", Name: "@radix-ui/react-tabs", Version: "1.0.2", License: "MIT"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"2020 Excalidraw", "WorkOS", "Nunito", "SIL OPEN FONT LICENSE"} {
		if !strings.Contains(string(text), want) {
			t.Errorf("missing credit for %s", want)
		}
	}
}
