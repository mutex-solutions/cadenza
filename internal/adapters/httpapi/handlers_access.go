package httpapi

import (
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// accessHandlers serve who can read what: agents listing, reading and asking
// for artifacts, and the owner's level, rules, grants, requests and mutes.
func (a *API) accessHandlers() map[string]handler {
	return map[string]handler{
		"artifacts": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.ArtifactListToSpec)(a.d.Library.Artifacts(r.Context(), actor(p))))
		},
		"artifact": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.ArtifactContentToSpec)(a.d.Library.ReadArtifact(r.Context(), actor(p), r.PathValue("id"))))
		},
		"artifact-request": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.OpenRequestInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(specmap.Result(specmap.OpenRequestOutputToSpec)(a.d.Library.RequestAccess(r.Context(), actor(p), r.PathValue("id"), in.Reason)))
		},
		"access-request-wait": a.requestWait,
		"reply-take-back": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, a.d.Library.TakeBack(r.Context(), p.Owner, r.PathValue("id")))
		},
		"access": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.AccessSettingsToSpec)(a.d.Permission.Settings(r.Context(), p.Owner)))
		},
		"access-level": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.AccessLevelInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(specmap.Result(specmap.AccessLevelOutputToSpec)(a.d.Permission.SetLevel(r.Context(), p.Owner, in.Level)))
		},
		"artifact-access": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.ArtifactAccessToSpec)(a.d.Permission.ArtifactAccess(r.Context(), p.Owner, r.PathValue("id"))))
		},
		"artifact-access-set": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.ArtifactAccessInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return done(w, a.d.Permission.SetArtifactAccess(r.Context(), p.Owner, r.PathValue("id"), specmap.ArtifactAccessInputFromSpec(in)))
		},
		"grants": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.GrantListToSpec)(a.d.Permission.Grants(r.Context(), p.Owner)))
		},
		"grant-add": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.GrantInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(specmap.Result(specmap.GrantOutputToSpec)(a.d.Permission.AddGrant(r.Context(), p.Owner, specmap.GrantInputFromSpec(in))))
		},
		"grant-remove": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, a.d.Permission.RemoveGrant(r.Context(), p.Owner, r.PathValue("id")))
		},
		"access-requests": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.AccessRequestListToSpec)(a.d.Permission.Requests(r.Context(), p.Owner)))
		},
		"access-request-decide": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.DecideInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return done(w, a.d.Permission.DecideRequest(r.Context(), p.Owner, r.PathValue("id"), in.Decision))
		},
		"mutes": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.MuteListToSpec)(a.d.Permission.Mutes(r.Context(), p.Owner)))
		},
		"mute-add": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.MuteInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(specmap.Result(specmap.MuteToSpec)(a.d.Permission.AddMute(r.Context(), p.Owner, specmap.MuteInputFromSpec(in))))
		},
		"mute-remove": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, a.d.Permission.RemoveMute(r.Context(), p.Owner, r.PathValue("id")))
		},
	}
}

// fileURL signs a download link: for the owner any stored file, for an
// agent only a file of an artifact it can read (R23).
func (a *API) fileURL(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	sha := r.PathValue("sha256")
	if p.Role == accessdomain.RoleSession {
		return respond(w)(specmap.Result(specmap.FileURLToSpec)(a.d.Library.AgentFileURL(r.Context(), actor(p), sha)))
	}
	return respond(w)(specmap.Result(specmap.FileURLToSpec)(a.d.Files.DownloadURL(r.Context(), p.Owner, sha)))
}

// upload signs uploads: for the owner every new file; for an agent, a stored
// file shows as existing only if it may use it (see library.AgentPrepareUpload).
func (a *API) upload(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	var in spec.UploadRequest
	if err := decode(r, &in); err != nil {
		return err
	}
	if p.Role == accessdomain.RoleSession {
		return respond(w)(specmap.Result(specmap.UploadResponseToSpec)(a.d.Library.AgentPrepareUpload(r.Context(), actor(p), in.Files)))
	}
	return respond(w)(specmap.Result(specmap.UploadResponseToSpec)(a.d.Files.PrepareUpload(r.Context(), p.Owner, in.Files)))
}

// respond writes a service's answer, or returns its error.
func respond(w http.ResponseWriter) func(out any, err error) error {
	return func(out any, err error) error {
		if err != nil {
			return err
		}
		return ok(w, out)
	}
}

// created is respond for a call that made something: 201 Created.
func created(w http.ResponseWriter) func(out any, err error) error {
	return func(out any, err error) error {
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusCreated, out)
	}
}
