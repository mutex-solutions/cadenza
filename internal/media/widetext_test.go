package media

import (
	"crypto/sha256"
	"encoding/binary"
	"strings"
	"testing"
	"unicode/utf16"
)

func wide32(order binary.AppendByteOrder, s string) []byte {
	b, _ := binary.Append(nil, order.(binary.ByteOrder), []rune(s)) // runes have a fixed size
	return b
}

func wide16(order binary.AppendByteOrder, s string) (b []byte) {
	for _, u := range utf16.Encode([]rune(s)) {
		b = order.AppendUint16(b, u)
	}
	return b
}

func TestWideText(t *testing.T) {
	chinese := strings.Repeat("服务器日志记录了所有请求和回答的内容", 40)
	for name, text := range map[string]string{
		"English":            "all fine\r\nstill fine\r\n",
		"Chinese, one break": chinese + "\n" + chinese,
		"Vietnamese":         strings.Repeat("Đặt lại mật khẩu ở đây\r\n", 5),
		"Persian":            strings.Repeat("می\u200cخواهم نمی\u200cدانم\n", 5),
		"emoji":              strings.Repeat("🚀🎉 ", 20),
		"terminal colours":   "\x1b[32mall fine\x1b[0m\n",
	} {
		for order, o := range map[string]binary.AppendByteOrder{"little": binary.LittleEndian, "big": binary.BigEndian} {
			for _, mark := range []string{"", "\ufeff"} {
				for bits, enc := range map[string]func(binary.AppendByteOrder, string) []byte{"16": wide16, "32": wide32} {
					b := enc(o, mark+text)
					w := WideText(b)
					if texts := w.Texts(b); !w.Sure() || len(texts) == 0 || string(texts[0]) != text {
						t.Errorf("%s as UTF-%s, %s endian, mark %q: not read", name, bits, order, mark)
					}
				}
			}
		}
	}
}

func TestWideTextLeavesOtherFiles(t *testing.T) {
	random := make([]byte, 1, 4096)
	for len(random) < 4000 {
		sum := sha256.Sum256(random)
		random = append(random, sum[:]...)
	}
	var numbers []byte
	for i := range uint32(1024) {
		numbers = binary.LittleEndian.AppendUint32(numbers, i)
	}
	for name, b := range map[string][]byte{
		"nothing": nil, "three bytes": {'a', 0, 'b'}, "UTF-8": []byte("password=x\n中文\n"), "UTF-8 with its mark": []byte("\ufeffhello"),
		"zeros": make([]byte, 64), "random": random, "numbers": numbers,
		"a ZIP": []byte("PK\x03\x04\x14\x00\x08\x00\x08\x00\x00\x00\x00\x00\x00\x00\x00\x00"),
	} {
		if w := WideText(b); w.Sure() || len(w.Texts(b)) > 0 {
			t.Errorf("%s was taken for wide text", name)
		}
	}
}
