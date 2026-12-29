package app

import "github.com/mutex-solutions/cadenza/internal/pkg/onesite"

// warnAboutTwoNames logs that the web app's address and the server's are not
// one site. Browsers then keep the session cookie from the web app's calls,
// so nobody can sign in there: in any browser, or in Safari and on iPhones.
func (s *Server) warnAboutTwoNames() {
	web, api := hostOf(s.cfg.Hosted.WebURL), hostOf(s.cfg.PublicURL)
	switch {
	case !onesite.Same(web, api):
		s.log.Warn("nobody can sign in to the web app: it is on another domain than the server, and browsers don't send the sign-in there; "+
			"put both under one parent domain, such as cadenza.example.com and cadenza-api.example.com, or leave CADENZA_WEB_URL unset",
			"web_url", s.cfg.Hosted.WebURL, "public_url", s.cfg.PublicURL)
	case !onesite.SameInSafari(web, api):
		s.log.Warn("nobody can sign in to the web app with Safari or on an iPhone: they keep no sign-in between two home names, such as .lan, .local, .internal or .localhost; "+
			"use one name with two ports for both, or leave CADENZA_WEB_URL unset and don't run a separate web image",
			"web_url", s.cfg.Hosted.WebURL, "public_url", s.cfg.PublicURL)
	}
}
