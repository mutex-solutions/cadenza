package webapp

import "net/http"

// TurnstileOrigin serves Cloudflare Turnstile's script and frame.
const TurnstileOrigin = "https://challenges.cloudflare.com"

// PageLinksHash allows only the viewer's link handler in srcdoc frames, which inherit the host policy.
const PageLinksHash = "'sha256-7oI2CxQ4w7XVsGI6AZYWkyViktLVT08zcpLxOI0w3Iw='"

// ContentSecurityPolicy is the policy the web app runs under, wherever it is
// served: inside the server or on its own origin (the cadenza-web image).
// sources are the other origins the app loads from and calls: object
// storage, and in split mode the API. turnstile allows Cloudflare
// Turnstile's script and frame, only when the server uses it. Agent
// webpages run only inside sandboxed frames. script-src has no
// 'unsafe-eval': charts run vega's expression interpreter (no generated
// code), as they must in the phone's WebView, and agent webpages get no eval
// from their own frame policy.
func ContentSecurityPolicy(sources []string, turnstile bool) string {
	extra := ""
	for _, s := range sources {
		extra += " " + s
	}
	human := ""
	if turnstile {
		human = " " + TurnstileOrigin
	}
	return "default-src 'self'; script-src 'self'" + human + " " + PageLinksHash + "; style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' data: blob:" + extra + "; media-src 'self' blob:" + extra + "; connect-src 'self'" + extra + "; " +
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
