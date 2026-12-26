package kernel

import "strings"

// Quoted is text somebody else wrote, to stand after words that say whose it
// is: every line but the first starts with "> ", so no line of it reads as
// said by anybody else.
func Quoted(s string) string {
	s = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\u2028", "\n", "\u2029", "\n", "\v", "\n", "\f", "\n", "\u0085", "\n").Replace(strings.TrimSpace(s))
	return strings.ReplaceAll(s, "\n", "\n> ")
}
