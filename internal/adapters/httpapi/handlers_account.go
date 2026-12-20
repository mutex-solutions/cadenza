package httpapi

import (
	"errors"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// maxImport is the largest export an import takes. Import bodies get a
// bounded read time scaled to their declared size instead of the server's
// one-minute ReadTimeout; the cap covers the largest import at the minimum
// rate plus the grace period.
const (
	maxImport        = 4 << 30
	importGrace      = 30 * time.Second
	importMinRate    = 1 << 20 // bytes per second
	importMaxTimeout = time.Duration(maxImport/importMinRate)*time.Second + importGrace
)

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

// accountHandlers serve modes and accounts (ADR-0011). GuardAdmin calls are
// checked in wrap before they get here.
func (a *API) accountHandlers() map[string]handler {
	acc := func(r *http.Request) kernel.OwnerID { return kernel.OwnerID(r.PathValue("id")) }
	return map[string]handler{
		"synced-settings": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			out, err := a.d.Accounts.Synced(r.Context(), p.Owner, r.PathValue("category"))
			return respond(w)(syncedToSpec(out), err)
		},
		"synced-settings-merge": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.SyncedSettings
			if err := decode(r, &in); err != nil {
				return err
			}
			doc := account.SyncedDoc{}
			for k, v := range in.Settings {
				doc[k] = account.SyncedValue(v)
			}
			out, err := a.d.Accounts.MergeSynced(r.Context(), p.Owner, r.PathValue("category"), doc)
			return respond(w)(syncedToSpec(out), err)
		},
		"synced-settings-clear": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, a.d.Accounts.ClearSynced(r.Context(), p.Owner))
		},
		"me": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			out, err := a.d.Accounts.Me(r.Context(), p.Owner)
			me := specmap.MeToSpec(out)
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
		"usage": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			out, err := a.d.Accounts.Usage(r.Context(), p.Owner)
			return reply(w, specmap.UsageToSpec(out), err)
		},
		"account-export": a.export,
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
			out, err := a.d.Accounts.AdminLog(r.Context())
			return reply(w, specmap.AdminLogToSpec(out), err)
		},
	}
}

// inviteHandlers serve invites and reports.
func (a *API) inviteHandlers() map[string]handler {
	return map[string]handler{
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
		"account-reports": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			out, err := a.d.Accounts.Reports(r.Context())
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

// reply writes out, or the error.
func reply(w http.ResponseWriter, out any, err error) error {
	if err != nil {
		return err
	}
	return ok(w, out)
}

// export streams the caller's account as a ZIP download. An error once
// bytes are out can only cut the download short; it is logged.
func (a *API) export(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	name := "cadenza-export-" + time.Now().UTC().Format("2006-01-02") + ".zip"
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	if err := a.d.Accounts.Export(r.Context(), p.Owner, w); err != nil {
		a.d.Log.Error("export failed", "error", err, "request_id", w.Header().Get(spec.HeaderRequestID))
	}
	return nil
}

// extendUploadDeadline gives an import body time to arrive, scaled to its
// declared size. Test recorders can't set deadlines.
func extendUploadDeadline(w http.ResponseWriter, size int64) error {
	err := http.NewResponseController(w).SetReadDeadline(time.Now().Add(importTimeout(size)))
	if errors.Is(err, http.ErrNotSupported) {
		return nil
	}
	return err
}

// importAccount spools the uploaded ZIP to a temporary file (a ZIP is read
// from its end) and adds it to the caller's account.
func (a *API) importAccount(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	if r.ContentLength > maxImport {
		http.Error(w, "the export is larger than 4 GB", http.StatusRequestEntityTooLarge)
		return nil
	}
	tmp, err := os.CreateTemp("", "cadenza-import-*.zip")
	if err != nil {
		return kernel.Internal(err, "temporary file")
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if err := extendUploadDeadline(w, r.ContentLength); err != nil {
		return kernel.Internal(err, "extend the upload deadline")
	}
	n, err := io.Copy(tmp, http.MaxBytesReader(w, r.Body, maxImport))
	if err != nil {
		return kernel.Invalid("reading the upload failed, or it is larger than 4 GB")
	}
	out, err := a.d.Accounts.Import(r.Context(), p.Owner, kernel.OwnerID(r.URL.Query().Get("account")), tmp, n)
	return reply(w, specmap.ImportOutputToSpec(out), err)
}

// removeAccount deletes another account as an admin. As irreversible as
// deleting your own, it needs a sign-in from the last 10 minutes too
// (review of #207).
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

func syncedToSpec(d account.SyncedDoc) spec.SyncedSettings {
	out := spec.SyncedSettings{Settings: make(map[string]spec.SyncedSetting, len(d))}
	for k, v := range d {
		out.Settings[k] = spec.SyncedSetting(v)
	}
	return out
}
