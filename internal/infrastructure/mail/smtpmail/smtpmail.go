package smtpmail

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/smtp"
	"net/textproto"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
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
	// Dial reaches the server; nil means a plain TCP dial.
	Dial func(ctx context.Context, addr string) (net.Conn, error)
}

// Mailer sends email over SMTP.
type Mailer struct {
	host, addr  string
	implicitTLS bool
	user, pass  string
	from        string
	timeout     time.Duration
	tlsConfig   *tls.Config
	dialFn      func(ctx context.Context, addr string) (net.Conn, error)

	// problem is a setting that stops every send (a remote server with no
	// TLS), once a send found it; it sticks until restart so the apps and
	// /healthz report email as not set up instead of failing quietly.
	mu      sync.Mutex
	problem error
	// lastAt and lastErr are how the last sending went (Last).
	lastAt  time.Time
	lastErr error

	sent, failed atomic.Int64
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
	if _, err := mailbox(cfg.From); err != nil {
		return nil, err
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
	return &Mailer{host: u.Hostname(), addr: net.JoinHostPort(u.Hostname(), port), implicitTLS: u.Scheme == "smtps", dialFn: cfg.Dial,
		user: u.User.Username(), pass: pass, from: cfg.From, timeout: timeout,
		tlsConfig: &tls.Config{ServerName: u.Hostname(), MinVersion: tls.VersionTLS12}}, nil
}

// Enabled is true while no send found a setting that stops every send
// (Problem).
func (m *Mailer) Enabled() bool { return m.Problem() == nil }

// Problem is the setting that stops every send, once a send found one; nil
// otherwise.
func (m *Mailer) Problem() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.problem
}

// Send delivers one message. Over the internet the connection is always
// encrypted; only a server on this computer may be reached in plain text.
func (m *Mailer) Send(ctx context.Context, mail account.Mail) error {
	ctx, endSpan := tracework.Start(ctx, "mail.send")
	defer endSpan()
	err := checkAddresses(mail)
	if err == nil {
		err = m.send(ctx, mail)
		// Whoever asked went away before it was done: that says nothing about the mail server.
		if err == nil || !errors.Is(ctx.Err(), context.Canceled) {
			m.remember(err)
		}
	}
	if err != nil {
		m.failed.Add(1)
	} else {
		m.sent.Add(1)
	}
	return err
}

// Counts are how many emails were sent and how many failed since the server
// started (for metrics and alerts).
func (m *Mailer) Counts() (sent, failed int64) { return m.sent.Load(), m.failed.Load() }

// Last is when an email was last given to the mail server, or couldn't be,
// and why not (nil when it was sent). The time is zero while the server has
// sent none since it started.
func (m *Mailer) Last() (at time.Time, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.lastAt, m.lastErr
}

func (m *Mailer) remember(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lastAt, m.lastErr = time.Now(), err
}

func checkAddresses(mail account.Mail) error {
	if _, err := mailbox(mail.To); err != nil {
		return err
	}
	if mail.ReplyTo == "" {
		return nil
	}
	_, err := mailbox(mail.ReplyTo)
	return err
}

func (m *Mailer) send(ctx context.Context, mail account.Mail) error {
	ctx, cancel := context.WithTimeout(ctx, m.timeout)
	defer cancel()
	conn, err := m.dial(ctx)
	if err != nil {
		return unavailable("connecting to the mail server failed", err)
	}
	defer conn.Close()
	c, err := m.greet(conn)
	if err != nil {
		return err
	}
	defer c.Close()
	if err := m.secure(c); err != nil {
		if errors.Is(err, ErrNoTLS) {
			m.mu.Lock()
			m.problem = err
			m.mu.Unlock()
		}
		return err
	}
	if m.user != "" {
		if err := c.Auth(smtp.PlainAuth("", m.user, m.pass, m.host)); err != nil {
			return stopped("sign-in", err)
		}
	}
	if err := m.deliver(c, mail); err != nil {
		return err
	}
	// The server has the message now: how it says goodbye changes nothing,
	// and nobody waits long for it.
	if late, _ := ctx.Deadline(); time.Until(late) > goodbye {
		_ = conn.SetDeadline(time.Now().Add(goodbye))
	}
	_ = c.Quit()
	return nil
}

// goodbye is how long a mail server that took the message may take to end.
const goodbye = time.Second

func (m *Mailer) dial(ctx context.Context) (net.Conn, error) {
	dial := m.dialFn
	if dial == nil {
		d := net.Dialer{}
		dial = func(ctx context.Context, addr string) (net.Conn, error) { return d.DialContext(ctx, "tcp", addr) }
	}
	conn, err := dial(ctx, m.addr)
	if err != nil {
		return nil, err
	}
	if dl, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(dl); err != nil {
			_ = conn.Close()
			return nil, err
		}
	}
	return conn, nil
}

// greet hears the mail server's greeting and what it offers. net/smtp keeps a
// refused EHLO to itself until the next step, where it would read as that
// step's, or as a server without TLS.
func (m *Mailer) greet(conn net.Conn) (*smtp.Client, error) {
	if m.implicitTLS {
		conn = tls.Client(conn, m.tlsConfig)
	}
	c, err := smtp.NewClient(conn, m.host)
	if _, cert := errors.AsType[*tls.CertificateVerificationError](err); cert {
		return nil, unavailable("connecting to the mail server failed", err)
	}
	if err == nil {
		err = c.Hello("localhost")
	}
	if err != nil {
		return nil, stopped("greeting", err)
	}
	return c, nil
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
	return ErrNoTLS
}

// ErrNoTLS is a mail server on another computer that offers no TLS: plain
// smtp:// works only with a server on this computer, so no email can go out
// until the setting changes.
var ErrNoTLS = &kernel.Error{Kind: kernel.KindUnavailable, Msg: "smtp: the mail server doesn't offer TLS, and only a server on this computer may be reached without it",
	Fix: "set CADENZA_SMTP_URL to smtps://…:465, or to a server that offers STARTTLS, then restart"}

func (m *Mailer) deliver(c *smtp.Client, mail account.Mail) error {
	if err := c.Mail(Address(m.from)); err != nil {
		return stopped("sender", err)
	}
	if err := c.Rcpt(Address(mail.To)); err != nil {
		return stopped("address", err)
	}
	w, err := c.Data()
	if err != nil {
		return stopped("message", err)
	}
	if _, err := w.Write(Message(m.from, mail, time.Now())); err != nil {
		w.Close()
		return stopped("message", err)
	}
	if err := w.Close(); err != nil {
		err := stopped("message", err)
		// Without an answer the server may have the whole message: sent again
		// it could arrive twice.
		if why, ok := errors.AsType[*cause](err); ok && why.reply() == nil {
			why.final = true
		}
		return err
	}
	return nil
}

// stopped says what ended a step: only a final reply is a refusal. A server
// that hangs, drops the line or defers has nothing against what it was told.
func stopped(step string, err error) error {
	var reply *textproto.Error
	switch {
	case errors.As(err, &reply) && reply.Code >= 500:
		return unavailable("the mail server refused the "+step, err)
	case errors.As(err, &reply) && reply.Code >= 400:
		return unavailable("the mail server asks to try again later ("+step+")", err)
	case noAnswer(err):
		return unavailable("the mail server didn't answer ("+step+")", err)
	}
	return unavailable("sending stopped at the "+step, err)
}

func unavailable(msg string, err error) error {
	e := kernel.Unavailable("smtp: %s", msg)
	e.Err = &cause{err: err}
	return e
}
