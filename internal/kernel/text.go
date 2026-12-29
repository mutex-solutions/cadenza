package kernel

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Limits on text that names something in a request.
const (
	// MaxIDBytes is the longest id, name or hash a path or query may carry.
	MaxIDBytes = 128
	// MaxParamBytes is the longest query string value (a search, a list).
	MaxParamBytes = 1024
)

// CheckText refuses text no store can hold or compare: invalid UTF-8 (which
// Postgres rejects with an error of its own), NUL bytes, or more than limit
// bytes. field names it in the error. What a person writes is limited by
// CheckChars.
func CheckText(field, v string, limit int) error {
	if err := checkStorable(field, v); err != nil {
		return err
	}
	if len(v) > limit {
		return Invalid("%s is %d bytes; the limit is %d", field, len(v), limit)
	}
	return nil
}

// CheckChars is CheckText for titles, names and other words people write: it
// counts characters, so every language gets the same length.
func CheckChars(field, v string, limit int) error {
	if err := checkStorable(field, v); err != nil {
		return err
	}
	if n := utf8.RuneCountInString(v); n > limit {
		return Invalid("%s is too long (%d characters; the limit is %d)", field, n, limit)
	}
	return nil
}

func checkStorable(field, v string) error {
	switch {
	case !utf8.ValidString(v):
		return Invalid("%s is not valid UTF-8", field).WithFix("send %s as UTF-8 text", field)
	case strings.IndexByte(v, 0) >= 0:
		return Invalid("%s contains a NUL byte", field).WithFix("remove the NUL byte from %s", field)
	}
	return nil
}

// ClipChars is the first limit characters of v.
func ClipChars(v string, limit int) string {
	n := 0
	for i := range v {
		if n == limit {
			return v[:i]
		}
		n++
	}
	return v
}

// maxNameBytes is more than any name keeps: with every accent as a character
// of its own, a letter still takes well under 16 bytes.
const maxNameBytes = 4 << 10

// ShortName is the part of a name worth looking at, before it is composed,
// cleaned and cut to its own limit: whoever sent it may have sent a megabyte.
// A name that is refused when it is too long still is.
func ShortName(v string) string {
	if len(v) <= maxNameBytes {
		return v
	}
	n := maxNameBytes
	for n > 0 && !utf8.RuneStart(v[n]) {
		n--
	}
	return v[:n]
}

// MaxRequestReason is the character limit for an agent's reason to open or share an artifact.
const MaxRequestReason = 500

// OneParagraph folds runs of whitespace in an agent's reason into a space.
func OneParagraph(s string) string { return strings.Join(strings.Fields(s), " ") }

// CheckName refuses a name that others read next to other text when it holds
// what is not seen as a character: line breaks and other control characters,
// or marks that change the reading direction. field names it in the error.
func CheckName(field, v string) error {
	if strings.IndexFunc(v, unseen) >= 0 {
		return Invalid("%s holds control or text direction characters", field).
			WithFix("use plain text on one line for %s", field)
	}
	return nil
}

// CleanTitle keeps ordinary spacing in titles, including a draft being typed.
// Only a title with controls or direction marks needs folding.
func CleanTitle(title string) string {
	if strings.IndexFunc(title, unseen) < 0 {
		return title
	}
	if clean := CleanName(title); clean != "" || strings.TrimSpace(title) == "" {
		return clean
	}
	return "Untitled"
}

// CleanName is a stored name as CheckName accepts it: on one line, with each
// run of refused characters and spaces as one space.
func CleanName(v string) string {
	return strings.Join(strings.FieldsFunc(v, nameSpace), " ")
}

func nameSpace(r rune) bool { return unseen(r) || unicode.IsSpace(r) }

// HasName reports whether CleanName would leave anything, without building it.
func HasName(v string) bool {
	return strings.IndexFunc(v, func(r rune) bool { return !nameSpace(r) }) >= 0
}

func unseen(r rune) bool {
	return unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control, unicode.Zl, unicode.Zp)
}

// JSONHasNUL reports whether a JSON document carries a NUL character: a raw
// NUL byte or a \u0000 escape (not an escaped backslash followed by
// "u0000"). No store can hold one in text, so requests with one are refused.
func JSONHasNUL(raw []byte) bool {
	for i := 0; i < len(raw); i++ {
		switch raw[i] {
		case 0:
			return true
		case '\\':
			j := i
			for j < len(raw) && raw[j] == '\\' {
				j++
			}
			if (j-i)%2 == 1 && j+5 <= len(raw) && string(raw[j:j+5]) == "u0000" {
				return true
			}
			i = j - 1
		}
	}
	return false
}

// CheckMailAddress checks the address itself, not the display name. Sending
// international mailboxes requires SMTPUTF8 at every hop.
func CheckMailAddress(address string) error {
	for _, r := range address {
		if r >= utf8.RuneSelf {
			return Invalid("use an email address with only ASCII characters, like mai@example.com")
		}
		if unicode.IsControl(r) {
			return Invalid("use an email address on one line")
		}
	}
	return nil
}
