// How the texts of a saved definition read: one from before they were checked
// stays usable, without the characters a new one may not have.

package template

import (
	"encoding/json"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// seenLine reports whether a short text of a template or block is one clean
// line that hides nothing, as its title must be.
func seenLine(s string) bool { return kernel.OneCleanLine(s) && kernel.SeenSigns(s) == s }

// CleanLine is a stored text as seenLine accepts it: on one line, without
// control characters, marks that change the direction of the text around it
// and characters nobody sees.
func CleanLine(s string) string {
	if seenLine(s) {
		return s
	}
	s = kernel.SeenSigns(s)
	if !kernel.OneCleanLine(s) {
		s = kernel.CleanName(s)
	}
	// One that stayed for the character after it goes when that one went.
	for t := kernel.SeenSigns(s); t != s; t = kernel.SeenSigns(s) {
		s = t
	}
	return strings.TrimSpace(s)
}

// cleanGuide is CleanLine for a text that may have several lines.
func cleanGuide(s string) string {
	if cleanLines(s) {
		return s
	}
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if breaksGuide(r) {
			return -1
		}
		return r
	}, s))
}

// cleaner changes texts and remembers whether any was not clean.
type cleaner struct{ changed bool }

func (c *cleaner) set(s *string, clean func(string) string) {
	if v := clean(*s); v != *s {
		*s, c.changed = v, true
	}
}

// clean makes the texts of a saved template readable. One it can't do without
// becomes the template's name when nothing is left of it.
func (d *Definition) clean(c *cleaner) {
	needed := func(clean func(string) string) func(string) string {
		return func(s string) string {
			if v := clean(s); v != "" || s == "" {
				return v
			}
			return d.Name
		}
	}
	c.set(&d.Title, cleanTitle)
	c.set(&d.UseFor, needed(CleanLine))
	c.set(&d.Guide, needed(cleanGuide))
	for i := range d.Slots {
		c.set(&d.Slots[i].Label, CleanLine)
		c.set(&d.Slots[i].Hint, CleanLine)
	}
	for i := range d.Pages {
		p := &d.Pages[i]
		c.set(&p.Title, func(s string) string {
			if v := CleanLine(s); v != "" || s == "" {
				return v
			}
			return p.ID
		})
		c.set(&p.Group, CleanLine)
	}
	if d.Ask != nil {
		c.set(&d.Ask.Text, cleanGuide)
	}
}

// clean makes the texts of a saved block readable. Its choices are values
// that filled pages hold, so they stay.
func (b *CustomBlock) clean(c *cleaner) {
	c.set(&b.Title, cleanTitle)
	c.set(&b.UseFor, CleanLine)
	c.set(&b.Guide, cleanGuide)
	cleanFields(c, b.Fields)
}

func cleanFields(c *cleaner, fields []Field) {
	for i := range fields {
		c.set(&fields[i].Label, CleanLine)
		c.set(&fields[i].Hint, CleanLine)
		cleanFields(c, fields[i].Fields)
	}
}

// ShownDefinition is a saved definition of a template or block as the apps
// show it and save it again: as it is when its texts are clean.
func ShownDefinition(raw json.RawMessage) json.RawMessage {
	var kind struct {
		HTML json.RawMessage `json:"html"`
	}
	if json.Unmarshal(raw, &kind) != nil {
		return raw
	}
	var c cleaner
	var shown any
	if kind.HTML != nil {
		var b CustomBlock
		if json.Unmarshal(raw, &b) != nil {
			return raw
		}
		b.clean(&c)
		shown = b
	} else {
		var d Definition
		if json.Unmarshal(raw, &d) != nil {
			return raw
		}
		d.clean(&c)
		shown = d
	}
	if !c.changed {
		return raw
	}
	out, err := MarshalStored(shown)
	if err != nil {
		return raw
	}
	return out
}
