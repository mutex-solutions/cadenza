package diskblob

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/media"
)

// A drawing's vector picture, opened by its link in a browser tab. Whatever
// type its record has (a drawing records plain bytes; the same bytes may have
// been uploaded before as a page or a picture, and a caller may ask for any
// type), storage never answers with a type a browser draws as SVG, and only
// as a page inside the sandbox that runs nothing.
func TestReviewDrawingPictureIsNeverServedAsSVGOrALivePage(t *testing.T) {
	e := newEnv(t, 0)
	ctx := context.Background()
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"><script>alert(2)</script></svg>`)
	e.upload(t, svg, media.TypeOctetStream)
	for _, typ := range []string{media.TypeOctetStream, "image/svg+xml", "text/xml", "application/xml", "application/xhtml+xml", "text/html; charset=utf-8",
		media.TypeHTML, media.TypePNG, media.TypeWebP, media.TypeJPEG, media.TypePDF, media.TypeMP4, ""} {
		for _, name := range []string{"drawing.svg", "drawing.svg.html", ""} {
			link, err := e.store.PresignGet(ctx, shaHex(svg), typ, name, time.Minute)
			if err != nil {
				continue // a type storage refuses to sign is as good
			}
			resp, _ := do(t, http.MethodGet, link.URL, nil, nil)
			checkDrawingHeaders(t, typ, resp.Header)
		}
	}
}

func checkDrawingHeaders(t *testing.T, typ string, header http.Header) {
	t.Helper()
	ct, disp, csp := header.Get("Content-Type"), header.Get("Content-Disposition"), header.Get("Content-Security-Policy")
	if header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("asked as %q: a browser may guess the type", typ)
	}
	switch {
	case strings.Contains(ct, "svg") || strings.Contains(ct, "xml"):
		t.Errorf("asked as %q: served as %q", typ, ct)
	case strings.HasPrefix(ct, "text/html"):
		if csp != "sandbox; default-src 'none'" || !strings.HasPrefix(disp, "attachment") {
			t.Errorf("asked as %q: a page with policy %q and disposition %q", typ, csp, disp)
		}
	case ct == media.TypeOctetStream || ct == media.TypeMP4:
		if !strings.HasPrefix(disp, "attachment") {
			t.Errorf("asked as %q: %q is shown in the tab (%q)", typ, ct, disp)
		}
	case ct == media.TypePNG || ct == media.TypeWebP || ct == media.TypeJPEG || ct == media.TypePDF:
		// Shown in the tab as that type; with nosniff the bytes are no picture and nothing runs.
	default:
		t.Errorf("asked as %q: served as %q", typ, ct)
	}
}
