package media

import (
	"bytes"
	"encoding/binary"
	"iter"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// wideSample is how many bytes WideText looks at when a text has no byte order
// mark, unless the first zero byte comes later.
const wideSample = 64 << 10

// wideRun is how many ASCII characters in a row a secret has at least: "pwd=".
const wideRun = 4

// Wide is how to look for secrets in text saved with two or four bytes a
// character.
type Wide struct {
	sure   *wideForm  // what the text is most likely in
	others []wideForm // what it can be in as well
}

// wideForm is UTF-16 or UTF-32 in one byte order.
type wideForm struct {
	size  int // bytes a character
	order binary.ByteOrder
}

var wideForms = []wideForm{{4, binary.LittleEndian}, {2, binary.LittleEndian}, {4, binary.BigEndian}, {2, binary.BigEndian}}

// WideText tells by a file's first bytes what it can be read as. It takes more
// for text than UTF16Order, which says what a page is shown as: this is for
// looking for secrets, where text not read is a secret not found.
func WideText(head []byte) Wide {
	if f := markedForm(head); f != nil {
		return Wide{sure: f}
	}
	order := UTF16Order(head)
	zero := bytes.IndexByte(head, 0)
	if zero < 0 {
		return Wide{others: wideForms} // no ASCII in two bytes so far, which says nothing of the rest
	}
	if zero < wideSample {
		head = head[:min(len(head), wideSample)]
	}
	head = head[:len(head)&^3]
	var w Wide
	most := 0
	for _, f := range wideForms {
		ascii, ok := f.asciiInText(head)
		if order != nil && f == (wideForm{2, order}) {
			w.sure, most = &f, len(head)
		} else if ok && ascii > most {
			w.sure, most = &f, ascii
		}
		if ok {
			w.others = append(w.others, f)
		}
	}
	return w
}

// markedForm is what the byte order mark at the start of head says, nil
// without one.
func markedForm(head []byte) *wideForm {
	for _, f := range wideForms { // UTF-32 first: its mark can start with that of UTF-16
		if f.size == 4 && len(head) >= 4 && f.order.Uint32(head) == '\ufeff' || f.size == 2 && len(head) >= 2 && f.order.Uint16(head) == '\ufeff' {
			return &f
		}
	}
	return nil
}

// Sure reports whether the file's first bytes say how to read it.
func (w Wide) Sure() bool { return w.sure != nil }

// Possible reports whether the file can be such text at all.
func (w Wide) Possible() bool { return w.sure != nil || len(w.others) > 0 }

// Texts are what to look for secrets in, as UTF-8, in a part of the file: the
// part as it is most likely meant, and as it can be read too where that shows
// ASCII text. A part has to be a multiple of four bytes long, except the last.
func (w Wide) Texts(part []byte) (texts [][]byte) {
	if w.sure != nil {
		texts = append(texts, w.sure.read(part))
		// The UTF-32LE mark is also a UTF-16LE mark followed by a NUL.
		// Keep checking both readings in every window of a marked file.
		if len(w.others) == 0 && *w.sure == (wideForm{4, binary.LittleEndian}) {
			le := wideForm{2, binary.LittleEndian}
			if le.hasRun(part) {
				texts = append(texts, le.read(part))
			}
		}
	}
	if len(w.others) == 0 || bytes.IndexByte(part, 0) < 0 {
		return texts // every ASCII character has a zero byte in these forms
	}
	for _, f := range w.others {
		if w.sure != nil && f == *w.sure || !f.hasRun(part) {
			continue
		}
		if _, ok := f.asciiInText(part); ok {
			texts = append(texts, f.read(part))
		}
	}
	return texts
}

func (f wideForm) read(b []byte) []byte {
	// A pair of bytes needs at most three in UTF-8; four need at most four.
	capacity := len(b)
	if f.size == 2 {
		capacity = len(b) / 2 * 3
	}
	out := make([]byte, 0, capacity)
	for r := range f.runes(b) {
		out = utf8.AppendRune(out, r)
	}
	return out
}

// runes reads without making a copy, so comparing encodings costs no
// more space for a long text than for a short one.
func (f wideForm) runes(b []byte) iter.Seq[rune] {
	return func(yield func(rune) bool) {
		for i := 0; i+f.size <= len(b); {
			r, size := f.next(b[i:])
			first := i == 0
			i += size
			if first && r == '\ufeff' {
				continue
			}
			if !yield(r) {
				return
			}
		}
	}
}

// next reads one character, replacing an unpaired surrogate or an invalid
// code point without consuming the following character.
func (f wideForm) next(b []byte) (rune, int) {
	if f.size == 4 {
		u := f.order.Uint32(b)
		if u > unicode.MaxRune || utf16.IsSurrogate(rune(u)) {
			return unicode.ReplacementChar, 4
		}
		return rune(u), 4
	}
	r := rune(f.order.Uint16(b))
	if !utf16.IsSurrogate(r) {
		return r, 2
	}
	if len(b) >= 4 {
		if pair := utf16.DecodeRune(r, rune(f.order.Uint16(b[2:]))); pair != unicode.ReplacementChar {
			return pair, 4
		}
	}
	return unicode.ReplacementChar, 2
}

// hasRun reports whether b, read in this form, has wideRun ASCII characters in
// a row. It decodes nothing: most parts have none in the wrong form.
func (f wideForm) hasRun(b []byte) bool {
	low := 0 // where in a character its lowest byte is
	if f.order == binary.BigEndian {
		low = f.size - 1
	}
	run := 0
	for i := 0; i+f.size <= len(b); i += f.size {
		c, high := b[i+low], b[i+f.size-1-low]
		if f.size == 4 {
			high |= b[i+1] | b[i+2]
		}
		if high != 0 || c < ' ' || c > '~' {
			run = 0
		} else if run++; run == wideRun {
			return true
		}
	}
	return false
}

// asciiInText is how many ASCII characters a text has, and false for what is
// not text: it has a control character, or more than a few that nobody can see.
func (f wideForm) asciiInText(b []byte) (ascii int, ok bool) {
	all, odd := 0, 0
	for r := range f.runes(b) {
		all++
		switch {
		case r < ' ' && !strings.ContainsRune("\t\n\v\f\r\b\x1b", r), r == 0x7f:
			return 0, false
		case r < 0x7f:
			ascii++
		case r == unicode.ReplacementChar, !unicode.IsPrint(r) && !unicode.IsSpace(r) && !unicode.Is(unicode.Cf, r):
			odd++
		}
	}
	return ascii, all > 0 && odd*20 <= all
}
