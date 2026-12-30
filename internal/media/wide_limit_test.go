package media

import (
	"bytes"
	"encoding/binary"
	"runtime"
	"testing"
)

func TestWideSampleCost(t *testing.T) {
	b := bytes.Repeat([]byte("A"), 10<<20)
	b[wideSample] = 0
	var a, z runtime.MemStats
	runtime.ReadMemStats(&a)
	texts := WideText(b).Texts(b)
	runtime.ReadMemStats(&z)
	t.Logf("%d bytes", z.TotalAlloc-a.TotalAlloc)
	if len(texts) == 0 || z.TotalAlloc-a.TotalAlloc > 32<<20 {
		t.Error("expected one bounded reading")
	}
}

func TestWideCharacters(t *testing.T) {
	b := []byte{0x00, 0xd8, 'a', 0, 0x3d, 0xd8, 0x80, 0xde, 0, 0xdc, 0xff}
	if got := string(FromUTF16(b, binary.LittleEndian)); got != "�a🚀�" {
		t.Fatalf("got %q", got)
	}
}
