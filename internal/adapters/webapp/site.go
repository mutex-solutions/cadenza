package webapp

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/linksdomain"
)

// SiteConfig is the web app served on its own origin, apart from the API
// (ADR-0020, split): the cadenza-web image. Everything here is read when
// the program starts, so one build runs against any API.
type SiteConfig struct {
	// Addr is where to listen, e.g. ":8080".
	Addr string
	// APIURL is the API's origin, e.g. "https://cadenza-api.example.com":
	// written into /config.js and the security policy, and where the
	// script-free pages are sent.
	APIURL string
	// FilesURLs are object storage origins the app loads files from (R2,
	// S3), added to the security policy.
	FilesURLs []string
	// Apps are the phone apps that open this host's links (the
	// .well-known files).
	Apps linksdomain.Apps
	// Turnstile allows Cloudflare Turnstile in the security policy: set
	// when the API uses it (CADENZA_TURNSTILE_SITE_KEY, the same value).
	Turnstile bool
	// WebSources lets the app call the other servers it adds (the API's
	// CADENZA_WEB_SOURCES, the same value): https anywhere, plain http only
	// on this computer.
	WebSources bool
}

// origins are the other origins the app calls and loads from.
func (c SiteConfig) origins() []string {
	o := append([]string{c.APIURL}, c.FilesURLs...)
	if c.WebSources {
		o = append(o, WebSourceOrigins...)
	}
	return o
}

// WebSourceOrigins are what Add a server can reach: https anywhere, http only on this computer.
var WebSourceOrigins = []string{"https:", "http://localhost:*", "http://127.0.0.1:*"}

// The settings the cadenza-web image reads (deploy/hosted/README.md).
const (
	envAddr        = "CADENZA_ADDR"
	envAPIURL      = "CADENZA_API_URL"
	envFilesURL    = "CADENZA_FILES_URL"
	envAndroidApp  = "CADENZA_ANDROID_APP_ID"
	envAndroidCert = "CADENZA_ANDROID_CERT_SHA256"
	envAppleApp    = "CADENZA_APPLE_APP_ID"
	envTurnstile   = "CADENZA_TURNSTILE_SITE_KEY"
	envWebSources  = "CADENZA_WEB_SOURCES"
)

// LoadSiteConfig reads the cadenza-web settings and checks them.
func LoadSiteConfig(get func(string) string) (SiteConfig, error) {
	c := SiteConfig{Addr: strings.TrimSpace(get(envAddr)),
		Apps: linksdomain.Apps{AndroidPackage: strings.TrimSpace(get(envAndroidApp)),
			AndroidCerts: fields(get(envAndroidCert)), AppleAppID: strings.TrimSpace(get(envAppleApp))},
		Turnstile: strings.TrimSpace(get(envTurnstile)) != "", WebSources: strings.TrimSpace(get(envWebSources)) == "on"}
	if c.Addr == "" {
		c.Addr = ":8080"
	}
	api, err := siteOrigin(envAPIURL, get(envAPIURL))
	if err != nil {
		return SiteConfig{}, err
	}
	if api == "" {
		return SiteConfig{}, fmt.Errorf("set %s to the API's address, e.g. https://cadenza-api.example.com", envAPIURL)
	}
	c.APIURL = api
	for _, f := range fields(get(envFilesURL)) {
		// https://*.<endpoint> covers virtual-host style buckets.
		wild := strings.HasPrefix(f, "https://*.")
		o, err := siteOrigin(envFilesURL, strings.Replace(f, "*.", "", 1))
		if wild {
			o = strings.Replace(o, "https://", "https://*.", 1)
		}
		if err != nil {
			return SiteConfig{}, err
		}
		c.FilesURLs = append(c.FilesURLs, o)
	}
	return c, nil
}

// fields splits a list separated by commas or spaces.
func fields(v string) []string {
	return strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == '\n' })
}

