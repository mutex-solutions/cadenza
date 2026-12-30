package access

import (
	"encoding/json"
	"net/url"
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Settings are a server's sign-in choices. The zero value is
// not valid; DefaultSettings is what a server starts with.
type Settings struct {
	HomePassword bool        `json:"home_password,omitempty"`
	Passkey      bool        `json:"passkey"`
	EmailLink    bool        `json:"email_link"`
	Password     bool        `json:"password"`
	SSO          SSOSettings `json:"sso"`
}

// SSOSettings are company SSO's settings.
type SSOSettings struct {
	On         bool     `json:"on"`
	Name       string   `json:"name"`
	Issuer     string   `json:"issuer"`
	ClientID   string   `json:"client_id"`
	Secret     string   `json:"client_secret"`
	Domains    []string `json:"domains"`
	Group      string   `json:"group"`
	AdminGroup string   `json:"admin_group"`
	Only       bool     `json:"only"`
}

// DefaultSettings are the sign-in settings of a new server: passkeys and
// the email link on, password and SSO off.
func DefaultSettings() Settings {
	return Settings{Passkey: true, EmailLink: true}
}

// Allows reports whether a method may be used to sign in. With SSO only,
// everything else is off except for the owner's own recovery.
func (s Settings) Allows(method string, role AccountRole) bool {
	if s.SSO.Only && s.SSO.On && method != MethodSSO {
		return role == AccountOwner
	}
	switch method {
	case MethodPasskey:
		return s.Passkey
	case MethodEmail:
		return s.EmailLink
	case MethodSSO:
		return s.SSO.On
	}
	return true
}

// googleIssuer is Google's issuer. In its tokens Google also writes it
// without https://.
const googleIssuer = "https://accounts.google.com"

// checkJoin refuses somebody who is not one of those who may join. With
// Google the company the account belongs to decides, not the email's domain:
// a private Google account can have any address.
func (s SSOSettings) checkJoin(c *SSOClaims) error {
	switch {
	case len(s.Domains) == 0:
	case s.Issuer == googleIssuer:
		if c.HostedDomain == "" || !slices.Contains(s.Domains, strings.ToLower(c.HostedDomain)) {
			return errNotCompany(c.HostedDomain)
		}
	default:
		if !c.EmailVerified || c.Email == "" {
			return errNoVerifiedEmail()
		}
		_, domain, ok := strings.Cut(strings.ToLower(c.Email), "@")
		if !ok || !slices.Contains(s.Domains, domain) {
			return errMayNotJoin()
		}
	}
	if s.Group != "" && !slices.Contains(c.Groups, s.Group) {
		return errMayNotJoin()
	}
	return nil
}

// RoleFor is the role the provider's groups give, re-read at every sign-in.
// The owner stays owner; without an admin group, roles are left alone. An
// admin the server's own admin made stays admin; one the provider made is
// confirmed by its group and dropped when it leaves it. The second result
// reports whether the role is the provider's.
func (s SSOSettings) RoleFor(current AccountRole, fromSSO bool, groups []string) (AccountRole, bool) {
	if current == AccountOwner {
		return current, false
	}
	if current == AccountAdmin && !fromSSO {
		return current, false
	}
	if s.AdminGroup == "" {
		return current, fromSSO
	}
	if slices.Contains(groups, s.AdminGroup) {
		return AccountAdmin, true
	}
	return AccountMember, false
}

// Apply returns the settings with an admin's changes, checked. An empty
// client secret keeps the stored one while the issuer stays. allowHTTP
// accepts an http issuer, for a provider on the same machine while trying
// things out.
func (s Settings) Apply(in SigninSettings, allowHTTP bool) (Settings, error) {
	next := Settings{HomePassword: s.HomePassword, Passkey: in.Passkey, EmailLink: in.EmailLink, Password: in.Password, SSO: s.SSO}
	if in.SSO != nil {
		sso, err := s.SSO.apply(*in.SSO, allowHTTP)
		if err != nil {
			return s, err
		}
		next.SSO = sso
	}
	if !next.Passkey && !next.EmailLink && !next.SSO.On {
		return s, kernel.Invalid("at least one way to sign in must stay on").WithFix("keep passkeys, the email link or SSO on")
	}
	return next, nil
}

// with is s with c's changes, for Apply to check.
func (s Settings) with(c SigninSettingsChange) SigninSettings {
	keep := func(change *bool, now bool) bool {
		if change != nil {
			return *change
		}
		return now
	}
	return SigninSettings{Passkey: keep(c.Passkey, s.Passkey), EmailLink: keep(c.EmailLink, s.EmailLink),
		Password: keep(c.Password, s.Password), SSO: c.SSO}
}

// secretFor is the client secret to use with issuer: the one given, or the
// stored one while the issuer stays. The secret goes to the issuer's token
// endpoint, so a stored one is never used with another issuer.
func (s SSOSettings) secretFor(issuer, given string) (string, error) {
	if given != "" || s.Secret == "" {
		return given, nil
	}
	if issuer != s.Issuer {
		return "", kernel.Invalid("another issuer needs its own client secret").WithFix("paste the client secret from the new provider, then save again")
	}
	return s.Secret, nil
}

func (s SSOSettings) apply(in SSOSettingsView, allowHTTP bool) (SSOSettings, error) {
	next := SSOSettings{On: in.On, Name: strings.TrimSpace(in.Name), Issuer: strings.TrimRight(strings.TrimSpace(in.Issuer), "/"),
		ClientID: strings.TrimSpace(in.ClientID), Group: strings.TrimSpace(in.Group),
		AdminGroup: strings.TrimSpace(in.AdminGroup), Only: in.Only && in.On}
	var secretErr error
	next.Secret, secretErr = s.secretFor(next.Issuer, in.ClientSecret)
	for _, d := range in.Domains {
		if d = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(d), "@")); d != "" {
			next.Domains = append(next.Domains, d)
		}
	}
	if next.Name == "" {
		next.Name = "company SSO"
	}
	if !next.On {
		return next, nil
	}
	if u, err := url.Parse(next.Issuer); err != nil || u.Host == "" || (u.Scheme != "https" && (!allowHTTP || u.Scheme != "http")) {
		return s, kernel.Invalid("the issuer must be an https address").WithFix("copy the issuer URL from your provider, e.g. https://id.example.com/realms/acme")
	}
	if secretErr != nil {
		return s, secretErr
	}
	if next.ClientID == "" || next.Secret == "" {
		return s, kernel.Invalid("SSO needs a client ID and secret").WithFix("create a client for Cadenza at your provider and paste both")
	}
	return next, nil
}

