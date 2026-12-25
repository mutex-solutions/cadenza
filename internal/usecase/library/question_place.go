package library

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
)

// Where a question shows: after a part of its version. An agent names a part
// ("rules"), a page of a post with pages ("plan") or a part of a page
// ("plan/rules"); with several attachments the number comes first
// ("2:rules"), and "file:2" is a whole attachment.

// maxPartsHint is how many parts a warning lists.
const maxPartsHint = 30

// layout is what a filled attachment's view says about its parts and pages.
type layout struct {
	Slots []struct {
		Name string `json:"name"`
	} `json:"slots"`
	Pages []struct {
		ID    string   `json:"id"`
		Slots []string `json:"slots"`
	} `json:"pages"`
}

func layoutOf(a Attachment) layout {
	var l layout
	if a.Template != "" {
		_ = json.Unmarshal(a.View, &l)
	}
	return l
}

// part finds a part by name, with the page it is on, if the view has pages.
func (l layout) part(name string) (page string, ok bool) {
	for _, s := range l.Slots {
		if s.Name != name {
			continue
		}
		for _, p := range l.Pages {
			if slices.Contains(p.Slots, name) {
				return p.ID, true
			}
		}
		return "", true
	}
	return "", false
}

func (l layout) hasPage(id string) bool {
	for _, p := range l.Pages {
		if p.ID == id {
			return true
		}
	}
	return false
}

// place finds at in one attachment's view.
func (l layout) place(at string) (Place, bool) {
	if page, part, ok := strings.Cut(at, "/"); ok {
		if on, found := l.part(part); found && on == page {
			return Place{Page: page, Block: part}, true
		}
		return Place{}, false
	}
	if page, ok := l.part(at); ok {
		return Place{Page: page, Block: at}, true
	}
	return Place{Page: at}, l.hasPage(at)
}

// findPlace is the part named at among a post's attachments; false when at
// is empty or names nothing there.
func findPlace(at string, atts []Attachment) (Place, bool) {
	at = strings.TrimPrefix(strings.TrimSpace(at), "#")
	if at == "" {
		return Place{}, false
	}
	if n, ok := strings.CutPrefix(at, "file:"); ok {
		i, err := strconv.Atoi(n)
		return Place{Attachment: i - 1}, err == nil && i >= 1 && i <= len(atts)
	}
	first, last := 0, len(atts)
	if n, rest, ok := strings.Cut(at, ":"); ok {
		i, err := strconv.Atoi(n)
		if err != nil || i < 1 || i > len(atts) {
			return Place{}, false
		}
		first, last, at = i-1, i, rest
	}
	for i := first; i < last; i++ {
		if p, ok := layoutOf(atts[i]).place(at); ok {
			p.Attachment = i
			return p, true
		}
	}
	return Place{}, false
}

// partsHint lists the places a question can come after, for a warning.
func partsHint(atts []Attachment) string {
	var parts []string
	for i, a := range atts {
		l := layoutOf(a)
		if len(l.Slots) == 0 {
			parts = append(parts, "file:"+strconv.Itoa(i+1))
		}
		prefix := ""
		if len(atts) > 1 {
			prefix = strconv.Itoa(i+1) + ":"
		}
		for _, s := range l.Slots {
			name := s.Name
			if page, _ := l.part(name); page != "" {
				name = page + "/" + name
			}
			parts = append(parts, prefix+name)
		}
	}
	more := ""
	if len(parts) > maxPartsHint {
		parts, more = parts[:maxPartsHint], ", …"
	}
	return "Parts: " + strings.Join(parts, ", ") + more
}
