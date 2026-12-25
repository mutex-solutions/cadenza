package webapp

import "net/http"

// TurnstileOrigin serves Cloudflare Turnstile's script and frame.
const TurnstileOrigin = "https://challenges.cloudflare.com"

// PageLinksHash allows only the viewer's own script in srcdoc frames, which inherit the host policy
// (the script-free copy pages use it; the app gives a web page the frame below). That script carries
// links out, and says how tall the page is.
const PageLinksHash = "'sha256-Bl+YHWFoo9hTpKHRbpsXrVWoUdY+Nxml0j77DPxITxE='"

// pageFrame is the empty page the viewer writes an artifact's web page into,
// inside a sandboxed frame. It is the one response with its own policy, so
// the page's inline scripts run there and nowhere in the app.
const pageFrame = "page-frame.html"

// WebPagePolicy is the viewer's policy for an artifact's web page: its own
// inline scripts and styles, no network at all.
const WebPagePolicy = "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data: blob:; media-src data: blob:; font-src data:"

// pageFramePolicy adds what only a header can say: the frame never gets the
// app's origin, however it is opened, and only the app may frame it.
const pageFramePolicy = WebPagePolicy + "; sandbox allow-scripts; frame-ancestors 'self'"

// setPageFrameHeaders replaces the app's policy on the frame page.
func setPageFrameHeaders(h http.Header) {
	h.Set("Content-Security-Policy", pageFramePolicy)
	h.Set("X-Frame-Options", "SAMEORIGIN")
}

// ContentSecurityPolicy is the policy the web app runs under, wherever it is
// served: inside the server or on its own origin (the cadenza-web image).
// files are the other origins it loads pictures, video and files from:
// object storage, in split mode the API, and the servers added in this
// browser (AddedServers). reach are more it only calls (WebSourceOrigins):
// what Add a server may ask, but nothing an artifact names is loaded from
// there. turnstile allows Cloudflare
// Turnstile's script and frame, only when the server uses it. Agent
// webpages run only inside sandboxed frames. script-src has no
// 'unsafe-eval': charts run vega's expression interpreter (no generated
// code), as they must in the phone's WebView, and agent webpages get no eval
// from their own frame policy.
func ContentSecurityPolicy(files, reach []string, turnstile bool) string {
	extra, calls := "", ""
	for _, s := range files {
		extra += " " + s
	}
	for _, s := range reach {
		calls += " " + s
	}
	human := ""
	if turnstile {
		human = " " + TurnstileOrigin
	}
	return "default-src 'self'; script-src 'self'" + human + " " + PageLinksHash + "; style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' data: blob:" + extra + "; media-src 'self' blob:" + extra + "; connect-src 'self'" + extra + calls + "; " +
		"frame-src 'self' blob: data:" + human + "; worker-src 'self' blob:; font-src 'self' data:; object-src 'none'; base-uri 'none'; " +
		"frame-ancestors 'none'; form-action 'self'"
}

// SetSecurityHeaders sets the headers every web app response carries; csp
// is empty for responses that set their own policy.
func SetSecurityHeaders(h http.Header, csp string, hsts bool) {
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Frame-Options", "DENY")
	if csp != "" {
		h.Set("Content-Security-Policy", csp)
	}
	if hsts {
		h.Set("Strict-Transport-Security", "max-age=31536000")
	}
}
