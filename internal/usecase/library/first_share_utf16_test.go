package library_test

import (
	"encoding/binary"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A log saved as UTF-16 or UTF-32 is looked through like any other, with or
// without its byte order mark, in any language, and past the first part read.
func TestASecretInAWideLogIsFound(t *testing.T) {
	english := strings.Repeat("all fine\r\n", 20_000)
	chinese := strings.Repeat("服务器日志记录了所有请求和回答的内容", 40) + "\r\n"
	long := strings.Repeat("服务器日志记录了所有请求和回答的内容", 4000)
	utf32 := func(order binary.ByteOrder) func(string) []byte {
		return func(s string) []byte {
			b, _ := binary.Append(nil, order, []rune(s)) // runes have a fixed size
			return b
		}
	}
	utf16 := func(order binary.AppendByteOrder) func(string) []byte {
		return func(s string) (b []byte) {
			for _, u := range utf16.Encode([]rune(s)) {
				b = order.AppendUint16(b, u)
			}
			return b
		}
	}

	for name, c := range map[string]struct {
		text string
		save func(string) []byte
	}{
		"UTF-16, little endian":          {"\ufeff" + english, utf16(binary.LittleEndian)},
		"UTF-16, big endian":             {"\ufeff" + english, utf16(binary.BigEndian)},
		"UTF-16 without a mark":          {english, utf16(binary.LittleEndian)},
		"Chinese UTF-16 without a mark":  {chinese, utf16(binary.LittleEndian)},
		"Chinese, big, without a mark":   {chinese, utf16(binary.BigEndian)},
		"UTF-32, little endian":          {"\ufeff" + english, utf32(binary.LittleEndian)},
		"UTF-32, big endian":             {"\ufeff" + english, utf32(binary.BigEndian)},
		"UTF-32 without a mark":          {english, utf32(binary.LittleEndian)},
		"Chinese UTF-32, without a mark": {chinese, utf32(binary.BigEndian)},
		"long Chinese before it":         {long, utf16(binary.LittleEndian)},
		"longer than the first part":     {strings.Repeat(long, 4), utf16(binary.BigEndian)},
		"long Chinese, UTF-32":           {long, utf32(binary.LittleEndian)},
		"letters that read both ways":    {strings.Repeat("\u4e00", 200), utf16(binary.LittleEndian)},
		"the same, big endian":           {strings.Repeat("\u4e00", 200), utf16(binary.BigEndian)},
		"many that read both ways":       {strings.Repeat("\u4e00", 200_000), utf16(binary.LittleEndian)},
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			ref := f.UploadAs(t, f.a, "app.log", media.TypeOctetStream, c.save(c.text+"password="+madeUpPassword+"\r\n"))
			out, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Log", RetryID: "r1", Attachments: []library.AttachmentInput{{File: &ref}}})
			mustOK(t, err)
			wantCheck(t, f.firstShare(t, out.ThreadID).Check,
				library.SecretCheck{State: library.CheckFound, Version: 1, Number: 1, Kind: "assignment", Where: library.SecretInFile})
		})
	}
}
