package reportmail

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/url"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
)

// Admins lists who hears about reports and finds the account a takedown
// concerns (account.Service).
type Admins interface {
	AdminEmails(ctx context.Context) ([]string, error)
	Get(ctx context.Context, id kernel.OwnerID) (*account.Account, error)
}

// Notifier emails each admin about a new report, the account whose content
// was taken down, and the reporter and admins about a counter-notice.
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
// others, and the error has each failure, not whose address it was.
func (n *Notifier) ReportReceived(ctx context.Context, r legal.Report) error {
	return n.tellAdmins(ctx, r.ID, n.message(r))
}

// MoreReports emails every admin how many reports came since the last email,
// about public pages and about what people were sent: the page Reports lists both.
func (n *Notifier) MoreReports(ctx context.Context, more int) error {
	reports, them := fmt.Sprintf("%d more reports", more), "them"
	if more == 1 {
		reports, them = "1 more report", "it"
	}
	return n.tellAdmins(ctx, "(gathered)", account.Mail{Subject: reports + " on Cadenza",
		Text: reports + " about content on your Cadenza server arrived since the last email.\n\n" +
			"Read " + them + " and decide in Admin, Reports: " + n.web + "/admin/reports\n\n" +
			"Nothing is taken down until you decide.\n"})
}

// AccountReported emails every admin that someone reported what another
// person sent them. It says nothing about either person or the content.
func (n *Notifier) AccountReported(ctx context.Context, id string) error {
	return n.tellAdmins(ctx, id, account.Mail{Subject: "New report on Cadenza: Sent to a person",
		Text: "Someone reported what another person sent them on your Cadenza server.\n\n" +
			"Report: " + id + "\n\n" +
			"Read it and decide in Admin, Reports: " + n.web + "/admin/reports\n\n" +
			"Nothing is removed until you decide.\n"})
}

// tellAdmins sends m to every admin.
func (n *Notifier) tellAdmins(ctx context.Context, report string, m account.Mail) error {
	if n.mail == nil || !n.mail.Enabled() {
		return nil
	}
	to, err := n.admins.AdminEmails(ctx)
	if err != nil {
		return fmt.Errorf("who to tell about report %s: %w", report, err)
	}
	var errs []error
	for _, addr := range to {
		m.To = addr
		if err := n.mail.Send(ctx, m); err != nil {
			errs = append(errs, fmt.Errorf("report %s to an admin: %w", report, err))
		}
	}
	return errors.Join(errs...)
}

// TakenDown emails the account whose content was taken down: what went
// down, the reason, the date and where to send a counter-notice. It carries
// none of the reporter's words or address.
func (n *Notifier) TakenDown(ctx context.Context, r legal.Report, id kernel.OwnerID) error {
	if n.mail == nil || !n.mail.Enabled() {
		return nil
	}
	a, err := n.admins.Get(ctx, id)
	if err != nil {
		return fmt.Errorf("who to tell about the takedown for report %s: %w", r.ID, err)
	}
	if a.Email == "" {
		return nil
	}
	return n.mail.Send(ctx, n.takenDownMail(a.Email, r))
}

// takenDownMail is the takedown notice as the account reads it, in plain text
// and in HTML. Only the reported page, the reason label, the notice's date and
// the report id go in; the reporter's name, email and free text never do.
func (n *Notifier) takenDownMail(to string, r legal.Report) account.Mail {
	page := n.page(r)
	reason := reasonLabel(r.Reason)
	date := legal.DateText(r.CreatedAt)
	counter := n.web + "/report/counter?id=" + url.QueryEscape(r.ID)
	text := "An admin took down something you shared, after a report.\n\n" +
		"Taken down: " + page + "\n" +
		"Reason: " + reason + "\n" +
		"Date: " + date + "\n" +
		"Report: " + r.ID + "\n\n" +
		"Nobody can open the link while it is taken down. Your artifact itself is untouched.\n\n" +
		"If you think this is a mistake, send a counter-notice: " + counter + "\n"
	rich := "<p>An admin took down something you shared, after a report.</p>" +
		"<p>Taken down: " + html.EscapeString(page) + "<br>" +
		"Reason: " + html.EscapeString(reason) + "<br>" +
		"Date: " + html.EscapeString(date) + "<br>" +
		"Report: " + html.EscapeString(r.ID) + "</p>" +
		"<p>Nobody can open the link while it is taken down. Your artifact itself is untouched.</p>" +
		"<p>If you think this is a mistake, send a counter-notice: <a href=\"" + html.EscapeString(counter) +
		"\">" + html.EscapeString(counter) + "</a></p>"
	return account.Mail{To: to, Subject: "Your link on Cadenza was taken down", Text: text, HTML: rich}
}

