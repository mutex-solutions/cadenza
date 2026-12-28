package template

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/media"
)

// What the parts of a page are called where a person reads them. The names
// here are the ones the apps use (client/packages/app-state, templates/words.ts).

// blockTitles are the built-in blocks whose name in code doesn't say what
// they are.
var blockTitles = map[string]string{
	"metrics": "Key numbers",
	"webpage": "Web page",
	"compare": "Before and after",
	"image":   "Picture",
	"gallery": "Pictures",
}

var (
	nameGap = regexp.MustCompile(`[-_]+`)
	uiWord  = regexp.MustCompile(`(?i)\bui\b`)
	// serverName is a slot this server named: one added to a page, and the
	// only one of a page made from a single block.
	serverName = regexp.MustCompile(`^(added_[0-9]+|block|value)$`)
)

// plainName is a name in code as words: "week_of" is "Week of".
func plainName(name string) string {
	words := uiWord.ReplaceAllString(strings.TrimSpace(nameGap.ReplaceAllString(name, " ")), "UI")
	first, size := utf8.DecodeRuneInString(words)
	if size == 0 {
		return ""
	}
	return string(unicode.ToUpper(first)) + words[size:]
}

// BlockTitle is a block as a person reads it.
func BlockTitle(name string) string {
	if t, ok := blockTitles[name]; ok {
		return t
	}
	return plainName(name)
}

// PartTitle is what a part of a page is called: its label, else the name its
// template gives it. One this server named is called as the block in it; own
// is what that block is called when it is one of somebody's own (OwnTitle). The key a part
// is stored under stays as it is.
func PartTitle(name, label string, block Block, own string) string {
	switch {
	case label != "":
		return label
	case !serverName.MatchString(name):
		return name
	case own != "":
		return own
	default:
		return BlockTitle(string(block))
	}
}

// OwnTitle is what a block of somebody's own is called: its title, else its
// name as words.
func OwnTitle(b media.BlockUse) string {
	if t := cleanTitle(b.Title); t != "" {
		return t
	}
	return plainName(b.Name)
}

// title is PartTitle of a slot in a view.
func (s ViewSlot) title() string {
	value, _ := s.Value.(map[string]any)
	file, _ := value["file"].(map[string]any)
	use, _ := file["block"].(map[string]any)
	own := ""
	if name, _ := use["name"].(string); name != "" {
		title, _ := use["title"].(string)
		own = OwnTitle(media.BlockUse{Name: name, Title: title})
	}
	return PartTitle(s.Name, s.Label, s.Block, own)
}

// nameParts gives a label to each slot that has only a name of this
// server's, for readers that would show that name.
func (v *View) nameParts() bool {
	changed := false
	for i := range v.Slots {
		s := &v.Slots[i]
		if s.Label == "" && serverName.MatchString(s.Name) {
			s.Label = s.title()
			changed = true
		}
	}
	return changed
}
