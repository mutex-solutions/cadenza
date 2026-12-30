package httpapi

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/connlimit"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// How long an import's upload keeps its place whoever else waits for one,
// scaled to its declared size (importUpload); the cap covers the largest
// import at this rate plus the grace period.
const (
	maxImport        = account.MaxImportBytes
	importGrace      = 30 * time.Second
	importMinRate    = 1 << 20 // bytes per second
	importMaxTimeout = time.Duration(maxImport/importMinRate)*time.Second + importGrace
)

// maxExportID is the longest id of an export's download.
const maxExportID = 64

func importTimeout(size int64) time.Duration {
	if size < 0 {
		size = maxImport
	}
	secs := (size + importMinRate - 1) / importMinRate
	d := importGrace + time.Duration(secs)*time.Second
	if d > importMaxTimeout {
		return importMaxTimeout
	}
	return d
}

// removeHandle takes a handle away from another account.
func (a *API) removeHandle(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	var in spec.AccountHandleInput
	if err := decode(r, &in); err != nil {
		return err
	}
	return done(w, a.d.Accounts.RemoveHandle(r.Context(), p.Owner, kernel.OwnerID(r.PathValue("id")), in.Handle))
}

// sessionUsage reports the limits only: a total would tell an agent of what is hidden from it.
func (a *API) sessionUsage(w http.ResponseWriter, _ *http.Request, p *accessdomain.Principal) error {
	l := a.d.Accounts.Limits(p.Owner)
	return ok(w, spec.SessionUsage{MaxArtifacts: l.MaxArtifacts, MaxBytes: l.MaxBytes})
}

func (a *API) usage(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	out, err := a.d.Accounts.Usage(r.Context(), p.Owner)
	u := specmap.UsageToSpec(out)
	u.Limits = specmap.LimitsToSpec(a.d.Accounts.Limits(p.Owner))
	return reply(w, u, err)
}

// accountHandlers serve modes and accounts. GuardAdmin calls are
// checked in wrap before they get here.
func (a *API) accountHandlers() map[string]handler {
	acc := func(r *http.Request) kernel.OwnerID { return kernel.OwnerID(r.PathValue("id")) }
	return map[string]handler{
		"me": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			// The first screen can follow changes from before its reads, just like a resumed stream.
			w.Header().Set(spec.HeaderAfter, fmt.Sprint(a.d.Bus.Released()))
			out, err := a.d.Signin.RequestMe(r.Context(), p)
			out.Mode = a.d.Accounts.Mode()
			me := specmap.MeToSpec(out)
			me.ServerID = a.d.ServerID
			if session := a.cookieValue(r, CookieName); session != "" && bearer(r) == "" {
				me.CSRF = csrfToken(session)
			}
			return reply(w, me, err)
		},
		"server-mode": func(w http.ResponseWriter, _ *http.Request, _ *accessdomain.Principal) error {
			return ok(w, specmap.ServerModeToSpec(a.d.Accounts.ServerMode()))
		},
		"server-mode-set": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.ServerModeInput
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := a.d.Accounts.SetMode(r.Context(), p.Owner, in.Mode)
			return reply(w, specmap.ServerModeToSpec(out), err)
		},
		"session-usage":  a.sessionUsage,
		"usage":          a.usage,
		"account-export": a.export,
		"account-export-status": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return ok(w, specmap.ExportStatusToSpec(a.d.Accounts.ExportStatus(p.Owner, r.URL.Query().Get("id"))))
		},
		"account-import": a.importAccount,
		"accounts": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			out, err := a.d.Accounts.Accounts(r.Context())
			return reply(w, specmap.AccountListToSpec(out), err)
		},
		"account-role": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.AccountRoleInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return done(w, a.d.Accounts.SetRole(r.Context(), p.Owner, acc(r), in.Role))
		},
		"account-remove": a.removeAccount,
		"account-delete": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.AccountDeleteInput
			if err := decode(r, &in); err != nil {
				return err
			}
			if err := a.d.Signin.RecentSignIn(r.Context(), p); err != nil {
				return err
			}
			if err := a.d.Accounts.DeleteSelf(r.Context(), p.Owner, in.Confirm); err != nil {
				return err
			}
			a.clearSession(w)
			return done(w, nil)
		},
		"account-suspend": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.AccountSuspendInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return done(w, a.d.Accounts.Suspend(r.Context(), p.Owner, acc(r), specmap.AccountSuspendInputFromSpec(in)))
		},
		"account-handle-remove": a.removeHandle,
		"account-quota": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.AccountQuotaInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return done(w, a.d.Accounts.SetQuota(r.Context(), p.Owner, acc(r), specmap.AccountQuotaInputFromSpec(in)))
		},
	}
}

// adminHandlers are the admin area's server-wide reads: what admins did and
// the server's status.
func (a *API) adminHandlers() map[string]handler {
	return map[string]handler{
		"admin-status": a.adminStatus,
		"admin-log": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			limit, err := queryNumber(r.URL.Query(), "limit")
			if err != nil {
				return err
			}
			out, err := a.d.Accounts.AdminLog(r.Context(), account.AdminLogQuery{Cursor: r.URL.Query().Get("cursor"), Limit: int(limit)})
			return reply(w, specmap.AdminLogToSpec(out), err)
		},
	}
}

