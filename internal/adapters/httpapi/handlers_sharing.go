package httpapi

import (
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// sharingHandlers serve share hosts and the copies sent to them, and
// agents' hosts and share.
func (a *API) sharingHandlers() map[string]handler {
	sh := a.d.Sharing
	return map[string]handler{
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
		"share-wait": a.shareWait,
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
		"share-host-can": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			out, err := sh.HostCan(r.Context(), p.Owner, r.PathValue("id"))
			return respond(w)(spec.ShareHostCan(out), err)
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
		"copy-set": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.CopySetInput
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := sh.SetPage(r.Context(), p.Owner, r.PathValue("id"), specmap.CopySetInputFromSpec(in))
			return respond(w)(specmap.SentCopyToSpec(out), err)
		},
		"copy-renew": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.CopyRenewInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(specmap.Result(specmap.SentCopyToSpec)(sh.RenewPage(r.Context(), p.Owner, r.PathValue("id"), in.Link)))
		},
		"publish-tell": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.PageTellInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(specmap.Result(specmap.PageToldToSpec)(sh.TellPage(r.Context(), p.Owner, r.PathValue("id"), in.To)))
		},
		"copy-remove": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, sh.RemoveCopy(r.Context(), p.Owner, r.PathValue("id")))
		},
	}
}

// agentLinkHandlers serve what the owner sees and sets about agents making
// public links without asking.
func (a *API) agentLinkHandlers() map[string]handler {
	sh := a.d.Sharing
	return map[string]handler{
		"agent-publishing": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.AgentPublishingToSpec)(sh.AgentPublishing(r.Context(), p.Owner)))
		},
		"agent-publishing-seen": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, sh.SeenAgentPublishing(r.Context(), p.Owner))
		},
		"agent-links": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.SentCopyListToSpec)(sh.AgentLinks(r.Context(), p.Owner)))
		},
	}
}
