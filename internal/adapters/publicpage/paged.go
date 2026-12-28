package publicpage

import (
	"fmt"
	"regexp"
	"strings"
)

// A link inside a paged post is href="#page" or href="#page/part". Without
// script the browser follows it by itself, because each page and part
// carries that id.

var (
	pageID   = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,39}$`)
	partName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)
)

// ownIDs are element ids the page itself uses; a page named like one gets
// no id, so the page script still finds its own elements.
var ownIDs = map[string]bool{
	"cz-view": true, "cz-post": true, "cz-fallback": true, "cz-placed": true,
	"cz-viewer-styles": true, "cz-pages-styles": true, "cz-media-styles": true,
}

// pagesHTML draws a view that has pages: every page under its title, a
// folded part closed until opened. It reports false, and draws nothing,
// for a view without pages or with a page map that doesn't fit its slots;
// the caller then draws the flat list, which loses no content.
func pagesHTML(b *strings.Builder, v viewData, base string) bool {
	if len(v.Pages) == 0 {
		return false
	}
	slots := make(map[string]viewSlot, len(v.Slots))
	for _, s := range v.Slots {
		slots[s.Name] = s
	}
	placed := 0
	seen := map[string]bool{}
	for _, p := range v.Pages {
		if !pageID.MatchString(p.ID) || seen[p.ID] {
			return false
		}
		seen[p.ID] = true
		for _, name := range p.Slots {
			if _, ok := slots[name]; !ok || seen["/"+name] {
				return false
			}
			seen["/"+name] = true
			placed++
		}
	}
	if placed != len(v.Slots) {
		return false
	}
	for _, p := range v.Pages {
		id := ""
		if !ownIDs[p.ID] {
			id = fmt.Sprintf(` id="%s"`, esc(p.ID))
		}
		fmt.Fprintf(b, `<section class="page"%s><h2>%s</h2>`, id, esc(p.Title))
		for _, name := range p.Slots {
			partHTML(b, p.ID, slots[name], base)
		}
		b.WriteString("</section>")
	}
	return true
}

// partHTML draws one part of a page with the id its links name.
func partHTML(b *strings.Builder, page string, s viewSlot, base string) {
	id := ""
	if partName.MatchString(s.Name) {
		id = fmt.Sprintf(` id="%s/%s"`, esc(page), esc(s.Name))
	}
	folded := s.Folded && s.Heading != ""
	outer := id
	if folded {
		outer = ""
	}
	fmt.Fprintf(b, `<div class="slot" data-block="%s"%s>`, esc(s.Block), outer)
	switch {
	case folded:
		// A browser opens a closed part for a link to something inside it, not to what is around it.
		fmt.Fprintf(b, `<details><summary>%s</summary><div%s>`, esc(s.Heading), id)
		blockHTML(b, s.Block, s.Value, base)
		b.WriteString("</div></details>")
	case s.Heading != "":
		fmt.Fprintf(b, `<h3>%s</h3>`, esc(s.Heading))
		if s.Block == "choices" {
			choicesHTML(b, s.Value, "h4")
		} else {
			blockHTML(b, s.Block, s.Value, base)
		}
	default:
		blockHTML(b, s.Block, s.Value, base)
	}
	b.WriteString("</div>")
}
