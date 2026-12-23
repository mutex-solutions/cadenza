package publicpage

import (
	"html/template"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// GetApp is where a phone's reader gets the Cadenza app (TestFlight or the
// App Store, Google Play or the releases page); empty leaves that phone
// without a Get the app link.
type GetApp struct {
	IOS, Android string
}

// appBar is the line a phone's browser shows on /p/ and /s/ pages: Open in
// Cadenza hands the page to the app, which a link from a server other than
// the app's own can't do by itself.
type appBar struct {
	Open template.URL
	Get  string
}

var (
	iosUA     = regexp.MustCompile(`iPhone|iPad|iPod`)
	androidUA = regexp.MustCompile(`Android`)
)

// appBar is nil on a computer's browser.
func (p *Pages) appBar(r *http.Request) *appBar {
	ua := r.UserAgent()
	var get string
	switch {
	case iosUA.MatchString(ua):
		get = p.d.GetApp.IOS
	case androidUA.MatchString(ua):
		get = p.d.GetApp.Android
	default:
		return nil
	}
	if !strings.HasPrefix(get, "https://") {
		get = ""
	}
	page := p.pageURL(r)
	//nolint:gosec // a fixed scheme with the page's own address escaped into its query
	return &appBar{Open: template.URL("cadenza://open?url=" + url.QueryEscape(page)), Get: get}
}

// pageURL is the page's full address: on this server's public address when
// it is set, else as the browser asked for it.
func (p *Pages) pageURL(r *http.Request) string {
	if base := strings.TrimRight(p.d.PublicURL, "/"); base != "" {
		return base + r.URL.EscapedPath()
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + r.Host + r.URL.EscapedPath()
}
