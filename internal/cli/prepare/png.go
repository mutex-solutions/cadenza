package prepare

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"

	"github.com/mutex-solutions/cadenza/internal/media"
)

const pngSignature = "\x89PNG\r\n\x1a\n"

// pngShown are the PNG chunks that make the picture: its pixels, colours and
// animation. Everything else (text, EXIF with a place, the time, private
// chunks) could tell what the picture doesn't show, so it is left out.
// client/packages/app-state/src/sharpPng.ts keeps the same ones.
var pngShown = map[string]bool{
	"IHDR": true, "PLTE": true, "IDAT": true, "IEND": true, "tRNS": true,
	"cHRM": true, "gAMA": true, "iCCP": true, "sBIT": true, "sRGB": true, "cICP": true, "mDCV": true, "cLLI": true,
	"bKGD": true, "pHYs": true, "acTL": true, "fcTL": true, "fdAT": true,
}

// sharpImage is the PNG to store when raw is one and the account keeps its
// pictures sharp; nil when it is to be made smaller. The warning says why a
// picture that should stay sharp doesn't.
func sharpImage(ctx context.Context, name string, raw []byte, opts Options) (sharp []byte, warning string, err error) {
	if opts.KeepSharp == nil || !bytes.HasPrefix(raw, []byte(pngSignature)) {
		return nil, "", nil
	}
	keep, err := opts.KeepSharp(ctx)
	if err != nil || !keep {
		return nil, "", err
	}
	sharp, ok := shownChunks(raw)
	if !ok {
		return nil, name + ": made smaller, not kept sharp: the PNG is damaged", nil
	}
	if limit := media.MaxBytes(media.TypePNG); int64(len(sharp)) > limit {
		return nil, fmt.Sprintf("%s: made smaller, not kept sharp: it %s", name, media.OverLimit(int64(len(sharp)), limit, media.KindImage)), nil
	}
	return sharp, "", nil
}

// shownChunks copies a PNG with only its pngShown chunks and which way up it
// is, up to its end mark; false when it is cut short.
func shownChunks(raw []byte) ([]byte, bool) {
	out := append(make([]byte, 0, len(raw)), pngSignature...)
	whole := eachChunk(raw, func(name string, chunk []byte) {
		if pngShown[name] {
			out = append(out, chunk...)
		} else if name == "eXIf" {
			out = append(out, turnChunk(turnOf(chunk[8:len(chunk)-4]))...)
		}
	})
	return out, whole
}

// eachChunk calls f with every chunk of a PNG up to its end mark; false when
// it is cut short.
func eachChunk(raw []byte, f func(name string, chunk []byte)) bool {
	for at := len(pngSignature); at+12 <= len(raw); {
		// Length, name, data, checksum.
		size := int64(binary.BigEndian.Uint32(raw[at:])) + 12
		if size > int64(len(raw)-at) {
			return false
		}
		chunk := raw[at : at+int(size)]
		name := string(chunk[4:8])
		f(name, chunk)
		if name == "IEND" {
			return true
		}
		at += int(size)
	}
	return false
}
