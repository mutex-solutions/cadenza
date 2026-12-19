package smtpmail

import (
	"context"
	"errors"
	"fmt"
	"net/textproto"
	"strings"
	"testing"
)

// A failure is summed up by its step and SMTP code, never the mail server's
// words, which may repeat the recipient's address.
func TestSummaryLeavesOutTheServersWords(t *testing.T) {
	refused := unavailable("the mail server refused the address", &textproto.Error{Code: 550, Msg: "5.1.1 <owner@example.com> unknown"})
	for _, c := range []struct {
		err    error
		reason string
		code   int
	}{
		{refused, "smtp: the mail server refused the address", 550},
		{fmt.Errorf("wrapped: %w", refused), "smtp: the mail server refused the address", 550},
		{context.DeadlineExceeded, "smtp: timed out", 0},
		{errors.New("dial owner@example.com: boom"), "smtp: failed", 0},
	} {
		reason, code := Summary(c.err)
		if reason != c.reason || code != c.code || strings.Contains(reason, "@") {
			t.Errorf("Summary(%v) = %q %d, want %q %d", c.err, reason, code, c.reason, c.code)
		}
	}
}
