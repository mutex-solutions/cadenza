package cli

import (
	"encoding/binary"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// PowerShell's > saves UTF-16. JSON in it is refused in words that name the
// cause, not as wrong quotes and commas.
func TestJSONSavedAsUTF16SaysSo(t *testing.T) {
	var le, be []byte
	for _, u := range utf16.Encode([]rune("\ufeff{}")) {
		le, be = binary.LittleEndian.AppendUint16(le, u), binary.BigEndian.AppendUint16(be, u)
	}
	w := newWorld(t)
	w.login()
	for order, content := range map[string][]byte{"little endian": le, "big endian": be} {
		w.writeFile("d.json", content)
		for _, args := range [][]string{
			{"post", "--title", "x", "--template", "progress", "--data", "@d.json"},
			{"add-template", "d.json"},
		} {
			before := len(w.stderr.String())
			_, code := w.run(args...)
			if got := w.stderr.String()[before:]; code != spec.ExitError || !strings.Contains(got, "is saved as UTF-16") || !strings.Contains(got, "save it as UTF-8") {
				t.Errorf("%s, %s: exit %d, %s", args[0], order, code, got)
			}
		}
	}
}

// Windows tools put a byte order mark before UTF-8 too, so saving the file
// again as UTF-8 has to be enough.
func TestJSONWithAUTF8ByteOrderMarkIsRead(t *testing.T) {
	w := newWorld(t)
	w.login()
	w.writeFile("d.json", []byte("\ufeff{\"summary\":\"halfway\"}"))
	w.mustRun("post", "--title", "x", "--template", "progress", "--data", "@d.json")
	w.writeFile("t.json", []byte("\ufeff"+`{"name":"db-migration","use_for":"Schema changes","guide":"Say what changes.",`+
		`"slots":[{"name":"summary","block":"text","required":true}],"example":{"summary":"Add index"}}`))
	w.mustRun("add-template", "t.json")
}
