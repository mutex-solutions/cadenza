package httpapi

import (
	"net/http"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// hostKeyHandlers serve the keys other servers publish here with, and the
// calls those servers make with them.
func (a *API) hostKeyHandlers() map[string]handler {
	sh := a.d.Sharing
	return map[string]handler{
		"host-keys": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.HostKeyListToSpec)(sh.HostKeys(r.Context(), p.Owner)))
		},
		"host-key-add": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.HostKeyInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(specmap.Result(specmap.HostKeyOutputToSpec)(sh.AddHostKey(r.Context(), p.Owner, in.Label)))
		},
		"host-key-set": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.HostKeyInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(specmap.Result(specmap.HostKeyToSpec)(sh.RenameHostKey(r.Context(), p.Owner, r.PathValue("id"), in.Label)))
		},
		"host-key-remove": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, sh.RemoveHostKey(r.Context(), p.Owner, r.PathValue("id")))
		},
		"incoming-upload": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.UploadRequest
			if err := decodeSent(r, &in); err != nil {
				return err
			}
			return respond(w)(specmap.Result(specmap.IncomingUploadToSpec)(sh.IncomingUpload(r.Context(), hostKeyOf(p), in.Files)))
		},
		"incoming-handle": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.SourceHandleToSpec)(sh.IncomingHandle(r.Context(), hostKeyOf(p))))
		},
		"incoming-copy": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.IncomingCopy
			if err := decodeSent(r, &in); err != nil {
				return err
			}
			out, err := sh.Receive(r.Context(), hostKeyOf(p), specmap.IncomingCopyFromSpec(in))
			return respond(w)(specmap.IncomingCopyOutputToSpec(out), err)
		},
		"incoming-copy-update": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.IncomingCopy
			if err := decodeSent(r, &in); err != nil {
				return err
			}
			out, err := sh.ReceiveUpdate(r.Context(), hostKeyOf(p), r.PathValue("id"), specmap.IncomingCopyFromSpec(in))
			return respond(w)(specmap.IncomingCopyOutputToSpec(out), err)
		},
		"incoming-copy-set": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.IncomingCopySet
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := sh.ReceiveSet(r.Context(), hostKeyOf(p), r.PathValue("id"), specmap.IncomingCopySetFromSpec(in))
			return respond(w)(specmap.IncomingCopyOutputToSpec(out), err)
		},
		"incoming-copy-tell": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.PageTellInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(specmap.Result(specmap.PageToldToSpec)(sh.ReceiveTell(r.Context(), hostKeyOf(p), r.PathValue("id"), specmap.PageTellInputFromSpec(in))))
		},
		"incoming-copy-remove": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, sh.ReceiveRemove(r.Context(), hostKeyOf(p), r.PathValue("id")))
		},
	}
}

// hostKey authenticates another server by its host key; nothing else is
// accepted on the incoming calls.
func (a *API) hostKey(r *http.Request, token string) (*accessdomain.Principal, error) {
	if !strings.HasPrefix(token, sharingdomain.PrefixHostKey) {
		return nil, kernel.Unauthorized("this call takes a host key").WithFix("on the server that sends here, open Settings → Sharing and connect this one by code")
	}
	k, err := a.d.Sharing.AuthenticateHostKey(r.Context(), token)
	if err != nil {
		return nil, err
	}
	return &accessdomain.Principal{Role: accessdomain.RoleHostKey, Owner: k.Owner, HostKeyID: k.ID}, nil
}

// hostKeyOf is the host key a host-key principal authenticated with.
func hostKeyOf(p *accessdomain.Principal) *sharingdomain.HostKey {
	return &sharingdomain.HostKey{ID: p.HostKeyID, Owner: p.Owner}
}
