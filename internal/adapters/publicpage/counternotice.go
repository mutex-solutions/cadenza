package publicpage

import (
	"net/http"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
)

// counterNotice shows the reporter the counter-notice their emailed link opens.
// Opening it changes nothing. The sender's name, email, postal address and
// signature are shown only when the form they filled in said so.
func (p *Pages) counterNotice(w http.ResponseWriter, r *http.Request) {
	rep, err := p.d.Legal.CounterNotice(r.Context(), r.PathValue("token"))
	if kernel.HasReason(err, kernel.ReasonExpired) {
		p.render(w, http.StatusGone, view{Title: "This link is no longer active", NoReferrer: true, Message: "The counter-notice can't be read here any more."})
		return
	}
	if err != nil {
		p.fail(w, err)
		return
	}
	c := rep.Counter
	v := view{Title: "A counter-notice answers your report", NoReferrer: true, Meta: "Report: " + rep.ID,
		Message: "You reported content on Cadenza and it was taken down. The person who posted it sent a counter-notice."}
	if rep.Status == legal.ReportCountered {
		v.Message += " " + legal.CourtText(c.RestoreAfter)
	}
	if c.SenderShown {
		v.Quote = append(v.Quote, "Name: "+c.Name, "Email: "+c.Email, "Postal address: "+c.Address)
	}
	for line := range strings.Lines(c.Details) {
		if line = strings.TrimSpace(line); line != "" {
			v.Quote = append(v.Quote, line)
		}
	}
	// Both statements of the form (CounterPage.tsx): no notice is stored without them.
	v.Quote = append(v.Quote, "Under penalty of perjury, I believe in good faith the content was removed by mistake or because it was misidentified.",
		"I consent to the jurisdiction named in the takedown policy and will accept service of process from the person who reported it.")
	if c.SenderShown {
		v.Quote = append(v.Quote, "Signature: "+c.Signature)
	}
	p.render(w, http.StatusOK, v)
}
