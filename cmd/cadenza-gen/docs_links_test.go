package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode"
)

// Every relative link in docs/ and the README goes to a file that exists,
// and every #anchor to a heading in it (as GitHub makes anchors).
func TestDocsLinksResolve(t *testing.T) {
	root := filepath.Join("..", "..")
	var files []string
	err := filepath.WalkDir(filepath.Join(root, "docs"), func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(path, ".md") {
			files = append(files, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	files = append(files, filepath.Join(root, "README.md"))
	anchorsOf := map[string]map[string]bool{}
	for _, file := range files {
		text, err := os.ReadFile(file) //nolint:gosec // the repository's own docs
		if err != nil {
			t.Fatal(err)
		}
		for _, target := range linkTargets(string(text)) {
			if p := linkProblem(file, target, anchorsOf); p != "" {
				t.Errorf("%s: %s: %s", file, target, p)
			}
		}
	}
}

// linkProblem says what is wrong with one link from file, or "".
func linkProblem(file, target string, anchorsOf map[string]map[string]bool) string {
	if regexp.MustCompile(`^[a-z][a-z0-9+.-]*:`).MatchString(target) {
		return ""
	}
	path, hash, _ := strings.Cut(target, "#")
	dest := file
	if path != "" {
		dest = filepath.Join(filepath.Dir(file), filepath.FromSlash(path))
	}
	if _, err := os.Stat(dest); err != nil {
		return "no such file"
	}
	if hash == "" || !strings.HasSuffix(dest, ".md") {
		return ""
	}
	if anchorsOf[dest] == nil {
		text, err := os.ReadFile(dest) //nolint:gosec // the repository's own docs
		if err != nil {
			return err.Error()
		}
		anchorsOf[dest] = headingAnchors(string(text))
	}
	if !anchorsOf[dest][hash] {
		return "no heading for #" + hash
	}
	return ""
}

var (
	fencedCode = regexp.MustCompile("(?ms)^(```|~~~)[^\n]*\n.*?^```[^\n]*$")
	inlineCode = regexp.MustCompile("`[^`\n]*`")
	mdLink     = regexp.MustCompile(`!?\[(?:[^\]]|\][^(])*?\]\(([^)\s]+)(?:\s+"[^"]*")?\)`)
	heading    = regexp.MustCompile(`(?m)^#{1,6}\s+(.+?)\s*#*\s*$`)
	linkText   = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
)

// prose is Markdown without code, where links and headings are examples.
func prose(md string) string {
	return inlineCode.ReplaceAllString(fencedCode.ReplaceAllString(md, ""), "")
}

// linkTargets lists every link and image target outside code.
func linkTargets(md string) []string {
	var out []string
	for _, m := range mdLink.FindAllStringSubmatch(prose(md), -1) {
		out = append(out, m[1])
	}
	return out
}

// headingAnchors are a page's heading anchors as GitHub makes them.
func headingAnchors(md string) map[string]bool {
	out := map[string]bool{}
	seen := map[string]int{}
	for _, m := range heading.FindAllStringSubmatch(fencedCode.ReplaceAllString(md, ""), -1) {
		text := strings.NewReplacer("`", "", "*", "", "_", "").Replace(linkText.ReplaceAllString(m[1], "$1"))
		out[slug(text, seen)] = true
	}
	return out
}

// slug is GitHub's anchor for a heading: lower case, punctuation dropped,
// spaces as dashes, and -1, -2… for repeats.
func slug(text string, seen map[string]int) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(text)) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.M, r) || r == '_' || r == '-':
			b.WriteRune(r)
		case unicode.IsSpace(r):
			b.WriteRune('-')
		}
	}
	base := b.String()
	n := seen[base]
	seen[base] = n + 1
	if n == 0 {
		return base
	}
	return fmt.Sprintf("%s-%d", base, n)
}

func TestLinkCheckRules(t *testing.T) {
	seen := map[string]int{}
	for text, want := range map[string]string{"From v0.1": "from-v01", "Hidden, Unpublish or Delete": "hidden-unpublish-or-delete"} {
		if got := slug(text, seen); got != want {
			t.Errorf("slug(%q) = %q, want %q", text, got, want)
		}
	}
	if slug("Steps", seen) != "steps" || slug("Steps", seen) != "steps-1" {
		t.Error("repeated headings")
	}
	md := "# Title\n\n```sh\n# not a heading\n[no](gone.md)\n```\nSee [a](b.md#c) and ![x](i.webp), not `[no](x.md)`.\n"
	if got := linkTargets(md); strings.Join(got, ",") != "b.md#c,i.webp" {
		t.Errorf("targets %v", got)
	}
	if a := headingAnchors(md); len(a) != 1 || !a["title"] {
		t.Errorf("anchors %v", a)
	}
}
