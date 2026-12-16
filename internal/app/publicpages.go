package app

import (
	"net/http"
	"net/url"

	"github.com/mutex-solutions/cadenza/internal/adapters"
	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/adapters/publicpage"
)

// handlePublicPages serves the pages people read without the app: public
// copies at /p/, copies sent to a person at /s/, and share invite links.
func (s *Server) handlePublicPages(mux *http.ServeMux, svc adapters.Services) {
	origins := s.cfg.storageOrigins()
	if u, err := url.Parse(s.cfg.PublicURL); err == nil && u.Host != "" {
		origins = append(origins, u.Scheme+"://"+u.Host) // files on disk are served here
	}
	pages := publicpage.New(publicpage.Deps{Sharing: svc.Sharing, Access: svc.Access, Log: s.log, FileOrigins: origins,
		Cookie: httpapi.CookieName, SecureCookies: s.cfg.Secure()})
	for _, prefix := range []string{"/p/", "/s/", "/invites/"} {
		mux.Handle(prefix, pages)
	}
}

// storageOrigins are object storage's origins, which the apps load files
// from: the endpoint, and its subdomains for virtual-host style buckets.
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
	return nil
}
