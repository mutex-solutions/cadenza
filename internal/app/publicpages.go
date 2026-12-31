package app

import (
	"net/http"
	"net/url"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/adapters"
	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/adapters/publicpage"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/blob/s3"
)

// handlePublicPages serves the pages people read without the app: public
// copies at /p/, copies sent to a person at /s/, links to an artifact at /l/, share invite links and
// account invites.
func (s *Server) handlePublicPages(mux *http.ServeMux, svc adapters.Services) {
	origins := s.cfg.storageOrigins()
	if u, err := url.Parse(s.cfg.PublicURL); err == nil && u.Host != "" {
		origins = append(origins, u.Scheme+"://"+u.Host) // files on disk are served here
	}
	pages := publicpage.New(publicpage.Deps{Sharing: svc.Sharing, Access: svc.Access, Accounts: svc.Accounts,
		Signin: svc.Signin, Legal: svc.Legal, Log: s.log, LastChange: s.bus.Released, FileOrigins: origins, Cookie: httpapi.CookieName,
		SigninCookie: httpapi.BindingCookieName, SecureCookies: s.cfg.Secure(), PublicURL: s.cfg.PublicURL,
		AppURL: s.cfg.webAppURL(), Human: svc.Human, GetApp: s.cfg.GetApp,
		ClientIP: func(r *http.Request) string { return httpapi.ClientIP(r, s.cfg.TrustedProxies) }})
	for _, prefix := range []string{"/p/", "/s/", "/l/", "/invites/", "/invite/", "/notice/"} {
		mux.Handle(prefix, pages)
	}
}

// webAppURL is where people open the web app: its own address when it is
// served apart from the API, else the API's.
func (c Config) webAppURL() string {
	if c.Hosted.WebURL != "" {
		return c.Hosted.WebURL
	}
	return c.PublicURL
}

// pageOrigins are where this server's pages are: at its public address, and in
// its web app.
func (c Config) pageOrigins() []string {
	var out []string
	for _, a := range []string{c.PublicURL, c.webAppURL()} {
		if u, err := url.Parse(a); err == nil && u.Host != "" && !slices.Contains(out, u.Scheme+"://"+u.Host) {
			out = append(out, u.Scheme+"://"+u.Host)
		}
	}
	return out
}

// storageOrigins are object storage's origins, which the apps load files
// from: the endpoint, and its subdomains for virtual-host style buckets, or
// the bucket's own on AWS when no endpoint is set.
func (c Config) storageOrigins() []string {
	for _, e := range []string{c.S3.PublicEndpoint, c.S3.Endpoint} {
		if u, err := url.Parse(e); err == nil && u.Host != "" {
			out := []string{u.Scheme + "://" + u.Host}
			if c.S3.Bucket != "" {
				out = append(out, u.Scheme+"://*."+u.Host)
			}
			return out
		}
	}
	if c.S3.Bucket != "" {
		if o, err := s3.AWSOrigin(c.S3.Region, c.S3.Bucket); err == nil {
			return []string{o}
		}
	}
	return nil
}
