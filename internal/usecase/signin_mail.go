package usecase

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// signinMail sends sign-in emails through the account context's mailer.
type signinMail struct{ m account.Mailer }

func (s signinMail) Configured() bool { return s.m != nil && s.m.Enabled() }

func (s signinMail) Send(ctx context.Context, m access.Mail) error {
	if !s.Configured() {
		return kernel.Unavailable("email is not set up").WithFix("set CADENZA_SMTP_URL and CADENZA_SMTP_FROM")
	}
	return s.m.Send(ctx, account.Mail{To: m.To, Subject: m.Subject, Text: m.Text})
}
