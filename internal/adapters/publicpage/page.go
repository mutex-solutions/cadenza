package publicpage

import (
	"strconv"
	"strings"
)

// pageHTML writes a view as the whole page. It is written by hand instead of
// with html/template, which would keep every unused method of every library
// in the server binary. Every value goes through the escaper of the place it
// stands in (escape.go); testdata/page.html is the same page as a template,
// and the tests compare the two byte for byte.
func pageHTML(v view) string {
	var b strings.Builder
	writeStart(&b, v)
	if v.Copy != nil {
		writeCopy(&b, v)
	} else {
		writeMessage(&b, v)
	}
	writeEnd(&b, v)
	return b.String()
}

// writeStart writes the page up to its content.
func writeStart(b *strings.Builder, v view) {
	b.WriteString("<!doctype html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n" +
		"<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n" +
		"<meta name=\"robots\" content=\"noindex, nofollow\">\n<meta name=\"referrer\" content=\"" + v.referrer() + "\">\n" +
		"<title>" + escText(v.Title) + " · Cadenza</title>\n<style>" + style + "</style>\n</head>\n<body>\n<main")
	if v.Copy == nil {
		b.WriteString(` class="door"`)
	} else if v.Drawn {
		b.WriteString(` class="drawn"`)
	}
	b.WriteString(">")
	if v.App != nil {
		b.WriteString("\n<aside class=\"app\"><span>Have the Cadenza app?</span> " +
			`<a class="open" href="` + escAddress(v.App.Open) + `">Open in Cadenza</a>`)
		if v.App.Get != "" {
			b.WriteString(` <a class="get" href="` + escLink(v.App.Get) + `" rel="noopener">Get the app</a>`)
		}
		b.WriteString("</aside>")
	}
}

// writeEnd writes the page from the end of its content.
func writeEnd(b *strings.Builder, v view) {
	if v.Report != "" || v.Leave != "" || v.Remove != "" {
		b.WriteString("\n<footer>")
		if v.Report != "" {
			b.WriteString(`<a href="` + escLink(v.Report) + `" rel="nofollow">Report this page</a>`)
		}
		if v.Leave != "" {
			b.WriteString(` <a href="` + escLink(v.Leave) + `" rel="nofollow">Remove from my library</a>`)
		}
		if v.Remove != "" {
			b.WriteString(` <a href="` + escLink(v.Remove) + `" rel="nofollow">` + escText(v.RemoveAs) + `</a>`)
		}
		b.WriteString("\n</footer>")
	}
	b.WriteString("\n</main>\n</body>\n</html>\n")
}

// writeCopy writes a copy: its heading, the attachments as JSON for the
// viewer script, and the same attachments drawn without script.
func writeCopy(b *strings.Builder, v view) {
	b.WriteString("\n<header>")
	if v.By != "" {
		b.WriteString("\n<p class=\"by\">" + escText(v.By) + "</p>")
	}
	lang := ""
	if tag := v.Copy.Content.Post.Lang; tag != "" {
		lang = ` lang="` + escText(tag) + `"`
	}
	b.WriteString("\n<h1" + lang + ">" + escText(v.Copy.Content.Title) +
		"</h1>\n<p class=\"meta\">Version " + strconv.Itoa(v.Copy.Content.Version) + " · " + escText(v.Note) + "</p>")
	if v.Library != "" {
		b.WriteString("\n<p class=\"meta\"><a href=\"" + escLink(v.Library) + `">In your library</a></p>`)
	}
	b.WriteString("\n</header>")
	if lang != "" {
		b.WriteString("<div" + lang + ">")
	}
	if v.Summary != "" {
		b.WriteString(`<section class="summary">` + string(v.Summary) + "</section>")
	}
	if v.Copy.Content.Kind != "drawing" || v.Live != "" {
		writeViewer(b, v)
	}
	b.WriteString("\n<div id=\"cz-fallback\">")
	for _, p := range v.Parts {
		b.WriteString("\n<section class=\"part\">")
		switch {
		case p.Image:
			b.WriteString(picture(escLink(p.Href), escText(p.Name), p.Width, p.Height))
		case p.Href != "":
			b.WriteString(`<p><a href="` + escLink(p.Href) + `" rel="noopener">` + escText(p.Name) + "</a></p>")
		default:
			b.WriteString(string(p.Slots))
		}
		b.WriteString("\n</section>")
	}
	b.WriteString("\n</div>")
	if lang != "" {
		b.WriteString("</div>")
	}
}

