package kernel

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxCatalogTitle is the longest title of a template or block, in characters.
const MaxCatalogTitle = 80

// CatalogTitle is the title people read for a template or block, without the
// spaces around it. False means it is no title: too long, not one line, with
// a character that changes the direction of the text around it, with one that
// nobody sees and no language needs there (SeenSigns), or with nothing to
// see. An empty one is none, and allowed.
func CatalogTitle(s string) (string, bool) {
	t, ok := titleLine(s)
	if !ok || SeenSigns(t) != t {
		return "", false
	}
	return t, true
}

// StoredCatalogTitle is a saved title as people read it: one from before
// CatalogTitle refused signs nobody sees stays, without them. "" is none.
func StoredCatalogTitle(s string) string {
	t, ok := titleLine(s)
	if !ok {
		return ""
	}
	t, _ = CatalogTitle(SeenSigns(t))
	return t
}

func titleLine(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", true
	}
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > MaxCatalogTitle || !OneCleanLine(s) {
		return "", false
	}
	seen := false
	for _, r := range s {
		if unicode.Is(unicode.Bidi_Control, r) {
			return "", false
		}
		seen = seen || unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsPunct(r) || unicode.IsSymbol(r)
	}
	if !seen {
		return "", false
	}
	return s, true
}
