package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"unicode"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// plainText writes text for a person: a control character, which a terminal
// may act on, and a mark that turns the direction of the text around it become
// U+FFFD. Newlines and tabs stay. Other characters that nobody sees are left
// out, but for those a language or an emoji needs. Titles, replies and
// error messages come from others, so everything but JSON goes through it.
type plainText struct{ w io.Writer }

func (p plainText) Write(b []byte) (int, error) {
	clean := strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && !kernel.OneCleanLine(string(r)) {
			return unicode.ReplacementChar
		}
		return r
	}, strings.ReplaceAll(string(b), "\r\n", "\n"))
	if _, err := io.WriteString(p.w, kernel.SeenSigns(clean)); err != nil {
		return 0, err
	}
	return len(b), nil
}

// notice tells of something that is no error while a command goes on: one
// line of JSON on stderr with --json, like errors, else a line for a person.
func (a *App) notice(msg string) {
	if a.JSON {
		b, _ := json.Marshal(map[string]string{"notice": msg})
		fmt.Fprintln(jsonText{a.Stderr}, string(b))
		return
	}
	fmt.Fprintf(a.errText(), "cadenza: %s\n", msg)
}

// errText is stderr for messages a person reads.
func (a *App) errText() io.Writer { return plainText{a.Stderr} }

// jsonText writes encoded JSON so that a terminal acts on none of it: what
// the encoder leaves as it is becomes an escape (kernel.EscapeUnseen), which a
// program reads as the same text.
type jsonText struct{ w io.Writer }

func (j jsonText) Write(b []byte) (int, error) {
	if _, err := io.WriteString(j.w, kernel.EscapeUnseen(string(b))); err != nil {
		return 0, err
	}
	return len(b), nil
}