// CounterLink emails the reporter the link to the counter-notice.
func (n *Notifier) CounterLink(ctx context.Context, r legal.Report, secret string) (bool, error) {
	if n.mail == nil || !n.mail.Enabled() || r.Counter == nil {
		return false, nil
	}
	err := n.mail.Send(ctx, n.counterForReporter(r, n.public+"/notice/"+secret))
	return err == nil, err
}

// CounterReceived tells every admin that a counter-notice arrived. One failed
// address doesn't stop the others.
func (n *Notifier) CounterReceived(ctx context.Context, r legal.Report) error {
	if n.mail == nil || !n.mail.Enabled() || r.Counter == nil {
		return nil
	}
	var errs []error
	to, err := n.admins.AdminEmails(ctx)
	if err != nil {
		errs = append(errs, fmt.Errorf("who to tell about the counter-notice for report %s: %w", r.ID, err))
	}
	for _, addr := range to {
		if err := n.mail.Send(ctx, n.counterForAdmin(addr, r)); err != nil {
			errs = append(errs, fmt.Errorf("counter-notice for report %s to an admin: %w", r.ID, err))
		}
	}
	return errors.Join(errs...)
}

// counterForReporter has the link to the counter-notice and nothing of its
// sender or their words, in plain text and in HTML.
func (n *Notifier) counterForReporter(r legal.Report, link string) account.Mail {
	const intro = "You reported content on Cadenza and it was taken down. The person who posted it sent a counter-notice."
	page, back := n.page(r), legal.CourtText(r.Counter.RestoreAfter)
	return account.Mail{To: r.Email, Subject: "A counter-notice answers your report on Cadenza",
		Text: intro + "\n\n" +
			"Reported: " + page + "\n" +
			"Report: " + r.ID + "\n\n" +
			"Read the counter-notice: " + link + "\n\n" +
			back + "\n",
		HTML: "<p>" + intro + "</p>" +
			"<p style=\"overflow-wrap:anywhere\">Reported: " + html.EscapeString(page) + "<br>" +
			"Report: " + html.EscapeString(r.ID) + "</p>" +
			"<p><a href=\"" + html.EscapeString(link) + "\">Read the counter-notice</a></p>" + // the address is wider than a phone
			"<p>" + back + "</p>"}
}

func (n *Notifier) counterForAdmin(to string, r legal.Report) account.Mail {
	intro := "A counter-notice arrived for content you took down."
	if r.Counter.PassedOn {
		intro += " It was passed on to the person who reported it."
	}
	return account.Mail{To: to, Subject: "Counter-notice received on Cadenza",
		Text: intro + "\n\n" +
			"Taken down: " + n.page(r) + "\n" +
			"Report: " + r.ID + "\n\n" +
			"The content can be restored on or after " + legal.DateText(r.Counter.RestoreAfter) +
			", unless the reporter went to court.\n\n" +
			"Read it and decide in Admin, Content reports: " + n.web + "/admin/reports\n"}
}

// page is the reported address as people open it.
func (n *Notifier) page(r legal.Report) string {
	return n.public + (&url.URL{Path: r.Path}).EscapedPath()
}

func (n *Notifier) message(r legal.Report) account.Mail {
	reason := reasonLabel(r.Reason)
	page := n.page(r)
	return account.Mail{Subject: "New report on Cadenza: " + reason,
		Text: "Someone reported content on your Cadenza server.\n\n" +
			"Reason: " + reason + "\n" +
			"Reported: " + page + "\n" +
			"Report: " + r.ID + "\n\n" +
			"Read it and decide in Admin, Content reports: " + n.web + "/admin/reports\n\n" +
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
