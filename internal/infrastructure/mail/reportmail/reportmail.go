package reportmail

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
)

// Admins lists who hears about reports (account.Service).
type Admins interface {
	AdminEmails(ctx context.Context) ([]string, error)
}

// Notifier emails each admin about a new report.
type Notifier struct {
	mail   account.Mailer
	admins Admins
	// public is where reported pages are served (/p/…); web is where the
	// web app's Settings are.
	public, web string
}

// New returns the notifier. publicURL serves the reported pages, webURL the
// web app (publicURL when empty).
func New(m account.Mailer, admins Admins, publicURL, webURL string) *Notifier {
	if webURL == "" {
		webURL = publicURL
	}
	return &Notifier{mail: m, admins: admins, public: strings.TrimRight(publicURL, "/"), web: strings.TrimRight(webURL, "/")}
}

// ReportReceived emails every admin; one failed address doesn't stop the
// others, and the error names each failure.
func (n *Notifier) ReportReceived(ctx context.Context, r legal.Report) error {
	if n.mail == nil || !n.mail.Enabled() {
		return nil
	}
	to, err := n.admins.AdminEmails(ctx)
	if err != nil {
		return fmt.Errorf("who to tell about report %s: %w", r.ID, err)
	}
	var errs []error
	for _, addr := range to {
		if err := n.mail.Send(ctx, n.message(addr, r)); err != nil {
			errs = append(errs, fmt.Errorf("report %s to %s: %w", r.ID, addr, err))
		}
	}
	return errors.Join(errs...)
}

func (n *Notifier) message(to string, r legal.Report) account.Mail {
	reason := reasonLabel(r.Reason)
	page := n.public + (&url.URL{Path: r.Path}).EscapedPath()
	return account.Mail{To: to, Subject: "New report on Cadenza: " + reason,
		Text: "Someone reported content on your Cadenza server.\n\n" +
			"Reason: " + reason + "\n" +
			"Reported: " + page + "\n" +
			"Report: " + r.ID + "\n\n" +
			"Read it and decide in Settings, Reports: " + n.web + "/settings/reports\n\n" +
			"Nothing is taken down until you decide.\n"}
}

// reasonLabel names a reason. Reasons are checked when the report arrives;
// anything else reads as "Something else" rather than echoing it.
func reasonLabel(reason string) string {
	switch reason {
	case legal.ReasonCopyright:
		return "Copyright (takedown notice)"
	case legal.ReasonMalware:
		return "Malware"
	case legal.ReasonPhishing:
		return "Phishing"
	case legal.ReasonIllegal:
		return "Illegal content"
	case legal.ReasonHarassment:
		return "Harassment"
	}
	return "Something else"
}
