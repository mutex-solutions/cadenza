package publicpage

// turnstileOrigin serves Cloudflare Turnstile's script and frame.
const turnstileOrigin = "https://challenges.cloudflare.com"

// humanSiteKey is the invite form's Turnstile site key, or "" when the check
// is off: not configured, or the server is in Local mode.
func (p *Pages) humanSiteKey() string {
	if p.d.Human == nil || (p.d.Accounts != nil && !p.d.Accounts.Public()) {
		return ""
	}
	return p.d.Human.SiteKey()
}
