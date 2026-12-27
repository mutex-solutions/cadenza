package kernel

import "unicode"

// OneCleanLine reports whether s is one line of plain text: no control
// characters, so no line break, and none that change the direction of the
// text around it. Short texts an agent writes and an app shows beside its
// own words (a page title, a question's group and reason) are checked with it.
func OneCleanLine(s string) bool {
	for _, r := range s {
		if BreaksPlainLine(r) {
			return false
		}
	}
	return true
}

// BreaksPlainLine reports which characters OneCleanLine refuses.
func BreaksPlainLine(r rune) bool {
	return unicode.IsControl(r) || (r >= 0x2028 && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069)
}
