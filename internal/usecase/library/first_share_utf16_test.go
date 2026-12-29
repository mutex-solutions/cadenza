package library_test

import (
	"encoding/binary"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A log saved as UTF-16, as Windows tools do, is looked through like any other,
// with or without its byte order mark, and past the first part read.
func TestASecretInAUTF16LogIsFound(t *testing.T) {
	text := strings.Repeat("all fine\r\n", 20_000) + "password=" + madeUpPassword + "\r\n"
	for name, c := range map[string]struct {
		mark  string
		order binary.AppendByteOrder
	}{"little endian": {"\ufeff", binary.LittleEndian}, "big endian": {"\ufeff", binary.BigEndian},
		"without a mark": {"", binary.LittleEndian}} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			var b []byte
			for _, u := range utf16.Encode([]rune(c.mark + text)) {
				b = c.order.AppendUint16(b, u)
			}
			ref := f.UploadAs(t, f.a, "app.log", media.TypeOctetStream, b)
			out, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Log", RetryID: "r1", Attachments: []library.AttachmentInput{{File: &ref}}})
			mustOK(t, err)
			wantCheck(t, f.firstShare(t, out.ThreadID).Check,
				library.SecretCheck{State: library.CheckFound, Version: 1, Number: 1, Kind: "assignment", Where: library.SecretInFile})
		})
	}
}
