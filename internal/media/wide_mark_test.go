package media

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestBothMarkedReadings(t *testing.T) {
	b := wide16(binary.LittleEndian, "\ufeff\x00ordinary text")
	texts := WideText(b).Texts(b)
	for _, s := range texts {
		if bytes.Contains(s, []byte("ordinary text")) {
			return
		}
	}
	t.Fatal("missing UTF-16 reading")
}
