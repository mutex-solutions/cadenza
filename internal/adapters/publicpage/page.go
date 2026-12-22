package publicpage

import (
	"encoding/json"
	"fmt"
	"strings"
)

// The page's HTML, written in Go rather than with html/template: that package
// finds methods by name at run time, which makes the linker keep every
// exported method of every type in the server (about 8 MB, most of it unused
// S3 API). put escapes every string it is given, so a value is only ever
// written as HTML when its type is markup.

// markup is HTML from this server: constants, and text it already escaped or
// sanitized. put writes it as it is.
type markup string

// put writes format to b with every string argument escaped for text and for
// quoted attributes. Attributes in format are always quoted.
func put(b *strings.Builder, format string, args ...any) {
	for i, a := range args {
		if s, ok := a.(string); ok {
			args[i] = esc(s)
		}
	}
	fmt.Fprintf(b, format, args...)
}

// webURL is u for an href or src: a path, or an http, https or mailto address.
// Any other scheme (javascript:, data:) becomes "#".
func webURL(u string) string {
	scheme, _, found := strings.Cut(u, ":")
	if !found || strings.Contains(scheme, "/") {
		return u
	}
	switch strings.ToLower(scheme) {
	case "http", "https", "mailto":
		return u
	}
	return "#"
}

// pageHTML is the whole page: a copy, or a message with an optional form.
func pageHTML(v view) (string, error) {
	var b strings.Builder
	put(&b, `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex, nofollow">
<meta name="referrer" content="%s">
<title>%s · Cadenza</title>
<style>%s</style>
</head>
<body>
<main>`, referrerPolicy, v.Title, markup(style))
	if v.App != nil {
		appBarHTML(&b, v.App)
	}
	if v.Copy != nil {
		if err := copyHTML(&b, v); err != nil {
			return "", err
		}
	} else {
		messageHTML(&b, v)
	}
	footerHTML(&b, v)
	b.WriteString("\n</main>\n</body>\n</html>\n")
	return b.String(), nil
}

func appBarHTML(b *strings.Builder, a *appBar) {
	// Open is a cadenza: link this server made, so webURL would refuse it.
	put(b, "\n"+`<aside class="app"><span>Have the Cadenza app?</span> <a class="open" href="%s">Open in Cadenza</a>`, a.Open)
	if a.Get != "" {
		put(b, ` <a class="get" href="%s" rel="noopener">Get the app</a>`, webURL(a.Get))
	}
	b.WriteString("</aside>")
}

func copyHTML(b *strings.Builder, v view) error {
	put(b, `
<header>
<p class="by">%s</p>
<h1>%s</h1>
<p class="meta">Version %d · %s</p>
</header>`, v.By, v.Copy.Content.Title, v.Copy.Content.Version, v.Note)
	if v.Summary != "" {
		put(b, `<section class="summary">%s</section>`, v.Summary)
	}
	if len(v.Post) > 0 || v.Live != "" {
		// Marshal writes <, > and & as \u escapes, so the data can't end the script element.
		post, err := json.Marshal(v.Post)
		if err != nil {
			return fmt.Errorf("a copy's attachments: %w", err)
		}
		put(b, "\n"+`<div id="cz-view" data-base="%s"`, v.Base)
		if v.Live != "" {
			put(b, ` data-copy="%s"`, v.Live)
		}
		put(b, ` hidden></div>
<script type="application/json" id="cz-post">%s</script>`, markup(post))
	}
	b.WriteString(`
<script src="/viewer/viewer-page.js" defer></script>
<div id="cz-fallback">`)
	for _, p := range v.Parts {
		b.WriteString("\n" + `<section class="part">`)
		switch {
		case p.Image:
			put(b, `<img src="%s" alt="%s">`, webURL(p.Href), p.Name)
		case p.Href != "":
			put(b, `<p><a href="%s" rel="noopener">%s</a></p>`, webURL(p.Href), p.Name)
		default:
			put(b, "%s", p.Slots)
		}
		b.WriteString("\n</section>")
	}
	b.WriteString("\n</div>")
	return nil
}

func messageHTML(b *strings.Builder, v view) {
	put(b, "\n<h1>%s</h1>\n<p>%s</p>", v.Title, v.Message)
	if v.Link != nil {
		put(b, "\n"+`<p><a href="%s">%s</a></p>`, webURL(v.Link.Href), v.Link.Text)
	}
	if v.Form != nil {
		formHTML(b, v.Form)
	}
}

func formHTML(b *strings.Builder, f *form) {
	put(b, `
<form method="post" action="%s">
<input type="hidden" name="token" value="%s">
<input type="hidden" name="csrf" value="%s">`, webURL(f.Action), f.Token, f.CSRF)
	if f.TurnstileKey != "" {
		put(b, `
<div class="cf-turnstile" data-sitekey="%s" data-action="%s" data-appearance="interaction-only" data-size="flexible" data-theme="auto" data-refresh-expired="auto"></div>
<script src="https://challenges.cloudflare.com/turnstile/v0/api.js" async defer></script>`, f.TurnstileKey, f.TurnstileAction)
	}
	put(b, "\n"+`<button type="submit">%s</button>`+"\n</form>", f.Button)
}

func footerHTML(b *strings.Builder, v view) {
	if v.Report == "" && v.Remove == "" {
		return
	}
	b.WriteString("\n<footer>")
	if v.Report != "" {
		put(b, `<a href="%s" rel="nofollow">Report this page</a>`, webURL(v.Report))
	}
	if v.Remove != "" {
		put(b, ` <a href="%s" rel="nofollow">Remove this page</a>`, webURL(v.Remove))
	}
	b.WriteString("\n</footer>")
}
