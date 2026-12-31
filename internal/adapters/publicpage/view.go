package publicpage

import (
	"fmt"
	"html"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel/mention"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// view is what the page shows: a copy, or a message with an optional form.
type view struct {
	Title string
	Copy  *sharing.Copy
	// By is who sent a copy to a person; a public page names nobody.
	By      string
	Note    string
	Summary markup
	Parts   []part
	// Post is the attachments for the viewer script; Base is the page's
	// path, under which it finds the copy's files.
	Post []library.AttachmentView
	// Placed is the pictures and videos the summary shows, which the viewer
	// opens over the page.
	Placed []library.AttachmentView
	Base   string
	// Drawn is a drawing whose picture turns dark with the page.
	Drawn bool
	// Live is the copy's id on a page sent to a person (/s/): the page
	// script follows the reader's changes and drops the copy when it is
	// taken back. Empty on public pages, which have no reader to follow.
	Live string
	// After is the last change from before the server read that copy: the
	// script listens from there, so it hears what changes while the page loads.
	After int64
	// Meta is a smaller line under the title of a message: whose name it is.
	Meta    string
	Message string
	// Quote is somebody else's words under Message, a paragraph each.
	Quote []string
	// NoReferrer is a page without a form whose address is a secret: not even
	// this server hears it as where a request comes from.
	NoReferrer bool
	Form       *form
	Link       *link
	// Newcomer is a quieter line under Link, for somebody without an account.
	Newcomer string
	// Or is another way on, drawn as the lesser button under Link.
	Or *link
	// Stop is the address of the question before all invites to the reader's
	// address stop; empty hides the choice.
	Stop string
	// Library is the address of the reader's library, on a copy that is in it;
	// empty says nothing about it.
	Library string
	// Report links to the report form about this page; empty hides it.
	Report string
	// Leave asks in the web app whether the reader takes this copy, sent to
	// them, out of their library; empty hides it.
	Leave string
	// Remove links to the page that takes this public page down, for the
	// account it was published to and admins; empty hides it.
	Remove string
	// RemoveAs is what that link says.
	RemoveAs string
	// App is Open in Cadenza and Get the app, on a phone's browser only.
	App *appBar
}

type link struct {
	Href, Text string
	// Button draws it as the one thing to do on the page.
	Button bool
}

// reportLink is the report form (in the web app, at /report on this server
// or redirected to it) with the page's full address filled in, and the
// version shown, since the page can change before the form is sent. Without a
// public URL the form opens empty, since it needs the whole address.
func reportLink(publicURL, path string, version int) string {
	if publicURL == "" {
		return "/report"
	}
	return "/report?url=" + url.QueryEscape(strings.TrimRight(publicURL, "/")+path) + "&version=" + strconv.Itoa(version)
}

// personReportLink asks in the web app's Shared with you before a copy sent to
// the reader is reported: the admins get its text, so it needs their sign-in.
func personReportLink(appURL string, c *sharing.Copy) string {
	return strings.TrimRight(appURL, "/") + "/shared?report=" + url.QueryEscape(c.ID) + "&version=" + strconv.Itoa(c.Content.Version)
}

// personRemoveLink asks in the web app's Shared with you before the copy leaves
// the reader's library: opening an address must change nothing by itself.
func personRemoveLink(appURL string, c *sharing.Copy) string {
	return strings.TrimRight(appURL, "/") + "/shared?remove=" + url.QueryEscape(c.ID)
}

// form is a one-button form posting an invite's secret and its CSRF token.
// TurnstileKey, when set, adds Cloudflare Turnstile's check to it.
type form struct {
	Action, Token, CSRF, Button   string
	TurnstileKey, TurnstileAction string
	// As is the handle the page showed the viewer: accepting goes out under it.
	As string
	// Decline leads away without changing anything; empty hides it.
	Decline string
}

// part is one attachment: an image, a file link, or a template's slots
// drawn without script.
type part struct {
	Name  string
	Href  string
	Image bool
	// Width and Height are the image's size in pixels, 0 when not known.
	Width, Height int
	Slots         markup
}

// copyView lays out a copy from its readable content (sharing.Readable).
// The summary and every markdown field were rendered on this server. The
// parts are drawn here without script; Post is the same attachments as
// JSON for the app's viewer, which draws them as the app does. A file the
// summary already shows is in neither; Placed names it for the viewer.
func copyView(c *sharing.Copy, content sharing.CopyContent, base, note string) view {
	attachments := content.Post.Attachments
	drawn := content.Kind == "drawing" && !holdsPhotos(attachments)
	if content.Kind == "drawing" {
		// A copy names no maker and needs no editor or drawing source to show the picture.
		if len(attachments) > 0 && attachments[0].File != nil && isImage(*attachments[0].File) {
			first := attachments[0]
			file := *first.File
			// Use only the text rendered here, not the original Markdown from the sender.
			if words := strings.Join(strings.Fields(html.UnescapeString(summaryTag.ReplaceAllString(mention.Together(content.Post.SummaryHTML), " "))), " "); words != "" {
				file.Name = words
			}
			first.File = &file
			attachments = []library.AttachmentView{first}
			content.Post.SummaryHTML = ""
		} else {
			attachments = nil
			content.Post.SummaryHTML = `<p lang="en">The picture of this drawing isn't here yet. Try again later.</p>` + content.Post.SummaryHTML
		}
	}
	summary, placed := placeFiles(content.Post.SummaryHTML, attachments, base)
	v := view{Copy: c, Note: note, Summary: markup(nameChecks(scrollTables(summary))), Base: base, Drawn: drawn}
	v.addAttachments(attachments, placed, base)
	return v
}

func (v *view) addAttachments(attachments []library.AttachmentView, placed map[string]bool, base string) {
	on := &drawnPage{base: base} // one for all, so their charts share its cells
	for _, a := range attachments {
		if a.File != nil && placed[a.File.SHA256] {
			if a.File.Block != nil {
				v.Post = append(v.Post, a)
			} else if isImage(*a.File) || media.KindOf(a.File.Type) == media.KindVideo {
				v.Placed = append(v.Placed, a)
			}
			continue
		}
		v.Post = append(v.Post, a)
		switch {
		case a.File != nil && a.File.Block != nil:
			v.Parts = append(v.Parts, part{Name: a.File.Block.Name, Slots: markup("<pre>" + esc(template.CustomBlockText(a.File.Block.Data)) + "</pre>")})
		case a.File != nil:
			v.Parts = append(v.Parts, part{Name: a.File.Name, Href: base + "/files/" + a.File.SHA256,
				Image: isImage(*a.File), Width: a.File.Width, Height: a.File.Height})
		case len(a.Data) > 0:
			v.Parts = append(v.Parts, part{Name: a.Template, Slots: slotsHTML(a.Data, on)})
		}
	}
}

// holdsPhotos reports whether a drawing has photos inside, which turned dark
// with the rest of its picture would be negatives.
func holdsPhotos(attachments []library.AttachmentView) bool {
	return slices.ContainsFunc(attachments, func(a library.AttachmentView) bool {
		return a.File != nil && a.File.Drawing != nil && len(a.File.Drawing.Inside) > 0
	})
}

// nameChecks gives a task list's boxes a name for screen readers. The renderer
// writes them only this way, and escapes HTML that people type.
var nameChecks = strings.NewReplacer(
	`<input checked="" disabled="" type="checkbox">`, `<input checked="" disabled="" type="checkbox" lang="en" aria-label="Done">`,
	`<input disabled="" type="checkbox">`, `<input disabled="" type="checkbox" lang="en" aria-label="To do">`,
).Replace

var summaryTag = regexp.MustCompile(`<[^>]+>`)

// inlineFile is one of the copy's files as this server's renderer writes it.
var inlineFile = regexp.MustCompile(`<img src="` + library.FileScheme + `([^"]*)" alt="([^"]*)"[^>]*>`)

// placeFiles shows the summary's files from base/files/ and returns the hashes
// it placed. A file that is not attached to the copy is never linked.
func placeFiles(summary string, attachments []library.AttachmentView, base string) (string, map[string]bool) {
	attached := map[string]media.FileRef{}
	pictures := map[string]media.FileRef{}
	for _, a := range attachments {
		if a.File != nil {
			attached[a.File.SHA256] = *a.File
			if isImage(*a.File) {
				pictures[a.File.Name] = *a.File
			}
		}
	}
	placed := map[string]bool{}
	out := inlineFile.ReplaceAllStringFunc(summary, func(img string) string {
		m := inlineFile.FindStringSubmatch(img)
		sha, alt := m[1], m[2]
		f, ok := attached[sha]
		if !ok {
			return alt
		}
		placed[sha] = true
		if f.Block != nil {
			return fmt.Sprintf(`<span data-cz-block="%s">%s</span>`, esc(sha), esc(template.CustomBlockText(f.Block.Data)))
		}
		drawn := false
		if strings.HasSuffix(strings.ToLower(f.Name), ".excalidraw") {
			image, found := pictures["drawing-"+sha+".png"]
			if !found {
				image, found = pictures["drawing-"+sha+".webp"]
			}
			if found {
				f, sha = image, image.SHA256
				placed[sha] = true
				drawn = true // a drawing in a note never holds photos
			}
		}
		href := base + "/files/" + url.PathEscape(sha)
		if isImage(f) {
			img := picture(esc(href), alt, f.Width, f.Height)
			if drawn {
				img = strings.Replace(img, "<img ", `<img class="drawn" `, 1)
			}
			return img
		}
		link := fmt.Sprintf(`<a href="%s" rel="noopener">%s</a>`, esc(href), esc(f.Name))
		if media.KindOf(f.Type) == media.KindVideo { // the link saves it
			return fmt.Sprintf(`<video src="%s" controls playsinline preload="metadata" aria-label="%s"></video> `, esc(href), esc(f.Name)) + link
		}
		return link
	})
	return out, placed
}

func isImage(f media.FileRef) bool { return strings.HasPrefix(f.Type, "image/") }

// requestView is a share request's page: who sent it and what kind of
// thing, never the title, and a link to answer it in the app.
func requestView(it sharing.SharedItem, appURL string) view {
	v := view{Title: "Share request", Message: fmt.Sprintf("%s wants to share %s with you. "+
		"Accept it in Shared with you.", sender(it.From), article(it.Kind))}
	if appURL != "" {
		v.Link = &link{Href: strings.TrimRight(appURL, "/") + "/shared", Text: "Open Shared with you"}
	}
	return v
}

// sender names a person with their handle and server, as requests always do.
// The name of somebody without either already ends with their server.
func sender(p sharing.Person) string {
	who := p.Name
	switch {
	case p.Handle == "" && (who == "" || who == "Someone on "+p.Server):
		return "Someone on " + p.Server
	case p.Handle == "":
		return who + " on " + p.Server
	case who == "":
		return "@" + p.Handle + " on " + p.Server
	}
	return who + " (@" + p.Handle + " on " + p.Server + ")"
}

// article names the kind, never the title.
func article(kind string) string {
	switch kind {
	case "canvas", "note":
		return "a note"
	case "upload":
		return "an upload"
	default:
		return "an artifact"
	}
}