// View is the settings as an admin sees them: never the client secret.
func (s Settings) View(mailReady bool, redirectURI string) SigninSettings {
	sso := SSOSettingsView{On: s.SSO.On, Name: s.SSO.Name, Issuer: s.SSO.Issuer, ClientID: s.SSO.ClientID,
		Domains: s.SSO.Domains, Group: s.SSO.Group, AdminGroup: s.SSO.AdminGroup, Only: s.SSO.Only}
	return SigninSettings{Passkey: s.Passkey, EmailLink: s.EmailLink, Password: s.Password, SSO: &sso,
		MailReady: mailReady, RedirectURI: redirectURI}
}

// Methods is what the sign-in page offers.
func (s Settings) Methods(mailReady bool) SigninMethods {
	m := SigninMethods{Passkey: s.Passkey, EmailLink: s.EmailLink && mailReady, Password: s.Password}
	m.EmailCode = m.EmailLink
	if s.SSO.On {
		m.SSO = &SSOButton{Name: s.SSO.Name}
		m.SSOOnly = s.SSO.Only
	}
	if m.SSOOnly {
		m.Passkey, m.EmailLink, m.EmailCode, m.Password = false, false, false, false
	}
	return m
}

func jsonBytes(s Settings) ([]byte, error) {
	raw, err := json.Marshal(s)
	if err != nil {
		return nil, kernel.Internal(err, "encode sign-in settings")
	}
	return raw, nil
}
