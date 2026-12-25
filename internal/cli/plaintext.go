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
// U+FFFD. Newlines and tabs stay. Titles, replies and
// error messages come from others, so everything but JSON goes through it.
type plainText struct{ w io.Writer }

func (p plainText) Write(b []byte) (int, error) {
	clean := strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && !kernel.OneCleanLine(string(r)) {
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
		fmt.Fprintln(jsonText{a.Stderr}, string(b))
		return
	}
	fmt.Fprintf(a.errText(), "cadenza: %s\n", msg)
}

// errText is stderr for messages a person reads.
func (a *App) errText() io.Writer { return plainText{a.Stderr} }

// jsonText writes encoded JSON so that a terminal acts on none of it. The
// encoder escapes the control characters below U+0020 and leaves DEL, U+0080 to
// U+009F and the marks that turn text as they are; here they become \u escapes,
// which a program reads as the same text. Outside strings JSON holds none of them.
type jsonText struct{ w io.Writer }

func (j jsonText) Write(b []byte) (int, error) {
	var out strings.Builder
	for _, r := range string(b) {
		if r >= 0x7f && !kernel.OneCleanLine(string(r)) {
			fmt.Fprintf(&out, `\u%04x`, r)
			continue
		}
		out.WriteRune(r)
	}
	if _, err := io.WriteString(j.w, out.String()); err != nil {
		return 0, err
	}
	return len(b), nil
}
