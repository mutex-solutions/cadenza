package smtpmail

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/textproto"
	"syscall"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Summary describes a failed Send for the server's log without the mail
// server's own words, which can repeat the recipient's address: which step
// failed, and the SMTP reply code when there was one (0 otherwise).
func Summary(err error) (reason string, code int) {
	var te *textproto.Error
	if errors.As(err, &te) {
		code = te.Code
	}
	var ke *kernel.Error
	var ne net.Error
	switch {
	case errors.As(err, &ke):
		// Our own messages name the step, never an address.
		reason = ke.Msg
	case errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()):
		reason = "smtp: timed out"
	default:
		reason = "smtp: failed"
	}
	return reason, code
}

// cause is why a step failed. Its text is ours, so it can go into a log
// whole: the mail server's reply code, or a name for what went wrong, never
// the mail server's own words.
type cause struct{ err error }

// Cause is why the step that Summary names failed, "" when err isn't a Send's.
func Cause(err error) string {
	if why, ok := errors.AsType[*cause](err); ok {
		return why.Error()
	}
	return ""
}

func (c *cause) Unwrap() error { return c.err }

func (c *cause) Error() string {
	var reply *textproto.Error
	var garbled textproto.ProtocolError
	var lookup *net.DNSError
	var slow net.Error
	var system syscall.Errno
	var signer x509.UnknownAuthorityError
	var name x509.HostnameError
	var cert x509.CertificateInvalidError
	switch {
	case errors.As(c.err, &reply):
		return fmt.Sprintf("%03d", reply.Code)
	case errors.As(c.err, &garbled):
		return "its answer isn't SMTP"
	case errors.Is(c.err, context.Canceled):
		return "canceled"
	case errors.Is(c.err, context.DeadlineExceeded), errors.As(c.err, &slow) && slow.Timeout():
		return "timed out"
	case errors.As(c.err, &lookup):
		return "its name wasn't found"
	case errors.As(c.err, &system):
		return system.Error()
	case errors.Is(c.err, io.EOF), errors.Is(c.err, io.ErrUnexpectedEOF):
		return "it hung up"
	case errors.As(c.err, &signer):
		return "its certificate is from nobody this computer trusts"
	case errors.As(c.err, &name):
		return "its certificate is for another name"
	case errors.As(c.err, &cert):
		return "its certificate can't be used now"
	case c.err != nil && ownWords[c.err.Error()]:
		return c.err.Error()
	}
	return "for another reason"
}

// ownWords are what net/smtp itself says about signing in.
var ownWords = map[string]bool{"smtp: server doesn't support AUTH": true, "unencrypted connection": true, "wrong host name": true}
