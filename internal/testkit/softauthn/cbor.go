package softauthn

import (
	"bytes"
	"encoding/binary"
)

// The few CBOR (RFC 8949) items an authenticator writes: integers, byte and
// text strings, and maps whose entries are written in the order given.
const (
	majorUint  = 0
	majorNeg   = 1
	majorBytes = 2
	majorText  = 3
	majorMap   = 5
)

// cborWriter appends CBOR items to a buffer.
type cborWriter struct{ b bytes.Buffer }

// head writes an item's major type and its argument.
func (w *cborWriter) head(major byte, n uint64) {
	m := major << 5
	switch {
	case n < 24:
		w.b.WriteByte(m | byte(n))
	case n <= 0xff:
		w.b.Write([]byte{m | 24, byte(n)})
	case n <= 0xffff:
		w.b.WriteByte(m | 25)
		w.b.Write(binary.BigEndian.AppendUint16(nil, uint16(n)))
	case n <= 0xffffffff:
		w.b.WriteByte(m | 26)
		w.b.Write(binary.BigEndian.AppendUint32(nil, uint32(n)))
	default:
		w.b.WriteByte(m | 27)
		w.b.Write(binary.BigEndian.AppendUint64(nil, n))
	}
}

func (w *cborWriter) int(v int64) {
	if v >= 0 {
		w.head(majorUint, uint64(v))
		return
	}
	w.head(majorNeg, uint64(-1-v))
}

func (w *cborWriter) bytes(v []byte) {
	w.head(majorBytes, uint64(len(v)))
	w.b.Write(v)
}

func (w *cborWriter) text(v string) {
	w.head(majorText, uint64(len(v)))
	w.b.WriteString(v)
}

func (w *cborWriter) mapOf(entries uint64) { w.head(majorMap, entries) }

// coseES256 is a P-256 public key as a COSE_Key (RFC 9053): kty EC2, alg
// ES256, crv P-256, x, y. point is the uncompressed point 0x04 || x || y.
func coseES256(point []byte) []byte {
	var w cborWriter
	w.mapOf(5)
	w.int(1) // kty
	w.int(2) // EC2
	w.int(3) // alg
	w.int(-7)
	w.int(-1) // crv
	w.int(1)  // P-256
	w.int(-2) // x
	w.bytes(point[1:33])
	w.int(-3) // y
	w.bytes(point[33:65])
	return w.b.Bytes()
}

// attestationNone is an attestation object with the "none" format.
func attestationNone(authData []byte) []byte {
	var w cborWriter
	w.mapOf(3)
	w.text("fmt")
	w.text("none")
	w.text("attStmt")
	w.mapOf(0)
	w.text("authData")
	w.bytes(authData)
	return w.b.Bytes()
}
