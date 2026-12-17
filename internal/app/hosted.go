package app

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Hosted holds the settings a server open to the public needs (ADR-0020,
// H1): where the web app lives when it is not served by this program, which
// web origins may call the API, and the legal and support links.
type Hosted struct {
	// WebURL is where people open the web app. When its origin differs from
	// the public URL's, the server runs split: the API answers those origins'
	// cross-origin calls with cookies, and sends browsers that open it
	// directly to the web app.
	WebURL string
	// CORSOrigins are more web origins allowed to call the API (preview
	// deploys, a second web domain).
	CORSOrigins []string
	// Legal are the terms, privacy, support and status links; TermsVersion
	// is what the owner accepts at first-run setup.
	Legal spec.Legal
}

// loadHosted reads the CADENZA_WEB_URL, CADENZA_CORS_ORIGINS and legal
// link settings; publicURL is the default web address.
func loadHosted(get func(string) string, publicURL string) Hosted {
	web := get("CADENZA_WEB_URL")
	if web == "" {
		web = publicURL
	}
	h := Hosted{
		WebURL: strings.TrimRight(web, "/"),
		Legal: spec.Legal{TermsURL: get("CADENZA_TERMS_URL"), TermsVersion: get("CADENZA_TERMS_VERSION"),
			PrivacyURL: get("CADENZA_PRIVACY_URL"), SupportURL: get("CADENZA_SUPPORT_URL"),
			StatusURL: get("CADENZA_STATUS_URL")},
	}
	for o := range strings.SplitSeq(get("CADENZA_CORS_ORIGINS"), ",") {
		if o = strings.TrimRight(strings.TrimSpace(o), "/"); o != "" {
			h.CORSOrigins = append(h.CORSOrigins, o)
		}
	}
	return h
}

func (h Hosted) validate() error {
	if err := checkHTTPURL("CADENZA_WEB_URL", h.WebURL); err != nil {
		return err
	}
	for _, o := range h.CORSOrigins {
		if u, err := url.Parse(o); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" {
			return fmt.Errorf("CADENZA_CORS_ORIGINS: %q must be an origin such as https://cadenza.example.com (no path)", o)
		}
	}
	if (h.Legal.TermsURL == "") != (h.Legal.TermsVersion == "") {
		return fmt.Errorf("set CADENZA_TERMS_URL and CADENZA_TERMS_VERSION together: people accept a version of the terms at an address")
	}
	links := map[string]string{"CADENZA_TERMS_URL": h.Legal.TermsURL, "CADENZA_PRIVACY_URL": h.Legal.PrivacyURL,
		"CADENZA_STATUS_URL": h.Legal.StatusURL}
	for name, v := range links {
		if v != "" {
			if err := checkHTTPURL(name, v); err != nil {
				return err
			}
		}
	}
	if s := h.Legal.SupportURL; s != "" && !strings.HasPrefix(s, "mailto:") {
		if err := checkHTTPURL("CADENZA_SUPPORT_URL", s); err != nil {
			return fmt.Errorf("%w, or a mailto: address", err)
		}
	}
	return nil
}

func checkHTTPURL(name, v string) error {
	u, err := url.Parse(v)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("%s %q must be an http(s) URL", name, v)
	}
	return nil
}

// Split reports whether the web app is served from another origin than
// the API.
func (c Config) Split() bool { return origin(c.Hosted.WebURL) != origin(c.PublicURL) }

// WebOrigins are the origins allowed to call the API from a browser with
// credentials: the web app's in split mode, and CADENZA_CORS_ORIGINS.
func (c Config) WebOrigins() []string {
	var out []string
	if c.Split() {
		out = append(out, origin(c.Hosted.WebURL))
	}
	return append(out, c.Hosted.CORSOrigins...)
}

// Hosts are the host names the server answers on: the API's and the web
// app's. Reports must name an address on one of them.
func (c Config) Hosts() []string {
	hosts := []string{hostOf(c.PublicURL)}
	if w := hostOf(c.Hosted.WebURL); w != hosts[0] {
		hosts = append(hosts, w)
	}
	return hosts
}

// origin is scheme://host[:port] of a URL that passed validation.
func origin(raw string) string {
	u, _ := url.Parse(raw)
	return u.Scheme + "://" + u.Host
}

func hostOf(raw string) string {
	u, _ := url.Parse(raw)
	return u.Hostname()
}
