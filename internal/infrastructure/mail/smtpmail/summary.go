package smtpmail

import (
	"context"
	"errors"
	"net"
	"net/textproto"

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
