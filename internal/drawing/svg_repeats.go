package drawing

import (
	"encoding/xml"
	"net/url"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// maxRepeats is how many shapes a picture may draw beyond the ones written in
// it, by using a part again. The largest drawing the editor makes, 5,000
// shapes each in a frame and with a mask or the same photo, takes half.
const maxRepeats = 50_000

// svgParts counts what a viewer draws for a picture. A small file can name a
// part many times, and that part others, so the file's size doesn't say it.
type svgParts struct {
	parts    []svgPart
	open     []int          // for each open element, the part it counts in
	ids      map[string]int // the first element with an id, as viewers take it
	styled   []string       // the ids that style elements name
	elements int
	longest  int // the most points one line may have
}

// svgPart is an element with an id or a reference, and the plain ones in it.
type svgPart struct {
	elements int
	in       int // the part around it
	inside   []int
	uses     []string // drawn once more here: use, and a mask or clip of the whole
	paints   []string // drawn for each shape inside, which inherits it
	marks    []string // may be drawn at each point of each line inside
	drawn    int      // 0 is not counted yet, counting is under way
	handed   int      // the same for what it is handed, and 1 more once counted
}

const counting = -1

func newSVGParts() *svgParts {
	return &svgParts{parts: make([]svgPart, 1), ids: map[string]int{}, longest: 1}
}

func (p *svgParts) start(e xml.StartElement) {
	in := 0
	if len(p.open) > 0 {
		in = p.open[len(p.open)-1]
	}
	part, id := svgPart{}, ""
	for _, a := range e.Attr {
		switch name := strings.ToLower(a.Name.Local); name {
		case "id":
			id = a.Value
		case "d", "points":
			p.longest = max(p.longest, len(a.Value)/2)
		case "href":
			if ref, ok := strings.CutPrefix(strings.TrimSpace(a.Value), "#"); ok {
				part.uses = append(part.uses, fragment(ref))
			}
		case "clip-path", "mask", "filter":
			part.uses = append(part.uses, named(a.Value)...)
		case "fill", "stroke":
			part.paints = append(part.paints, named(a.Value)...)
		default:
			part.marks = append(part.marks, named(a.Value)...)
		}
	}
	p.elements++
	if id != "" || len(part.uses)+len(part.paints)+len(part.marks) > 0 {
		p.parts[in].inside = append(p.parts[in].inside, len(p.parts))
		part.in, in = in, len(p.parts)
		p.parts = append(p.parts, part)
		if _, taken := p.ids[id]; !taken && id != "" {
			p.ids[id] = in
		}
	}
	p.parts[in].elements++
	p.open = append(p.open, in)
}

func (p *svgParts) end() { p.open = p.open[:len(p.open)-1] }

// check refuses a picture that draws its parts too often, or without end. A
// style names no part: which shapes it is for can't be counted.
func (p *svgParts) check() error {
	most := p.elements + maxRepeats
	bad := kernel.Invalid("the picture of this drawing repeats its parts too often")
	for _, id := range p.styled {
		if _, ok := p.ids[id]; ok {
			return bad
		}
	}
	if p.count(0, most) > most {
		return bad
	}
	return nil
}

// count is how many shapes part i draws, or more than most when it is over.
func (p *svgParts) count(i, most int) int {
	part := &p.parts[i]
	if part.drawn == counting {
		return most + 1 // it is inside itself
	}
	if part.drawn != 0 {
		return part.drawn
	}
	part.drawn = counting
	n := part.elements
	for _, in := range part.inside {
		n = min(n+p.count(in, most), most+1)
	}
	// What a use draws inherits from the use, like the shapes inside it.
	n = min(n+p.sum(part.uses, most), most+1)
	n = min(n+n*p.handsDown(part, most), most+1)
	part.drawn = n
	return n
}

// handsDown is how many more shapes each shape in a part draws for what the
// part paints and marks it with. A marker may take the paint of its line, so
// the two multiply.
func (p *svgParts) handsDown(part *svgPart, most int) int {
	paints := p.sum(part.paints, most)
	marks := min(p.sum(part.marks, most)*p.longest, most+1)
	return min(paints+marks+paints*marks, most+1)
}

// handedTo is handsDown of part i and of every part around it. A pattern,
// mask or marker inherits where it is written, not where it is used.
func (p *svgParts) handedTo(i, most int) int {
	part := &p.parts[i]
	if part.handed == counting {
		return most + 1 // it is painted with itself
	}
	if part.handed != 0 {
		return part.handed - 1
	}
	part.handed = counting
	n := p.handsDown(part, most)
	if i != 0 {
		n = min(n+p.handedTo(part.in, most), most+1)
	}
	part.handed = n + 1
	return n
}

// sum is how many shapes the parts with these ids draw, where they are written.
func (p *svgParts) sum(ids []string, most int) int {
	n := 0
	for _, id := range ids {
		if i, ok := p.ids[id]; ok && n <= most {
			one := p.count(i, most)
			n = min(n+one+one*p.handedTo(p.parts[i].in, most), most+1)
		}
	}
	return n
}

// named are the ids that the url(#…) in an attribute or style name.
func named(s string) []string {
	var ids []string
	for {
		_, rest, found := cutURL(s)
		if !found {
			return ids
		}
		inner, after, _ := strings.Cut(rest, ")")
		if id, ok := strings.CutPrefix(strings.TrimSpace(strings.Trim(strings.TrimSpace(inner), `'"`)), "#"); ok {
			ids = append(ids, fragment(id))
		}
		s = after
	}
}

// cutURL cuts s at its first url and bracket, in any case and with any space
// between them, as safeCSS reads it.
func cutURL(s string) (before, after string, found bool) {
	for from := 0; ; {
		i := strings.IndexByte(s[from:], '(')
		if i < 0 {
			return s, "", false
		}
		i += from
		if name := strings.TrimRight(s[:i], " \t\r\n\f"); len(name) >= 3 && strings.EqualFold(name[len(name)-3:], "url") {
			return s[:i], s[i+1:], true
		}
		from = i + 1
	}
}

func fragment(id string) string {
	if plain, err := url.PathUnescape(id); err == nil {
		return plain
	}
	return id
}

// drawingInside says whether a data: address holds another SVG, whose parts
// nothing here counts. The editor only takes PNG, JPEG, WebP and GIF.
func drawingInside(address string) bool {
	kind, _, _ := strings.Cut(address, ",")
	kind = strings.ToLower(strings.Join(strings.Fields(kind), ""))
	return strings.HasPrefix(kind, "data:") && strings.Contains(kind, "svg")
}
