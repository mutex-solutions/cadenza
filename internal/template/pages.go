// Pages: the map that groups a view's flat slots into titled pages, shared by
// templates that declare pages and by posts laid out directly.

package template

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Limits on pages.
const (
	MaxPages          = 64
	MaxPageTitleChars = 120
	MaxPagedFiles     = 20 // in all pages together; one shown twice counts twice
)

// Page is one page of a template or a view: its slots, in order.
type Page struct {
	ID    string   `json:"id"` // lowercase letters, digits, dashes and underscores; a link names it as #id
	Title string   `json:"title"`
	Group string   `json:"group,omitempty"` // a heading the list of pages shows over this page and those after it
	Slots []string `json:"slots"`
}

var pageIDRE = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,39}$`)

const pageIDFix = `use up to 40 lowercase letters, digits, dashes and underscores, starting with a letter, e.g. "plan"`

// plainLine reports whether s is one clean line of at most limit characters.
func plainLine(s string, limit int) bool {
	return utf8.RuneCountInString(s) <= limit && kernel.OneCleanLine(s)
}

// checkPage checks a page's id, title and group; where names the page.
func checkPage(c *checker, where string, p Page, seen map[string]bool) {
	switch {
	case !pageIDRE.MatchString(p.ID):
		c.add(fmt.Sprintf("%s has id %q, which is not allowed", where, p.ID), pageIDFix)
	case seen[p.ID]:
		c.add(fmt.Sprintf("page id %q is used twice", p.ID), "give each page its own id")
	}
	seen[p.ID] = true
	if strings.TrimSpace(p.Title) == "" || !plainLine(p.Title, MaxPageTitleChars) {
		c.add(fmt.Sprintf("%s needs a title of 1 to %d characters on one line", where, MaxPageTitleChars),
			`add "title": what the page is called, e.g. "Plan"`)
	}
	if !plainLine(p.Group, MaxPageTitleChars) {
		c.add(fmt.Sprintf("%s has a group that is not one line of up to %d characters", where, MaxPageTitleChars),
			"shorten the group or remove it")
	}
}

// checkPages checks a template's pages: together they name every slot once,
// in the slots' order.
func (d Definition) checkPages(c *checker) {
	if len(d.Pages) == 0 {
		for _, s := range d.Slots {
			if s.Folded {
				c.add(fmt.Sprintf("slot %q is folded, but the template has no pages", s.Name),
					`remove "folded", or add "pages" that list every slot`)
			}
		}
		return
	}
	if len(d.Pages) > MaxPages {
		c.add(fmt.Sprintf("%d pages; the limit is %d", len(d.Pages), MaxPages), "join pages")
		return
	}
	if d.Ask != nil {
		// A question and its answer stay private; pages are shared whole.
		c.add("a template with pages can't ask a question", "remove \"question\" and ask with `cadenza ask`, or remove \"pages\"")
	}
	seen := map[string]bool{}
	var listed []string
	for i, p := range d.Pages {
		where := fmt.Sprintf("page %d", i+1)
		checkPage(c, where, p, seen)
		if kernel.SeenSigns(p.Title) != p.Title || kernel.SeenSigns(p.Group) != p.Group {
			c.add(where+" has a title or group with invisible characters", oneLineFix)
		}
		if len(p.Slots) == 0 {
			c.add(where+" lists no slots", `add "slots": the names of the slots on this page`)
		}
		listed = append(listed, p.Slots...)
	}
	fix := "list each slot on one page, pages and slots in the template's order"
	for i, s := range d.Slots {
		if i >= len(listed) || listed[i] != s.Name {
			c.add(fmt.Sprintf("pages must list every slot once, in the slots' order; slot %q is missing or out of place", s.Name), fix)
			return
		}
	}
	if len(listed) > len(d.Slots) {
		c.add(fmt.Sprintf("pages must list every slot once, in the slots' order; %q is not a slot or is listed twice", listed[len(d.Slots)]), fix)
	}
}

// pagedLabel is the heading an older viewer, which shows every slot on one
// page, gives a part: its page's title, then its own heading.
func pagedLabel(title, heading string) string {
	label := title
	if heading != "" {
		label += " / " + heading
	}
	if utf8.RuneCountInString(label) > MaxShortChars {
		label = string([]rune(label)[:MaxShortChars])
	}
	return label
}

// paginate turns the filled slots of a template with pages into the slots
// and page map of a view. Pages left empty are dropped.
func (d Definition) paginate(slots []ViewSlot) ([]ViewSlot, []Page) {
	if len(d.Pages) == 0 {
		return slots, nil
	}
	at := map[string]int{}
	for i, s := range slots {
		at[s.Name] = i
	}
	var pages []Page
	for _, p := range d.Pages {
		vp := Page{ID: p.ID, Title: p.Title, Group: p.Group}
		for _, name := range p.Slots {
			i, ok := at[name]
			if !ok {
				continue
			}
			s := &slots[i]
			s.Heading = s.Label
			s.Label = pagedLabel(p.Title, s.Heading)
			s.Folded = s.Folded && s.Heading != ""
			vp.Slots = append(vp.Slots, name)
		}
		if len(vp.Slots) > 0 {
			pages = append(pages, vp)
		}
	}
	return slots, pages
}

// keptPages is a stored view's page map if it still fits slots, else nil: a
// map from another server is checked like any other input. Slots that are
// gone are taken out of their pages first.
func keptPages(pages []Page, slots []ViewSlot) []Page {
	if len(pages) == 0 || len(pages) > MaxPages {
		return nil
	}
	have := map[string]bool{}
	for _, s := range slots {
		have[s.Name] = true
	}
	var out []Page
	var listed []string
	seen := map[string]bool{}
	for _, p := range pages {
		if seen[p.ID] || !p.wellFormed() {
			return nil
		}
		seen[p.ID] = true
		kept := Page{ID: p.ID, Title: p.Title, Group: p.Group}
		for _, name := range p.Slots {
			if have[name] {
				kept.Slots = append(kept.Slots, name)
			}
		}
		if len(kept.Slots) == 0 {
			continue
		}
		listed = append(listed, kept.Slots...)
		out = append(out, kept)
	}
	if !slices.EqualFunc(listed, slots, func(name string, s ViewSlot) bool { return name == s.Name }) {
		return nil
	}
	return out
}

// wellFormed reports whether a stored page's id, title and group are ones
// this server would have written.
func (p Page) wellFormed() bool {
	return pageIDRE.MatchString(p.ID) && strings.TrimSpace(p.Title) != "" &&
		plainLine(p.Title, MaxPageTitleChars) && plainLine(p.Group, MaxPageTitleChars)
}
