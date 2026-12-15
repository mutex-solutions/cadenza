package softauthn

import (
	"bytes"
	"testing"
)

func TestCBORHeads(t *testing.T) {
	cases := []struct {
		write func(*cborWriter)
		want  []byte
	}{
		{func(w *cborWriter) { w.int(10) }, []byte{0x0a}},
		{func(w *cborWriter) { w.int(-7) }, []byte{0x26}},
		{func(w *cborWriter) { w.int(500) }, []byte{0x19, 0x01, 0xf4}},
		{func(w *cborWriter) { w.int(1 << 20) }, []byte{0x1a, 0x00, 0x10, 0x00, 0x00}},
		{func(w *cborWriter) { w.int(1 << 40) }, []byte{0x1b, 0, 0, 0x01, 0, 0, 0, 0, 0}},
		{func(w *cborWriter) { w.text("fmt") }, []byte{0x63, 'f', 'm', 't'}},
		{func(w *cborWriter) { w.bytes(make([]byte, 32)) }, append([]byte{0x58, 0x20}, make([]byte, 32)...)},
		{func(w *cborWriter) { w.mapOf(0) }, []byte{0xa0}},
	}
	for i, c := range cases {
		var w cborWriter
		c.write(&w)
		if !bytes.Equal(w.b.Bytes(), c.want) {
			t.Errorf("case %d: % x, want % x", i, w.b.Bytes(), c.want)
		}
	}
}
