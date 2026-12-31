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
	"github.com/mutex-solutions/cadenza/internal/pkg/onesite"
)

// SiteConfig configures the cadenza-web image: the web app on its own origin,
// apart from the API. It is read at start-up, so one build runs against any API.
type SiteConfig struct {
	Addr string
	// APIURL is the API's origin: written into /config.js and the security
	// policy, and where the script-free pages are sent.
	APIURL string
	// FilesURLs are object storage origins the app loads files from.
	FilesURLs []string
	// Apps are the phone apps that open this host's links.
	Apps linksdomain.Apps
	// Turnstile must match the API's CADENZA_TURNSTILE_SITE_KEY being set.
	Turnstile bool
	// WebSources must match the API's CADENZA_WEB_SOURCES.
	WebSources bool
}

// policy is the app's security policy; added are the servers added in the
// browser that asks.
func (c SiteConfig) policy(added []string) string {
	files := append([]string{c.APIURL}, c.FilesURLs...)
	var reach []string
	if c.WebSources {
		files, reach = append(files, added...), WebSourceOrigins
	}
	return ContentSecurityPolicy(files, reach, c.Turnstile)
}

// WebSourceOrigins are what Add a server can reach: https anywhere, http only on this computer.
var WebSourceOrigins = []string{"https:", "http://localhost:*", "http://127.0.0.1:*"}

// The settings are documented in deploy/hosted/README.md.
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

// Warning says what to look after when Safari keeps no sign-in between the
// API's name and any other; "" when a second name can work. The image doesn't
// know the address people open it at.
func (c SiteConfig) Warning() string {
	u, err := url.Parse(c.APIURL)
	if err != nil || !onesite.Alone(u.Hostname()) {
		return ""
	}
	return fmt.Sprintf("nobody can sign in with Safari or on an iPhone unless the web app is opened at the API's own name, %s (another port is fine): "+
		"they keep no sign-in between two home names; or don't run this image and open the web app at the server", u.Hostname())
}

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
	if bad || u.Scheme != "https" && (u.Scheme != "http" || !loopback(u.Hostname())) {
		return "", fmt.Errorf("%s %q must be an https:// origin with no path (http only for localhost)", name, v)
	}
	return u.Scheme + "://" + u.Host, nil
}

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
var serverPages = []string{"/p/", "/s/", "/l/", "/invites/", "/invite/", "/notice/"}

// serverPageRedirect is temporary so browsers never keep an old API address.
const serverPageRedirect = http.StatusFound

// Site serves the embedded web app on its own origin: /config.js names the
// API, the script-free pages go to the API host, and every response carries
// the same security headers the server sends with the app.
func Site(c SiteConfig) http.Handler {
	sub, _ := fs.Sub(dist, "dist")
	return site(c, handlerFor(sub, c.APIURL))
}

func site(c SiteConfig, app http.Handler) http.Handler {
	config := configJS(c.APIURL)
	assetLinks, appleLinks := c.Apps.AssetLinks(), c.Apps.AppleAppSiteAssociation()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var added []string
		if c.WebSources {
			added = AddedServers(r)
		}
		SetSecurityHeaders(w.Header(), c.policy(added), true)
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

// Cloudflare Pages serves /healthz and the .well-known files the same way.
const (
	healthBody     = "ok\n"
	healthType     = "text/plain; charset=utf-8"
	cacheHealth    = "no-store"
	wellKnownType  = "application/json"
	cacheWellKnown = "public, max-age=3600"
)

func wellKnown(w http.ResponseWriter, r *http.Request, body []byte) {
	if body == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", wellKnownType)
	w.Header().Set("Cache-Control", cacheWellKnown)
	_, _ = w.Write(body)
}
