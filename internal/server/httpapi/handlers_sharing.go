package httpapi

import (
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/access"
	"github.com/mutex-solutions/cadenza/internal/sharing"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// sharingHandlers serve share hosts and the copies sent to them, host keys
// and the calls other servers make with them, and agents' hosts and share.
func (a *API) sharingHandlers() map[string]handler {
	sh := a.d.Sharing
	return map[string]handler{
		"hosts": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			return respond(w)(sh.AgentHosts(r.Context(), p.Owner))
		},
		"share": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			var in spec.AgentShareInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(sh.AgentShare(r.Context(), actor(p), r.PathValue("id"), in))
		},
		"share-hosts": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			return respond(w)(sh.Hosts(r.Context(), p.Owner))
		},
		"share-host-add": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			var in spec.ShareHostInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(sh.AddHost(r.Context(), p.Owner, in))
		},
		"share-host-set": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			var in spec.ShareHostSettings
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(sh.SetHost(r.Context(), p.Owner, r.PathValue("id"), in))
		},
		"share-host-remove": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			return done(w, sh.RemoveHost(r.Context(), p.Owner, r.PathValue("id")))
		},
		"artifact-copies": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			return respond(w)(sh.Copies(r.Context(), p.Owner, r.PathValue("id")))
		},
		"copy-publish": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			var in spec.PublishInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(sh.Publish(r.Context(), p.Owner, r.PathValue("id"), in))
		},
		"copy-send": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			var in spec.SendInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(sh.Send(r.Context(), p.Owner, r.PathValue("id"), in))
		},
		"copy-update": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			return respond(w)(sh.UpdateCopy(r.Context(), p.Owner, r.PathValue("id")))
		},
		"copy-sync": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			var in spec.CopySyncInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(sh.SetSync(r.Context(), p.Owner, r.PathValue("id"), in.Sync))
		},
		"copy-remove": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			return done(w, sh.RemoveCopy(r.Context(), p.Owner, r.PathValue("id")))
		},
		"host-keys": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			return respond(w)(sh.HostKeys(r.Context(), p.Owner))
		},
		"host-key-add": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			var in spec.HostKeyInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(sh.AddHostKey(r.Context(), p.Owner, in.Label))
		},
		"host-key-remove": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			return done(w, sh.RemoveHostKey(r.Context(), p.Owner, r.PathValue("id")))
		},
		"incoming-upload": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			var in spec.UploadRequest
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(sh.IncomingUpload(r.Context(), hostKeyOf(p), in.Files))
		},
		"incoming-copy": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			var in spec.IncomingCopy
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(sh.Receive(r.Context(), hostKeyOf(p), in))
		},
		"incoming-copy-update": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			var in spec.IncomingCopy
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(sh.ReceiveUpdate(r.Context(), hostKeyOf(p), r.PathValue("id"), in))
		},
		"incoming-copy-remove": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			return done(w, sh.ReceiveRemove(r.Context(), hostKeyOf(p), r.PathValue("id")))
		},
	}
}

// hostKeyOf is the host key a host-key principal authenticated with.
func hostKeyOf(p *access.Principal) *sharing.HostKey {
	return &sharing.HostKey{ID: p.HostKeyID, Owner: p.Owner}
}
