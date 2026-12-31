package smtpmail

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/textproto"
	"os"
	"strings"
	"syscall"
	"testing"
)

// A failure is summed up by its step and SMTP code, never the mail server's
// words, which may repeat the recipient's address.
func TestSummaryLeavesOutTheServersWords(t *testing.T) {
	refused := unavailable("the mail server refused the address", &textproto.Error{Code: 550, Msg: "5.1.1 <owner@example.com> unknown"})
	if got := refused.Error(); got != "smtp: the mail server refused the address: 550" {
		t.Errorf("the error itself says %q", got)
	}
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

// Whoever repairs it reads in the error itself why a step failed.
func TestAFailedSendingNamesItsCause(t *testing.T) {
	for want, err := range map[string]error{
		"554":                               &textproto.Error{Code: 554, Msg: "made-up words"},
		"its answer isn't SMTP":             textproto.ProtocolError("short response: made-up words"),
		"timed out":                         &net.OpError{Op: "read", Err: os.ErrDeadlineExceeded},
		"canceled":                          context.Canceled,
		"its name wasn't found":             &net.OpError{Op: "dial", Err: &net.DNSError{Err: "no such host", Name: "made-up.example.com"}},
		syscall.ECONNREFUSED.Error():        &net.OpError{Op: "dial", Err: os.NewSyscallError("connect", syscall.ECONNREFUSED)},
		"it hung up":                        io.EOF,
		"smtp: server doesn't support AUTH": errors.New("smtp: server doesn't support AUTH"),
		"its certificate is for another name": &tls.CertificateVerificationError{
			Err: x509.HostnameError{Certificate: &x509.Certificate{DNSNames: []string{"made-up.example.com"}}, Host: "mail.example.com"}},
		"its certificate is from nobody this computer trusts": &tls.CertificateVerificationError{Err: x509.UnknownAuthorityError{}},
		"its certificate can't be used now":                   x509.CertificateInvalidError{Reason: x509.Expired, Detail: "made-up"},
		"for another reason":                                  errors.New("made-up words about owner@example.com"),
	} {
		got := unavailable("the step", err)
		if got.Error() != "smtp: the step: "+want || !errors.Is(got, err) && want != "its certificate is for another name" {
			t.Errorf("%v reads %q, want %q", err, got, want)
		}
	}
}
