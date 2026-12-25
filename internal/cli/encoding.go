package cli

import (
	"bytes"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// utf8JSON is JSON given in a file or on stdin, without the byte order mark
// some Windows tools put before UTF-8. JSON saved as UTF-16, as PowerShell's >
// does, is refused by its cause; what names it in the error.
func utf8JSON(what string, b []byte) ([]byte, error) {
	if bytes.HasPrefix(b, []byte{0xff, 0xfe}) || bytes.HasPrefix(b, []byte{0xfe, 0xff}) {
		return nil, kernel.Invalid("%s is saved as UTF-16, and Cadenza reads JSON as UTF-8", what).
			WithFix("save it as UTF-8, then run the command again")
	}
	return bytes.TrimPrefix(b, []byte("\ufeff")), nil
}
