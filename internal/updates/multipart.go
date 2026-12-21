package updates

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strconv"
)

// responsePart is the one part of a manifest response.
type responsePart struct {
	name string // "manifest" or "directive"
	doc  Signed
}

// writeMultipart sends part as a multipart/mixed body. The part body is the
// stored bytes, unchanged, because the signature covers exactly those bytes.
func writeMultipart(w http.ResponseWriter, part responsePart) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	// Lower-case names set directly: the iOS client looks up expo-signature
	// case-sensitively, and Set would canonicalise it to Expo-Signature.
	h := textproto.MIMEHeader{
		"content-disposition": {`form-data; name="` + part.name + `"`},
		"content-type":        {"application/json; charset=utf-8"},
	}
	if part.doc.Signature != "" {
		h["expo-signature"] = []string{part.doc.Signature}
	}
	pw, err := mw.CreatePart(h)
	if err == nil {
		_, err = pw.Write([]byte(part.doc.Body))
	}
	if err == nil {
		err = mw.Close()
	}
	if err != nil { // writes to a bytes.Buffer do not fail
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "multipart/mixed; boundary="+mw.Boundary())
	w.Header().Set("Content-Length", strconv.Itoa(buf.Len()))
	w.WriteHeader(http.StatusOK)
	w.Write(buf.Bytes())
}
