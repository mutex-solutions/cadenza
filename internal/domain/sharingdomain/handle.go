package sharingdomain

import (
	"strings"
	"unicode"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

const (
	handleMin = 2
	handleMax = 32
)

// CheckHandle enforces the handle rules: lowercase letters, digits, dot,
// dash and underscore, starting with a letter or digit.
func CheckHandle(h string) error {
	if len(h) < handleMin || len(h) > handleMax {
		return kernel.Invalid("a handle has %d to %d characters", handleMin, handleMax).WithFix("pick a handle like mai.tran")
	}
	for i, r := range h {
		ok := r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || i > 0 && (r == '.' || r == '-' || r == '_')
		if !ok {
			return kernel.Invalid("handle %q has a character it can't use", h).
				WithFix("use lowercase letters, digits, dot, dash and underscore, starting with a letter or digit")
		}
	}
	return nil
}

// confusables folds characters people mistake for each other to one form.
var confusables = strings.NewReplacer(
	"0", "o", "1", "l", "i", "l", "|", "l", "5", "s", "3", "e", "rn", "m", "vv", "w",
	".", "", "-", "", "_", "", " ", "",
)

// twins are Cyrillic and Greek letters drawn as Latin ones, each beside the one
// it looks like. The apps have the same list (tellApart.ts).
var twins = func() map[rune]rune {
	out := map[rune]rune{}
	for pair := range strings.FieldsSeq("аa еe оo рp сc уy хx іi јj ѕs һh ԁd ԛq ԝw кk мm тt нh вb αa βb εe ηh ιi κk μm νv οo ρp τt υu χx ζz Υy Νn Ηh ıi ɑa ɡg") {
		r := []rune(pair)
		out[r[0]] = r[1]
	}
	return out
}()

// latin is r, or the Latin letter it is drawn as.
func latin(r rune) rune {
	if t, ok := twins[r]; ok {
		return t
	}
	if t, ok := twins[unicode.ToLower(r)]; ok {
		return t
	}
	return r
}

// Skeleton is the form two names share when they look alike. The database
// keeps it for each handle, so a change here needs a migration.
func Skeleton(s string) string {
	return confusables.Replace(strings.ToLower(strings.TrimSpace(s)))
}

// LooksLike returns the contact whose handle or name looks confusingly like
// p's without being p, or "" when none does. Requests show it so a
// stranger can't pass as someone you know. Signs nobody sees make no
// difference here; the stored skeletons keep them.
func LooksLike(p Profile, contacts []Profile) string {
	for _, c := range contacts {
		if c.Owner == p.Owner {
			continue
		}
		for _, mine := range []string{p.Handle, p.Name} {
			if mine = seenAlike(mine); mine == "" {
				continue
			}
			for _, theirs := range []string{c.Handle, c.Name} {
				if theirs = seenAlike(theirs); theirs != "" && Skeleton(mine) == Skeleton(theirs) {
					return c.Handle
				}
			}
		}
	}
	return ""
}

// seenAlike is a name as it is compared with another: also without the signs
// a language may need between its letters, which nobody sees either, with
// every blank as one space, and in Latin letters where it looks so.
func seenAlike(name string) string {
	return kernel.CleanName(strings.Map(func(r rune) rune {
		if unicode.In(r, unicode.Cf, unicode.Variation_Selector) && !unicode.Is(unicode.Prepended_Concatenation_Mark, r) {
			return -1
		}
		return latin(r)
	}, kernel.SeenSigns(name)))
}
