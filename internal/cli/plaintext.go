package cli

import (
	"io"
	"strings"
	"unicode"
)

// plainText writes text for a person: a control character, which a terminal
// may act on, becomes U+FFFD. Newlines and tabs stay. Titles, replies and
// error messages come from others, so everything but JSON goes through it.
type plainText struct{ w io.Writer }

func (p plainText) Write(b []byte) (int, error) {
	clean := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return unicode.ReplacementChar
		}
		return r
	}, strings.ReplaceAll(string(b), "\r\n", "\n"))
	if _, err := io.WriteString(p.w, clean); err != nil {
		return 0, err
	}
	return len(b), nil
}

// errText is stderr for messages a person reads.
func (a *App) errText() io.Writer { return plainText{a.Stderr} }
