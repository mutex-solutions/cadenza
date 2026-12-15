package cadenzafile

import (
	"bytes"
	"fmt"
	"html/template"
	"time"

	"github.com/mutex-solutions/cadenza/internal/media"
)

// pageTemplate is the readable page: plain HTML with no scripts, the text
// shown as written, and links to the files next to it in the ZIP.
var pageTemplate = template.Must(template.New("page").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; img-src 'self'">
<title>{{.Title}}</title>
<style>body{font:16px/1.5 system-ui,sans-serif;max-width:46rem;margin:2rem auto;padding:0 1rem}pre{white-space:pre-wrap}small{color:#666}</style>
</head><body>
<h1>{{.Title}}</h1>
<p><small>Version {{.Version}} · from {{.Sender}} ({{.Fingerprint}}) · {{.When}}</small></p>
<pre>{{.Body}}</pre>
{{if .Files}}<h2>Files</h2><ul>{{range .Files}}<li><a href="files/{{.SHA256}}" download="{{.Name}}">{{.Name}}</a> <small>{{.Size}}</small></li>{{end}}</ul>{{end}}
<p><small>A Cadenza file. Open it in Cadenza to see it as it was made; this page is for reading without Cadenza.</small></p>
</body></html>
`))

type pageFile struct{ SHA256, Name, Size string }

// Page renders the readable page for m and its text.
func Page(m Manifest, body string) ([]byte, error) {
	files := make([]pageFile, 0, len(m.Artifact.Files))
	for _, f := range m.Artifact.Files {
		files = append(files, pageFile{SHA256: f.SHA256, Name: f.Name, Size: media.HumanSize(f.Size)})
	}
	var b bytes.Buffer
	err := pageTemplate.Execute(&b, map[string]any{
		"Title": m.Artifact.Title, "Version": m.Artifact.Version, "Sender": m.Sender.Name, "Fingerprint": m.Sender.Fingerprint(),
		"When": time.UnixMilli(m.CreatedAt).UTC().Format("2 Jan 2006"), "Body": body, "Files": files,
	})
	if err != nil {
		return nil, fmt.Errorf("cadenzafile: readable page: %w", err)
	}
	return b.Bytes(), nil
}
