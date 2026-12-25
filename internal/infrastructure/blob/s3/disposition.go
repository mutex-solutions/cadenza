package s3

import (
	"mime"

	"github.com/mutex-solutions/cadenza/internal/media"
)

// contentType is the type the object is stored and served as. Types Cadenza
// does not store become application/octet-stream.
func contentType(ct string) string {
	if media.Allowed(ct) {
		return ct
	}
	return media.TypeOctetStream
}

// servedType is the type a download is signed to answer with. A page is
// served as application/octet-stream: object storage can't add the sandbox
// CSP and nosniff header the server's own disk storage sends with pages, so
// a page link opened directly must never be HTML on the storage origin. The
// apps read a page's text whatever its type.
func servedType(ct string) string {
	if t := contentType(ct); media.KindOf(t) != media.KindWebpage {
		return t
	}
	return media.TypeOctetStream
}

// disposition is "inline" for images and PDFs, which a browser shows by
// themselves, and "attachment" for everything else. The apps play a video
// either way; its link then saves the file. An HTML page opened directly must
// download, not run scripts on the storage origin.
func disposition(ct, name string) string {
	kind := "attachment"
	switch media.KindOf(contentType(ct)) {
	case media.KindImage, media.KindDocument:
		kind = "inline"
	}
	if name == "" || media.ValidName(name) != nil {
		return kind
	}
	if v := mime.FormatMediaType(kind, map[string]string{"filename": name}); v != "" {
		return v
	}
	return kind
}
