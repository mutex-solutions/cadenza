package infrastructure

import (
	"fmt"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/mail/reportmail"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/mail/smtpmail"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
)

// NewMailer is the SMTP mailer, or nil when email is not set up.
func NewMailer(s Settings) (account.Mailer, error) {
	if s.SMTPURL == "" {
		return nil, nil
	}
	m, err := smtpmail.New(smtpmail.Config{URL: s.SMTPURL, From: s.SMTPFrom})
	if err != nil {
		return nil, fmt.Errorf("email: %w", err)
	}
	return m, nil
}

// ReportNotifier emails the owner and admins about new reports, or is nil
// when email is not set up.
func ReportNotifier(m account.Mailer, accounts *account.Service, s Settings) legal.Notifier {
	if m == nil {
		return nil
	}
	return reportmail.New(m, accounts, s.PublicURL, s.WebURL)
}
