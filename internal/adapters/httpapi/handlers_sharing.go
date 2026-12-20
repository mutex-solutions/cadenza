package httpapi

import (
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// sharingHandlers serve share hosts and the copies sent to them, and
// agents' hosts and share.
func (a *API) sharingHandlers() map[string]handler {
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
		"connection-pending": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			out, err := sh.PendingConnectionByCode(r.Context(), r.PathValue("code"))
			return respond(w)(spec.PendingConnection{Name: out.Name, From: out.From, Created: out.Created.UnixMilli(),
				Expires: out.Expires.UnixMilli()}, err)
		},
		"connection-approve": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.ConnectionCodeInput
			if err := decode(r, &in); err != nil {
				return err
			}
			name, err := sh.ApproveConnection(r.Context(), p.Owner, "", in.Code)
			return respond(w)(spec.ConnectionApproved{Name: name}, err)
		},
		"connection-deny": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			var in spec.ConnectionCodeInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return done(w, sh.DenyConnection(r.Context(), in.Code))
		},
		"hosts": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.AgentHostListToSpec)(sh.AgentHosts(r.Context(), p.Owner)))
		},
		"share": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.AgentShareInput
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := sh.AgentShare(r.Context(), actor(p), r.PathValue("id"), specmap.AgentShareInputFromSpec(in))
			return respond(w)(specmap.AgentShareOutputToSpec(out), err)
		},
		"share-host-here": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.ShareHostToSpec)(sh.PublishHere(r.Context(), p.Owner)))
		},
		"share-hosts": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.ShareHostListToSpec)(sh.Hosts(r.Context(), p.Owner)))
		},
		"share-host-add": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.ShareHostInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(specmap.Result(specmap.ShareHostToSpec)(sh.AddHost(r.Context(), p.Owner, specmap.ShareHostInputFromSpec(in))))
		},
		"share-host-set": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.ShareHostSettings
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := sh.SetHost(r.Context(), p.Owner, r.PathValue("id"), specmap.ShareHostSettingsFromSpec(in))
			return respond(w)(specmap.ShareHostToSpec(out), err)
		},
		"share-host-remove": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, sh.RemoveHost(r.Context(), p.Owner, r.PathValue("id")))
		},
		"artifact-copies": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.SentCopyListToSpec)(sh.Copies(r.Context(), p.Owner, r.PathValue("id"))))
		},
		"copy-publish": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.PublishInput
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := sh.Publish(r.Context(), p.Owner, r.PathValue("id"), specmap.PublishInputFromSpec(in))
			return respond(w)(specmap.SentCopyToSpec(out), err)
		},
		"copy-send": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.SendInput
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := sh.Send(r.Context(), p.Owner, r.PathValue("id"), specmap.SendInputFromSpec(in))
			return respond(w)(specmap.SentCopyToSpec(out), err)
		},
		"copy-update": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.SentCopyToSpec)(sh.UpdateCopy(r.Context(), p.Owner, r.PathValue("id"))))
		},
		"copy-sync": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.CopySyncInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(specmap.Result(specmap.SentCopyToSpec)(sh.SetSync(r.Context(), p.Owner, r.PathValue("id"), in.Sync)))
		},
		"copy-remove": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, sh.RemoveCopy(r.Context(), p.Owner, r.PathValue("id")))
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