// A public drawing needs only its picture. Personal copies still watch for withdrawal.
func writeViewer(b *strings.Builder, v view) {
	if len(v.Post) > 0 || len(v.Placed) > 0 || v.Live != "" {
		b.WriteString("\n<div id=\"cz-view\" data-base=\"" + escText(v.Base) + `"`)
		if v.Live != "" {
			b.WriteString(` data-copy="` + escText(v.Live) + `"`)
			if v.After > 0 {
				b.WriteString(` data-after="` + strconv.FormatInt(v.After, 10) + `"`)
			}
		}
		b.WriteString(" hidden></div>\n<script type=\"application/json\" id=\"cz-post\">" + scriptJSON(v.Post) + "</script>")
		if len(v.Placed) > 0 {
			b.WriteString("\n<script type=\"application/json\" id=\"cz-placed\">" + scriptJSON(v.Placed) + "</script>")
		}
	}
	b.WriteString("\n<script src=\"/viewer/viewer-page.js\" defer></script>")
}

// writeMessage writes a page that is not a copy: a title, a sentence, and
// an optional link, one-button form and way to stop invites.
func writeMessage(b *strings.Builder, v view) {
	b.WriteString("\n<p class=\"mark\">Cadenza</p>\n<h1>" + escText(v.Title) + "</h1>")
	if v.Meta != "" {
		b.WriteString("\n<p class=\"meta\">" + escText(v.Meta) + "</p>")
	}
	b.WriteString("\n<p>" + escText(v.Message) + "</p>")
	if len(v.Quote) > 0 {
		b.WriteString("\n<blockquote class=\"callout\">")
		for _, line := range v.Quote {
			b.WriteString("\n<p>" + escText(line) + "</p>")
		}
		b.WriteString("\n</blockquote>")
	}
	if v.Link != nil {
		b.WriteString("\n<p><a")
		if v.Link.Button {
			b.WriteString(` class="go" rel="noreferrer"`)
		}
		b.WriteString(" href=\"" + escLink(v.Link.Href) + `">` + escText(v.Link.Text) + "</a></p>")
	}
	if v.Newcomer != "" {
		b.WriteString("\n<p class=\"meta\">" + escText(v.Newcomer) + "</p>")
	}
	if v.Or != nil {
		b.WriteString("\n<p><a class=\"go no\" rel=\"noreferrer\" href=\"" + escLink(v.Or.Href) + `">` + escText(v.Or.Text) + "</a></p>")
	}
	if f := v.Form; f != nil {
		b.WriteString("\n<form method=\"post\" action=\"" + escLink(f.Action) + "\">\n" +
			`<input type="hidden" name="token" value="` + escText(f.Token) + "\">\n" +
			`<input type="hidden" name="csrf" value="` + escText(f.CSRF) + `">`)
		if f.As != "" {
			b.WriteString("\n<input type=\"hidden\" name=\"as\" value=\"" + escText(f.As) + `">`)
		}
		if f.TurnstileKey != "" {
			// html/template reads data-action as an address, so it is escaped as one.
			b.WriteString("\n<div class=\"cf-turnstile\" data-sitekey=\"" + escText(f.TurnstileKey) + `" data-action="` + escLink(f.TurnstileAction) +
				`" data-appearance="interaction-only" data-size="flexible" data-theme="auto" data-refresh-expired="auto"></div>` +
				"\n<script src=\"https://challenges.cloudflare.com/turnstile/v0/api.js\" async defer></script>")
		}
		b.WriteString("\n<button type=\"submit\">" + escText(f.Button) + "</button>")
		if f.Decline != "" {
			b.WriteString("\n<a class=\"go no\" href=\"" + escLink(f.Decline) + `">Decline</a>`)
		}
		b.WriteString("\n</form>")
	}
	if v.Stop != "" {
		// The invite email names this choice (inviteMail in usecase/account).
		b.WriteString("\n<p class=\"stop\"><a href=\"" + escLink(v.Stop) + `">Stop all invites to this address</a></p>`)
	}
}
