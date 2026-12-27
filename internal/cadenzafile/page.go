package cadenzafile

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/media"
)

// The readable page is plain HTML with no scripts: the text shown as
// written, and links to the files next to it in the ZIP. It is written by
// hand instead of with html/template, which would keep every unused method
// of every library in the programs that link it; the tests compare it byte
// for byte with testdata/page.html, the same page as a template.
const (
	pageHead = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; img-src 'self'">
<title>`
	pageStyle = `</title>
<style>body{font:16px/1.5 system-ui,sans-serif;max-width:46rem;margin:2rem auto;padding:0 1rem;overflow-wrap:anywhere}pre{white-space:pre-wrap}small{color:#666}</style>
</head><body>
<h1`
	pageFoot = `<p><small>A Cadenza file. Open it in Cadenza to see it as it was made; this page is for reading without Cadenza.</small></p>
</body></html>
`
)

// Page renders the readable page for m: its text, then its filled
// templates as plain text, then links to its files.
func Page(m Manifest, c Content) ([]byte, error) {
	var b bytes.Buffer
	lang := ""
	if m.Artifact.Lang != "" {
		lang = ` lang="` + escText(m.Artifact.Lang) + `"`
	}
	b.WriteString(pageHead + escText(m.Artifact.Title) + pageStyle + lang + ">" + escText(m.Artifact.Title) + "</h1>\n<p><small>Version " +
		strconv.Itoa(m.Artifact.Version) + " · from " + escText(m.Sender.Name) + " (" + escText(m.Sender.Fingerprint()) + ") · " +
		escText(time.UnixMilli(m.CreatedAt).UTC().Format("2 Jan 2006 UTC")) + "</small></p>\n")
	if m.Artifact.Lang != "" {
		b.WriteString("<div" + lang + ">")
	}
	if m.Artifact.Kind == "drawing" {
		files := m.Artifact.Files
		if len(files) > 0 && (files[0].Type == "image/png" || files[0].Type == "image/webp") {
			b.WriteString(`<img src="files/` + escPath(files[0].SHA256) + `" alt="` + escText(m.Artifact.Title) + `" style="max-width:100%">`)
		} else {
			b.WriteString(`<p lang="en">This file has no picture of the drawing. Open it in Cadenza to see it.</p>`)
		}
	}
	for _, text := range []string{c.Body, c.Text} {
		if text != "" {
			b.WriteString("<pre>" + escText(text) + "</pre>\n")
		}
	}
	if kept := m.Artifact.kept(); len(kept) > 0 {
		b.WriteString(`<h2 lang="en">Files</h2><ul>`)
		for _, f := range kept {
			b.WriteString(`<li><a href="files/` + escPath(f.SHA256) + `" download="` + escText(f.Name) + `">` + escText(f.Name) +
				"</a> <small>" + escText(media.HumanSize(f.Size)) + "</small></li>")
		}
		b.WriteString("</ul>")
	}
	if m.Artifact.Lang != "" {
		b.WriteString("</div>")
	}
	b.WriteString("\n" + pageFoot)
	return b.Bytes(), nil
}

var textEscaper = strings.NewReplacer(
	"\x00", "\uFFFD", `"`, "&#34;", "&", "&amp;", "'", "&#39;", "+", "&#43;", "<", "&lt;", ">", "&gt;")

// escText escapes a value for element text and for a quoted attribute, as
// html/template does.
func escText(s string) string { return textEscaper.Replace(s) }

// escPath escapes a value for the path of a quoted address: every byte an
// address may not hold is percent-encoded.
func escPath(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case strings.IndexByte("!#$&*+,/:;=?@[]-._~", c) >= 0,
			'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9',
			c == '%' && i+2 < len(s) && isHex(s[i+1]) && isHex(s[i+2]):
			b.WriteByte(c)
		default:
			fmt.Fprintf(&b, "%%%02x", c)
		}
	}
	return escText(b.String())
}

func isHex(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}
