// Package smtpmail sends Cadenza's email (invites, sign-in links) through any
// SMTP server: a provider's relay (Postmark, SES, Mailgun, Resend all offer
// one) or your own. It implements account.Mailer.
package smtpmail

import (
	"context"
	"crypto/tls"
	"net"
	"net/smtp"
	"net/url"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Config says how to reach the SMTP server.
type Config struct {
	// URL is smtp://user:password@host:587 (STARTTLS) or
	// smtps://user:password@host:465 (TLS from the start).
	URL string
	// From is the sender, e.g. "Cadenza <cadenza@example.com>".
	From string
	// Timeout bounds one send; zero means 20 seconds.
	Timeout time.Duration
}

// Mailer sends email over SMTP.
type Mailer struct {
	host, addr  string
	implicitTLS bool
	user, pass  string
	from        string
	timeout     time.Duration
	tlsConfig   *tls.Config
}

var _ account.Mailer = (*Mailer)(nil)

// New checks cfg. It does not contact the server.
func New(cfg Config) (*Mailer, error) {
	u, err := url.Parse(cfg.URL)
	if err != nil || (u.Scheme != "smtp" && u.Scheme != "smtps") || u.Hostname() == "" {
		return nil, kernel.Invalid("smtp: the address must look like smtp://user:password@host:587 or smtps://…:465")
	}
	if strings.TrimSpace(cfg.From) == "" || strings.ContainsAny(cfg.From, "\r\n") {
		return nil, kernel.Invalid("smtp: the sender (From) is required")
	}
	port := u.Port()
	if port == "" {
		port = map[string]string{"smtp": "587", "smtps": "465"}[u.Scheme]
	}
	pass, _ := u.User.Password()
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	return &Mailer{host: u.Hostname(), addr: net.JoinHostPort(u.Hostname(), port), implicitTLS: u.Scheme == "smtps",
		user: u.User.Username(), pass: pass, from: cfg.From, timeout: timeout,
		tlsConfig: &tls.Config{ServerName: u.Hostname(), MinVersion: tls.VersionTLS12}}, nil
}

// Enabled is true: a Mailer exists only when SMTP is set up.
func (m *Mailer) Enabled() bool { return true }

// Send delivers one message. Over the internet the connection is always
// encrypted; only a server on this computer may be reached in plain text.
func (m *Mailer) Send(ctx context.Context, mail account.Mail) error {
	ctx, cancel := context.WithTimeout(ctx, m.timeout)
	defer cancel()
	c, err := m.dial(ctx)
	if err != nil {
		return unavailable("connecting to the mail server failed", err)
	}
	defer c.Close()
	if err := m.secure(c); err != nil {
		return err
	}
	if m.user != "" {
		if err := c.Auth(smtp.PlainAuth("", m.user, m.pass, m.host)); err != nil {
			return unavailable("the mail server refused the sign-in", err)
		}
	}
	if err := m.deliver(c, mail); err != nil {
		return err
	}
	return c.Quit()
}

func (m *Mailer) dial(ctx context.Context) (*smtp.Client, error) {
	d := net.Dialer{}
	conn, err := d.DialContext(ctx, "tcp", m.addr)
	if err != nil {
		return nil, err
	}
	if dl, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(dl); err != nil {
			_ = conn.Close()
			return nil, err
		}
	}
	if m.implicitTLS {
		conn = tls.Client(conn, m.tlsConfig)
	}
	c, err := smtp.NewClient(conn, m.host)
	if err != nil {
		conn.Close()
	}
	return c, err
}

// secure starts TLS unless the connection has it; only a server on this
// computer may skip it.
func (m *Mailer) secure(c *smtp.Client) error {
	if m.implicitTLS {
		return nil
	}
	if ok, _ := c.Extension("STARTTLS"); ok {
		if err := c.StartTLS(m.tlsConfig); err != nil {
			return unavailable("starting TLS with the mail server failed", err)
		}
		return nil
	}
	if ip := net.ParseIP(m.host); m.host == "localhost" || (ip != nil && ip.IsLoopback()) {
		return nil
	}
	return kernel.Unavailable("the mail server doesn't offer TLS").WithFix("use smtps:// or a server that supports STARTTLS")
}

func (m *Mailer) deliver(c *smtp.Client, mail account.Mail) error {
	if err := c.Mail(Address(m.from)); err != nil {
		return unavailable("the mail server refused the sender", err)
	}
	if err := c.Rcpt(mail.To); err != nil {
		return unavailable("the mail server refused the address", err)
	}
	w, err := c.Data()
	if err != nil {
		return unavailable("sending the message failed", err)
	}
	if _, err := w.Write(Message(m.from, mail, time.Now())); err != nil {
		w.Close()
		return unavailable("sending the message failed", err)
	}
	if err := w.Close(); err != nil {
		return unavailable("the mail server refused the message", err)
	}
	return nil
}

func unavailable(msg string, err error) error {
	e := kernel.Unavailable("smtp: %s", msg)
	e.Err = err
	return e
}
