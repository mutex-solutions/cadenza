// Links between the pages of one post: [words](#page) and [words](#page/part).

package template

import (
	"fmt"
	htmlpkg "html"
	"strings"
)

// maxTargetsShown caps the targets a broken link's fix lists.
const maxTargetsShown = 40

// innerLinks are the targets of the links in rendered Markdown that start
// with "#", in order. It reads the renderer's own HTML, so text that only
// looks like a link (in code, or escaped) is never taken for one.
func innerLinks(rendered string) []string {
	var out []string
	const mark = `<a href="#`
	for {
		i := strings.Index(rendered, mark)
		if i < 0 {
			return out
		}
		rendered = rendered[i+len(mark)-1:]
		end := strings.IndexByte(rendered, '"')
		if end < 0 {
			return out
		}
		out = append(out, htmlpkg.UnescapeString(rendered[:end]))
		rendered = rendered[end:]
	}
}

// markdownIn calls fn with the HTML of every Markdown field in a rendered value.
func markdownIn(v any, fn func(rendered string)) {
	switch x := v.(type) {
	case Markdown:
		fn(x.HTML)
	case map[string]any:
		for _, k := range sortedKeys(x) {
			markdownIn(x[k], fn)
		}
	case []any:
		for _, e := range x {
			markdownIn(e, fn)
		}
	}
}

// checkInnerLinks refuses, in a view with pages, a link to a page or part the
// post does not have. where names each slot in messages.
func checkInnerLinks(c *checker, slots []ViewSlot, pages []Page, where map[string]string) {
	targets := map[string]bool{}
	var names []string
	for _, p := range pages {
		targets["#"+p.ID] = true
		names = append(names, "#"+p.ID)
		for _, s := range p.Slots {
			targets["#"+p.ID+"/"+s] = true
			names = append(names, "#"+p.ID+"/"+s)
		}
	}
	fix := "use one of: " + strings.Join(names[:min(len(names), maxTargetsShown)], ", ")
	if len(names) > maxTargetsShown {
		fix += fmt.Sprintf(", … (%d in all)", len(names))
	}
	for _, s := range slots {
		markdownIn(s.Value, func(rendered string) {
			for _, l := range innerLinks(rendered) {
				if !targets[l] {
					c.add(fmt.Sprintf("%s: link %q points to nothing in this post", where[s.Name], l), fix)
				}
			}
		})
	}
}
