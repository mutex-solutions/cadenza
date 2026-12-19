package access

import (
	"context"
	"fmt"
	"net/url"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// SetupEmailPath is the web app's page that finishes first-run setup from an
// emailed link. Like EmailLinkPath, the token travels in the fragment.
const SetupEmailPath = "/setup/email"

// SetupByEmail reports whether first-run setup is locked to the configured
// owner address (CADENZA_OWNER_EMAIL) and proven by an emailed link.
func (s *Signin) SetupByEmail() bool { return s.d.OwnerEmail != "" }

// errNotOwnerEmail refuses an address other than the configured one without
// saying which address that is.
func errNotOwnerEmail() error {
	return kernel.Forbidden("this address can't set up this server").
		WithFix("use the email address this server's operator chose for its owner")
}

// SetupEmailLink emails the configured owner address a one-time link that
// opens first-run setup, bound to this browser for 10 minutes. Any other
// address is refused the same way, whatever the configured one is.
func (s *Signin) SetupEmailLink(ctx context.Context, c Client, email string) error {
	if !s.SetupByEmail() {
		return kernel.Forbidden("this server is set up with the setup token from its log, not by email").
			WithFix("enter the setup token on the setup page")
	}
	if err := s.noOwnerYet(ctx); err != nil {
		return err
	}
	addr, err := NormalizeEmail(email)
	if err != nil {
		return err
	}
	if !s.mailReady() {
		return kernel.Unavailable("this server can't send email").WithFix("ask the server's operator to set up email (CADENZA_SMTP_URL)")
	}
	if c.Binding == "" {
		return kernel.Invalid("this browser has no sign-in cookie").WithFix("allow cookies for this site and try again")
	}
	// Learning the configured address by guessing gains nothing: only its
	// inbox gets the link, and it can only be used in the browser that asked.
	if addr != s.d.OwnerEmail {
		return errNotOwnerEmail()
	}
	if s.tries.over("setup:"+addr, emailsPerWindow) {
		return errSlowDown()
	}
	s.tries.add("setup:" + addr)
	token, err := s.newStep(ctx, StepOwnerSetup, "", c.Binding, emailLinkData{Email: addr}, EmailLinkTTL)
	if err != nil {
		return err
	}
	// The address rides in the fragment, which never reaches a server, so
	// the page the link opens can say where future sign-in links will go.
	link := s.d.WebURL + SetupEmailPath + "#token=" + token + "&email=" + url.QueryEscape(addr)
	return s.d.Mailer.Send(ctx, Mail{To: addr, Subject: "Set up your Cadenza server", Text: setupLinkText(link, s.d.WebURL, c)})
}

func setupLinkText(link, server string, c Client) string {
	return fmt.Sprintf("Someone asked to set up the new Cadenza server at %s with this address, from %s (%s).\n\n"+
		"Open this link in the same browser to finish setting it up and become its owner. It works once, for 10 minutes:\n\n%s\n\n"+
		"If it wasn't you, ignore this email: nobody can use the link from another browser.\n",
		server, accessdomain.DeviceName(c.UserAgent), c.IP, link)
}

// TakeSetupEmail uses up a setup link's token in the browser that asked for
// it and returns the address it proved. Call it only once the rest of the
// setup request is known to be valid: the link works once.
func (s *Signin) TakeSetupEmail(ctx context.Context, c Client, token string) (string, error) {
	if !s.SetupByEmail() {
		return "", kernel.Forbidden("this server is set up with the setup token from its log, not by email")
	}
	if token == "" {
		return "", kernel.Forbidden("setting up this server needs the link emailed to its owner").
			WithFix("enter the owner's email address on the setup page and open the link it sends")
	}
	var data emailLinkData
	if _, err := s.takeStep(ctx, s.d.Store, StepOwnerSetup, token, c.Binding, &data); err != nil {
		return "", err
	}
	// The configured address may have changed since the link was sent.
	if data.Email != s.d.OwnerEmail {
		return "", errNotOwnerEmail()
	}
	return data.Email, nil
}

// OwnerEmailDiffers reports the existing owner's verified address when an
// owner exists and it is not the configured one, so the server can say the
// setting no longer applies; "" otherwise.
func (s *Signin) OwnerEmailDiffers(ctx context.Context) (string, error) {
	if !s.SetupByEmail() {
		return "", nil
	}
	o, err := s.d.Store.GetOwner(ctx)
	if kernel.Is(err, kernel.KindNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	acct, err := s.account(ctx, o.ID)
	if err != nil {
		return "", err
	}
	if acct.Email == s.d.OwnerEmail {
		return "", nil
	}
	if acct.Email == "" {
		return "(none)", nil
	}
	return acct.Email, nil
}

// noOwnerYet refuses once first-run setup is done.
func (s *Signin) noOwnerYet(ctx context.Context) error {
	_, err := s.d.Store.GetOwner(ctx)
	if err == nil {
		return OwnerAlreadySet()
	}
	if kernel.Is(err, kernel.KindNotFound) {
		return nil
	}
	return err
}