// siteOrigin checks that v is an origin: https, or http on this computer
// for tests; a trailing slash is dropped; "" stays "".
func siteOrigin(name, v string) (string, error) {
	v = strings.TrimRight(strings.TrimSpace(v), "/")
	if v == "" {
		return "", nil
	}
	u, err := url.Parse(v)
	// The origin goes into the security policy: only a plain host and port.
	bad := err != nil || !hostPort.MatchString(u.Host) || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil
	secure := u.Scheme == "https" || u.Scheme == "http" && loopback(u.Hostname())
	if bad || !secure {
		return "", fmt.Errorf("%s %q must be an https:// origin with no path (http only for localhost)", name, v)
	}
	return u.Scheme + "://" + u.Host, nil
}

// hostPort is a DNS name or IPv4 address with an optional port, or an IPv6
// address in brackets.
var hostPort = regexp.MustCompile(`^([A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?|\[[0-9A-Fa-f:.]+\])(:[0-9]{1,5})?$`)

func loopback(host string) bool {
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// serverPages are served by the API host, not the app: the script-free
// pages for people without the app. Sending them there keeps takedowns
// (451) and their cookies on the API host.
var serverPages = []string{"/p/", "/s/", "/invites/", "/invite/"}

// serverPageRedirect sends a server page to the API host: temporary, so
// browsers never keep an old API address.
const serverPageRedirect = http.StatusFound

// Site serves the embedded web app on its own origin: /config.js names the
// API, the script-free pages go to the API host, and every response carries
// the same security headers the server sends with the app.
func Site(c SiteConfig) http.Handler {
	sub, _ := fs.Sub(dist, "dist")
	return site(c, handler(sub))
}

func site(c SiteConfig, app http.Handler) http.Handler {
	csp := ContentSecurityPolicy(c.origins(), c.Turnstile)
	config := configJS(c.APIURL)
	assetLinks, appleLinks := c.Apps.AssetLinks(), c.Apps.AppleAppSiteAssociation()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		SetSecurityHeaders(w.Header(), csp, true)
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		p := r.URL.Path
		switch {
		case p == "/healthz":
			w.Header().Set("Cache-Control", cacheHealth)
			w.Header().Set("Content-Type", healthType)
			_, _ = w.Write([]byte(healthBody))
		case p == "/config.js":
			w.Header().Set("Cache-Control", cacheRevalidate)
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			_, _ = w.Write(config)
		case p == "/.well-known/assetlinks.json":
			wellKnown(w, r, assetLinks)
		case p == "/.well-known/apple-app-site-association":
			wellKnown(w, r, appleLinks)
		case serverPage(p):
			http.Redirect(w, r, c.APIURL+r.URL.RequestURI(), serverPageRedirect) //nolint:gosec // always the configured API's host; the path starts with one of serverPages
		default:
			app.ServeHTTP(w, r)
		}
	})
}

func serverPage(p string) bool {
	for _, prefix := range serverPages {
		if strings.HasPrefix(p, prefix) {
			return true
		}
	}
	return false
}

// configJS is what /config.js says: the API's address, JSON-encoded so no
// value can break out of the string.
func configJS(api string) []byte {
	b, _ := json.Marshal(map[string]string{"apiUrl": api})
	return []byte("window.cadenzaConfig = " + string(b) + ";\n")
}

// How /healthz and the .well-known files are served, here and on Cloudflare
// Pages.
const (
	healthBody     = "ok\n"
	healthType     = "text/plain; charset=utf-8"
	cacheHealth    = "no-store"
	wellKnownType  = "application/json"
	cacheWellKnown = "public, max-age=3600"
)

// wellKnown serves a fixed JSON file, or 404 when it isn't configured.
func wellKnown(w http.ResponseWriter, r *http.Request, body []byte) {
	if body == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", wellKnownType)
	w.Header().Set("Cache-Control", cacheWellKnown)
	_, _ = w.Write(body)
}
