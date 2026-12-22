package cadenzafile

import (
	"bytes"
	"fmt"
	"html"
	"net/url"
	"time"

	"github.com/mutex-solutions/cadenza/internal/media"
)

// pageHead and pageFoot surround the readable page: plain HTML with no
// scripts, the text shown as written, and links to the files next to it in
// the ZIP. It is written without html/template, which makes the linker keep
// every exported method in the program; esc escapes each value instead.
const (
	pageHead = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; img-src 'self'">
<title>%s</title>
<style>body{font:16px/1.5 system-ui,sans-serif;max-width:46rem;margin:2rem auto;padding:0 1rem}pre{white-space:pre-wrap}small{color:#666}</style>
</head><body>
<h1>%s</h1>
<p><small>Version %d · from %s (%s) · %s</small></p>
`
	pageFoot = `
<p><small>A Cadenza file. Open it in Cadenza to see it as it was made; this page is for reading without Cadenza.</small></p>
</body></html>
`
)

func esc(s string) string { return html.EscapeString(s) }

// Page renders the readable page for m: its text, then its filled
// templates as plain text, then links to its files.
func Page(m Manifest, c Content) []byte {
	var b bytes.Buffer
	title := esc(m.Artifact.Title)
	fmt.Fprintf(&b, pageHead, title, title, m.Artifact.Version, esc(m.Sender.Name), esc(m.Sender.Fingerprint()),
		time.UnixMilli(m.CreatedAt).UTC().Format("2 Jan 2006"))
	for _, text := range []string{c.Body, c.Text} {
		if text != "" {
			fmt.Fprintf(&b, "<pre>%s</pre>\n", esc(text))
		}
	}
	if files := m.Artifact.kept(); len(files) > 0 {
		b.WriteString("<h2>Files</h2><ul>")
		for _, f := range files {
			fmt.Fprintf(&b, `<li><a href="files/%s" download="%s">%s</a> <small>%s</small></li>`,
				url.PathEscape(f.SHA256), esc(f.Name), esc(f.Name), media.HumanSize(f.Size))
		}
		b.WriteString("</ul>")
	}
	b.WriteString(pageFoot)
	return b.Bytes()
}
