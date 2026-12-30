package webapp

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Cloudflare Pages serves the same build as Site, from static files: the
// hosted web app. Everything Site decides at run time is written out here
// from the same code, so the two cannot drift. Pages falls back to
// index.html for app routes because the build has no top-level 404.html; the
// 404.html under assets/ and .well-known/ keeps a missing file there a 404,
// as Site answers.

const pagesNotFound = "<!doctype html><meta charset=\"utf-8\"><title>Not found</title><p>Not found.</p>\n"

// pagesDefaultHeaders are headers Pages adds to static files that Site never
// sends: removed from every response.
var pagesDefaultHeaders = []string{"Access-Control-Allow-Origin"}

// WritePages copies the build in from into out, which must be empty or
// missing, without the build's compressed copies (Pages compresses on its
// own), and adds the files Pages needs to serve it as Site would.
func WritePages(c SiteConfig, from fs.FS, out string) error {
	if _, err := fs.Stat(from, "index.html"); err != nil {
		return errors.New("the web app build has no index.html: build it first (pnpm --filter @cadenza/web build in client/)")
	}
	if _, err := fs.Stat(from, "404.html"); err == nil {
		return errors.New("the web app build has a top-level 404.html, which would turn off Pages' fallback to index.html")
	}
	if entries, err := os.ReadDir(out); err == nil && len(entries) > 0 {
		return fmt.Errorf("%s is not empty", out)
	}
	if err := copyBuild(from, out); err != nil {
		return err
	}
	keys, err := newKeysPage(from, nil, c.APIURL)
	if err != nil {
		return err
	}
	files := pagesFiles(c, keys)
	for name, body := range files {
		if err := writeFile(filepath.Join(out, filepath.FromSlash(name)), body); err != nil {
			return err
		}
	}
	return nil
}

// copyBuild copies every file of the build except compressed copies. A
// build pruned for embedding (make web) lacks the originals and is refused.
func copyBuild(from fs.FS, out string) error {
	return fs.WalkDir(from, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path.Base(p) == ".gitkeep" {
			return err
		}
		if base, isCopy := compressedBase(p); isCopy {
			if _, err := fs.Stat(from, base); err != nil {
				return fmt.Errorf("the web app build has %s without %s: use the unpruned build (client/apps/web/dist)", p, base)
			}
			return nil
		}
		b, err := fs.ReadFile(from, p)
		if err != nil {
			return err
		}
		return writeFile(filepath.Join(out, filepath.FromSlash(p)), b)
	})
}

func writeFile(name string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil { //nolint:gosec // published web files, meant to be world-readable
		return err
	}
	return os.WriteFile(name, b, 0o644) //nolint:gosec // published web files, meant to be world-readable
}

func pagesFiles(c SiteConfig, keys *keysPage) map[string][]byte {
	files := map[string][]byte{
		"config.js":             configJS(c.APIURL),
		"healthz":               []byte(healthBody),
		"_headers":              pagesHeaders(c, keys),
		"_redirects":            pagesRedirects(c.APIURL, keys),
		assetsDir + "/404.html": []byte(pagesNotFound),
		".well-known/404.html":  []byte(pagesNotFound),
	}
	if keys != nil {
		files[keysPageFile] = keys.body
	}
	for name, body := range wellKnownFiles(c) {
		files[name] = body
	}
	return files
}

func wellKnownFiles(c SiteConfig) map[string][]byte {
	files := map[string][]byte{}
	if b := c.Apps.AssetLinks(); b != nil {
		files[".well-known/assetlinks.json"] = b
	}
	if b := c.Apps.AppleAppSiteAssociation(); b != nil {
		files[".well-known/apple-app-site-association"] = b
	}
	return files
}

// pagesHeaders is the _headers file. Pages joins a header set by two
// matching rules, so each rule detaches a header before setting it; rules
// apply in file order, the broad one first.
func pagesHeaders(c SiteConfig, keys *keysPage) []byte {
	security := http.Header{}
	// A static file can't follow the browser's list of added servers, so with
	// web sources on their pictures may come from anywhere they can be.
	SetSecurityHeaders(security, c.policy(WebSourceOrigins), true)
	security.Set("Cache-Control", cacheRevalidate)
	var b bytes.Buffer
	b.WriteString("# Written by cadenza-web pages from the same code as the cadenza-web image; do not edit.\n")
	writeRule(&b, "/*", security, pagesDefaultHeaders...)
	writeRule(&b, "/"+assetsDir+"/*", http.Header{"Cache-Control": {cacheImmutable}})
	frame := http.Header{}
	setPageFrameHeaders(frame)
	writeRule(&b, "/"+pageFrame, frame)
	if keys != nil {
		page := http.Header{}
		keys.setHeaders(page)
		writeRule(&b, keysHome, page)
		writeRule(&b, keysHome+"/*", page)
		// Pages also serves the file by its own name, with and without the ending.
		// Rules are compared with the address as it was written, so the app shows keys
		// at the addresses above only (client/apps/web/src/app/keysPage.ts).
		writeRule(&b, "/"+strings.TrimSuffix(keysPageFile, ".html")+"*", page)
	}
	writeRule(&b, "/healthz", http.Header{"Cache-Control": {cacheHealth}, "Content-Type": {healthType}})
	for _, name := range slices.Sorted(maps.Keys(wellKnownFiles(c))) {
		writeRule(&b, "/"+name, http.Header{"Cache-Control": {cacheWellKnown}, "Content-Type": {wellKnownType}})
	}
	return b.Bytes()
}

func writeRule(b *bytes.Buffer, pattern string, h http.Header, remove ...string) {
	b.WriteString("\n" + pattern + "\n")
	for _, name := range remove {
		b.WriteString("  ! " + name + "\n")
	}
	for _, name := range slices.Sorted(maps.Keys(h)) {
		b.WriteString("  ! " + name + "\n  " + name + ": " + h.Get(name) + "\n")
	}
}

// pagesRedirects is the _redirects file: the server pages go to the API host
// with the status Site uses, and the addresses of keys show their own page.
func pagesRedirects(api string, keys *keysPage) []byte {
	var b strings.Builder
	b.WriteString("# Written by cadenza-web pages: the script-free pages live on the API host.\n")
	for _, prefix := range serverPages {
		b.WriteString(prefix + "* " + api + prefix + ":splat " + strconv.Itoa(serverPageRedirect) + "\n")
	}
	if keys != nil {
		// Pages names a page without its ending, and would send a browser there from the name with it.
		page := " /" + strings.TrimSuffix(keysPageFile, ".html") + " 200\n"
		b.WriteString(keysHome + page + keysHome + "/*" + page)
	}
	return []byte(b.String())
}
