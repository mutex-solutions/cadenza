package cli

import (
	"encoding/json"
	"fmt"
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

// notice tells of something that is no error while a command goes on: one
// line of JSON on stderr with --json, like errors, else a line for a person.
func (a *App) notice(msg string) {
	if a.JSON {
		b, _ := json.Marshal(map[string]string{"notice": msg})
		fmt.Fprintln(a.Stderr, string(b))
		return
	}
	fmt.Fprintf(a.errText(), "cadenza: %s\n", msg)
}

// errText is stderr for messages a person reads.
func (a *App) errText() io.Writer { return plainText{a.Stderr} }
