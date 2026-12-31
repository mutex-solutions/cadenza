package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Checks are the health checks admin-status shows.
type Checks interface {
	// Storage is nil while the file storage works.
	Storage(ctx context.Context) error
	// Mail is when the last email was sent, or failed with err; a zero time
	// when there was none since the server started.
	Mail() (at time.Time, err error)
}

// SetChecks gives admin-status the server's health checks. Call it before serving.
func (a *API) SetChecks(c Checks) { a.checks = c }

// adminStatus is the server's health and settings for its admins: whether
// email, file storage, push and Turnstile are set up and working, with the
// mode, sign-up and default quotas. It names no secret and no address.
func (a *API) adminStatus(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
	ctx := r.Context()
	out := spec.ServerStatus{Version: a.d.Version, Mode: a.d.Mode, Signup: specmap.Signup(a.d.Signin.Signup()),
		Push: spec.Check{Configured: true, OK: true, Detail: "browsers only"}}
	if a.d.Accounts != nil {
		out.Mode = a.d.Accounts.Mode()
		fair := a.d.Accounts.FairUse()
		out.FairUse = &fair
		q := a.d.Accounts.DefaultQuota()
		out.Quotas = spec.AccountQuotaInput{MaxArtifacts: q.MaxArtifacts, MaxBytes: q.MaxBytes}
	}
	out.WebSources = a.webSources(out.Mode)
	if a.d.PushApps {
		out.Push.Detail = "browsers and phone apps"
	}
	out.Email = a.emailStatus()
	out.Storage = spec.Check{Configured: true, OK: true, Detail: a.d.StorageKind}
	if a.checks != nil {
		if err := a.checks.Storage(ctx); err != nil {
			out.Storage.OK, out.Storage.Detail = false, a.d.StorageKind+": failing, the server log says why"
			tracework.Log(r.Context(), a.d.Log).Warn("admin status: storage check failed", "error", err)
		}
	}
	on := a.humanSiteKey() != ""
	out.Turnstile = spec.Check{Configured: on, OK: on}
	if !on {
		out.Turnstile.Detail = "off: public forms are not checked for bots"
	}
	return ok(w, out)
}

// emailStatus is how the last sending went, also when it found that no email
// can be sent. Before the first one, only that email is set up is known.
func (a *API) emailStatus() spec.Check {
	if a.checks != nil {
		if at, err := a.checks.Mail(); err != nil {
			return spec.Check{Configured: true, Detail: err.Error(), At: kernel.Millis(at)}
		} else if !at.IsZero() {
			return spec.Check{Configured: true, OK: true, At: kernel.Millis(at)}
		}
	}
	if !a.d.Signin.MailReady() {
		return spec.Check{Detail: "not set up: sign-in links, codes and invites can't be sent"}
	}
	return spec.Check{Configured: true, OK: true, Detail: "nothing sent since the server started"}
}
