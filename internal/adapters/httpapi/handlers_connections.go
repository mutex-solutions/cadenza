package httpapi

import (
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// connectionHandlers connect this server to a Public source by code, on
// both sides, so no key is ever pasted.
func (a *API) connectionHandlers() map[string]handler {
	sh := a.d.Sharing
	return map[string]handler{
		"connection-start": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.ConnectionStartInput
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := sh.StartConnection(r.Context(), p.Owner, in.URL, a.serverName())
			return respond(w)(connStartToSpec(out), err)
		},
		"connection-status": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			out, err := sh.ConnectionStatus(r.Context(), p.Owner, r.PathValue("id"))
			return respond(w)(connStartToSpec(out), err)
		},
		"connection-request": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			var in spec.ConnectionRequestInput
			if err := decode(r, &in); err != nil {
				return err
			}
			local := a.d.Accounts != nil && !a.d.Accounts.Public()
			out, err := sh.RequestConnection(r.Context(), in.Name, clientIP(r, a.d.TrustedProxies), local)
			if err != nil {
				return err
			}
			return writeJSON(w, http.StatusCreated, spec.ConnectionRequest{ID: out.ID, Code: out.Code, Secret: out.Secret,
				Expires: out.Expires.UnixMilli(), ConfirmURL: out.ConfirmURL})
		},
		"connection-poll": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			var in spec.ConnectionPollInput
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := sh.PollConnection(r.Context(), r.PathValue("id"), in.Secret)
			return respond(w)(spec.ConnectionPoll{Status: out.Status, Token: out.Token, Account: out.Account}, err)
		},
		"connection-pending": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			if err := a.limitConnCodes(r, p); err != nil {
				return err
			}
			out, err := sh.PendingConnectionByCode(r.Context(), r.PathValue("code"))
			a.connCodeResult(r, p, err)
			return respond(w)(spec.PendingConnection{Name: out.Name, From: out.From, Created: out.Created.UnixMilli(),
				Expires: out.Expires.UnixMilli()}, err)
		},
		"connection-approve": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.ConnectionCodeInput
			if err := decode(r, &in); err != nil {
				return err
			}
			if err := a.limitConnCodes(r, p); err != nil {
				return err
			}
			name, err := sh.ApproveConnection(r.Context(), p.Owner, "", in.Code)
			a.connCodeResult(r, p, err)
			return respond(w)(spec.ConnectionApproved{Name: name}, err)
		},
		"connection-deny": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.ConnectionCodeInput
			if err := decode(r, &in); err != nil {
				return err
			}
			if err := a.limitConnCodes(r, p); err != nil {
				return err
			}
			err := sh.DenyConnection(r.Context(), in.Code)
			a.connCodeResult(r, p, err)
			return done(w, err)
		},
	}
}

// syncHandlers keep the settings phones and browsers sync through this
// source.
func (a *API) syncHandlers() map[string]handler {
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
	}
}

func connStartToSpec(o sharing.StartConnectionOutput) spec.ConnectionStart {
	return spec.ConnectionStart{ID: o.ID, Code: o.Code, ConfirmURL: o.ConfirmURL, Expires: o.Expires.UnixMilli(), Status: o.Status, HostID: o.HostID}
}

// serverName is how this server introduces itself when it connects to a
// source: its computer's name.
func (a *API) serverName() string {
	if a.d.ServerName != "" {
		return a.d.ServerName
	}
	return "A Cadenza server"
}

func syncedToSpec(d account.SyncedDoc) spec.SyncedSettings {
	out := spec.SyncedSettings{Settings: make(map[string]spec.SyncedSetting, len(d))}
	for k, v := range d {
		out.Settings[k] = spec.SyncedSetting(v)
	}
	return out
}

// limitConnCodes caps wrong connection codes per address and per account:
// codes are short, so guessing one must stay hopeless. Each code is counted
// before it is checked; connCodeResult gives back the ones that matched.
func (a *API) limitConnCodes(r *http.Request, p *accessdomain.Principal) error {
	if err := a.takeCode(r); err != nil {
		return err
	}
	if err := a.limiter.check(connCodeKey(p), codesPerMinute); err != nil {
		a.codeTried(r, false)
		return err
	}
	return nil
}

// connCodeResult keeps a code that matched nothing counted.
func (a *API) connCodeResult(r *http.Request, p *accessdomain.Principal, err error) {
	wrong := kernel.Is(err, kernel.KindNotFound)
	a.codeTried(r, wrong)
	if !wrong {
		a.limiter.refund(connCodeKey(p))
	}
}

func connCodeKey(p *accessdomain.Principal) string { return "conn-codes#" + string(p.Owner) }