// inviteHandlers serve invites and reports.
func (a *API) inviteHandlers() map[string]handler {
	return map[string]handler{
		"invite-link-create": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.InviteLinkInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(specmap.Result(specmap.InviteLinkOutputToSpec)(a.d.Signin.NewInviteLink(r.Context(), p.Owner, specmap.InviteLinkInputFromSpec(in))))
		},
		"invite-link-end": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, a.d.Accounts.EndInviteLink(r.Context(), p.Owner, r.PathValue("id")))
		},
		"invites": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			out, err := a.d.Accounts.Invites(r.Context())
			return reply(w, specmap.InviteListToSpec(out), err)
		},
		"invite-create": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.InviteInput
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := a.d.Accounts.Invite(r.Context(), p.Owner, specmap.InviteInputFromSpec(in))
			return reply(w, specmap.InviteOutputToSpec(out), err)
		},
		"invite-revoke": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, a.d.Accounts.RevokeInvite(r.Context(), p.Owner, r.PathValue("id")))
		},
		"invite-check": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			var in spec.InviteTokenInput
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := a.d.Accounts.CheckInvite(r.Context(), in.Token)
			return reply(w, specmap.InviteInfoToSpec(out), err)
		},
		"invite-stop": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			var in spec.InviteTokenInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return done(w, a.d.Accounts.StopInvites(r.Context(), in.Token))
		},
		"invites-stopped": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var confirmed string
			if p.Details != nil {
				confirmed = p.Details.Email
			}
			out, err := a.d.Accounts.StoppedInvites(r.Context(), confirmed)
			return reply(w, specmap.StoppedInvitesToSpec(out), err)
		},
		"invites-allow": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.AllowInvitesInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return done(w, a.d.Accounts.AllowInvites(r.Context(), p.Owner, in.Email))
		},
		"account-reports": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			out, err := a.d.Accounts.Reports(r.Context(), p.Owner)
			return reply(w, specmap.AccountReportListToSpec(out), err)
		},
		"account-report": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			out, err := a.d.Accounts.OpenReport(r.Context(), p.Owner, r.PathValue("id"))
			return reply(w, specmap.ReportViewToSpec(out), err)
		},
		"account-report-resolve": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.ReportResolveInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return done(w, a.d.Accounts.ResolveReport(r.Context(), p.Owner, r.PathValue("id"), specmap.ReportResolveInputFromSpec(in)))
		},
	}
}

func reply(w http.ResponseWriter, out any, err error) error {
	if err != nil {
		return err
	}
	return ok(w, out)
}

// export streams the caller's account as a ZIP download. An error once
// bytes are out can only cut the download short; it is logged.
func (a *API) export(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	id := r.URL.Query().Get("id")
	if len(id) > maxExportID {
		return kernel.Invalid("an export's id has at most %d characters", maxExportID)
	}
	release, err := a.d.Accounts.StartExport(p.Owner, id)
	if err != nil {
		return err
	}
	defer release()
	name := "cadenza-export-" + time.Now().UTC().Format("2006-01-02") + ".zip"
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	if err := a.d.Accounts.ExportAs(r.Context(), p.Owner, id, newPacedWriter(w)); err != nil {
		tracework.Log(r.Context(), a.d.Log).Error("export failed", "error", err, "request_id", w.Header().Get(spec.HeaderRequestID))
		// Part of the file may be out already: break the connection, so the
		// browser doesn't take what it has for the whole export.
		panic(http.ErrAbortHandler)
	}
	return nil
}

// importAccount spools the uploaded ZIP to a temporary file (a ZIP is read
// from its end) and adds it to the caller's account. The account's import
// slot is held from the first byte, so the spool counts against it too, and
// the upload may be no larger than the account can store.
func (a *API) importAccount(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	up := newImportUpload(w, r.Body, r.ContentLength)
	release, err := a.d.Accounts.StartImport(p.Owner, up)
	if err != nil {
		return err
	}
	defer release()
	limit, err := a.d.Accounts.ImportLimit(r.Context(), p.Owner)
	if err != nil {
		return err
	}
	tooLarge := fmt.Sprintf("the export is larger than this account can import (%d MB)", limit>>20)
	if r.ContentLength > limit {
		http.Error(w, tooLarge, http.StatusRequestEntityTooLarge)
		return nil
	}
	tmp, err := os.CreateTemp("", "cadenza-import-*.zip")
	if err != nil {
		return kernel.Internal(err, "temporary file")
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	n, err := io.Copy(tmp, http.MaxBytesReader(w, io.NopCloser(up), limit))
	if errors.Is(err, errGaveWay) {
		return kernel.Unavailable("the upload was slow, and the server needed its place for another import").WithFix("try again later")
	}
	if err != nil {
		if _, over := errors.AsType[*http.MaxBytesError](err); over {
			http.Error(w, tooLarge, http.StatusRequestEntityTooLarge)
			return nil
		}
		if errors.Is(err, connlimit.ErrSlow) {
			return kernel.Invalid("the connection was too slow or was lost").WithFix("try again")
		}
		return kernel.Invalid("reading the upload failed")
	}
	out, err := a.d.Accounts.Import(r.Context(), p.Owner, kernel.OwnerID(r.URL.Query().Get("account")), tmp, n)
	return reply(w, specmap.ImportOutputToSpec(out), err)
}

// removeAccount deletes another account as an admin. As irreversible as
// deleting your own, it needs a sign-in from the last 10 minutes too.
func (a *API) removeAccount(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	var in spec.AccountDeleteInput
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := a.d.Signin.RecentSignIn(r.Context(), p); err != nil {
		return err
	}
	return done(w, a.d.Accounts.DeleteMember(r.Context(), p.Owner, kernel.OwnerID(r.PathValue("id")), in.Confirm))
}
